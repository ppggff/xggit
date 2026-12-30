package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"xggit/internal/appexec"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/restart"
	"xggit/internal/operation"
	"xggit/internal/preferences"
	"xggit/internal/selfupdate"
)

type restartFixtureHost struct {
	callback          func()
	requests, removed int
	token, stateDir   string
	missing           bool
}

func (h *restartFixtureHost) OnQuit(fn func()) func() {
	if h.missing {
		return nil
	}
	h.callback = fn
	return func() { h.removed++; h.callback = nil }
}
func (h *restartFixtureHost) RequestQuit() { h.requests++ }

func (h *restartFixtureHost) RequestUpdateRelaunch(token, stateDir string) {
	h.token, h.stateDir = token, stateDir
}

type restartFixtureService struct {
	native      *appexec.Native
	calls       int
	launch      func(context.Context, appexec.Plan) (appexec.LaunchResult, error)
	missingPlan bool
}

func (s *restartFixtureService) Metadata() appexec.Metadata { return s.native.Metadata() }
func (s *restartFixtureService) Prepare(token string) (appexec.Plan, error) {
	if s.missingPlan {
		return appexec.Plan{}, nil
	}
	return s.native.Prepare(token)
}
func (s *restartFixtureService) Launch(ctx context.Context, p appexec.Plan) (appexec.LaunchResult, error) {
	s.calls++
	return s.launch(ctx, p)
}
func restartCommandFixture(t *testing.T) (*App, *restartFixtureHost, *restartFixtureService, chan func(), string) {
	t.Helper()
	a, _, p := operationFixture(t)
	q := fileSelectionQueue(a)
	a.loadWorkspace()
	if a.resume.blocked {
		t.Fatal(a.error)
	}
	store := a.resume.store
	t.Cleanup(store.Close)
	a.actions = operation.Open(filepath.Join(filepath.Dir(prefPath()), "operations"))
	actions := a.actions
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		actions.Close(ctx)
	})
	editForm(a, func(f *preferences.Form) { *f = a.prefs.Values().Form() })
	editForm(a, func(f *preferences.Form) { f.GitExecutable = "unsubmitted restart draft" })
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted query"))
	setPathInput(a, "unsubmitted local path")
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	if err := a.persistPrefs(a.prefs); err != nil {
		t.Fatal(err)
	}
	native, err := appexec.NewNative(filepath.Dir(prefPath()))
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "launch.json")
	service := &restartFixtureService{native: native}
	service.launch = func(ctx context.Context, p appexec.Plan) (appexec.LaunchResult, error) {
		if err := ctx.Err(); err != nil {
			return appexec.LaunchResult{}, err
		}
		data, _ := json.Marshal(p.Metadata())
		if err := os.WriteFile(output, data, 0600); err != nil {
			return appexec.LaunchResult{}, err
		}
		return appexec.LaunchResult{Started: true, ProcessID: 4242}, nil
	}
	host := &restartFixtureHost{}
	a.restarts.Allow(restart.NewAuthority(service, host))
	t.Cleanup(func() {
		if e := a.commands.Execution(a.UIState().Restart.RequestID); e != nil {
			e.Kernel.Cancel("test_cleanup", "test ended")
		}
	})
	return a, host, service, q, output
}
func closeRestartFixture(t *testing.T, a *App) {
	t.Helper()
	if err := a.prepareApplicationClose(); err != nil {
		t.Fatal(err)
	}
	a.closing = true
	a.restarts.Shutdown()
	a.cancelUICommands()
	a.resume.store.Close()
	a.restarts.HandedOver()
}
func TestRestartFormalCommandRetainsOriginalRootUntilActualLaunchAndPersistsIt(t *testing.T) {
	a, host, service, _, output := restartCommandFixture(t)
	before := a.UIState()
	r := a.ExecuteUICommand(UICommandRequest{Version: 1, ID: "app.restart", Arguments: cmdexec.EncodeArgs(actionExample{ProjectionToken: before.Restart.Token})})
	if r.Status != "accepted" || host.requests != 1 || service.calls != 0 || host.callback == nil || !a.UIState().Restart.Pending || len(r.Tasks) != 1 || r.Tasks[0].ExecutionID != r.RequestID || r.Tasks[0].Generation == 0 || r.Target == nil || restart.RestartFact.In(*r.Target) == nil || r.Target.Owner.SourceID != "" {
		t.Fatal("restart did not retain original app task", r.Status, r.Error, r.Tasks, a.restarts.Unavailable(a.restartHost()))
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("launch happened before native shutdown", err)
	}
	records := a.actions.Snapshot()
	if len(records) != 1 || records[0].Status != "running" {
		t.Fatal("record ended before real launch", records)
	}
	if blocked := a.ExecuteUICommand(a.pageCommandRequest("settings.open", `{}`)); blocked.Status != "rejected" {
		t.Fatal("new action entered a pending quit", blocked)
	}
	if query := a.ExecuteUICommand(a.pageCommandRequest("ui.state", `{}`)); query.Status != "completed" {
		t.Fatal("pending result cannot be queried", query.Status)
	}
	nonce := a.resume.resumeToken
	sum := sha256.Sum256([]byte(nonce))
	snapshotBytes, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(snapshotBytes, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.ResumeToken != nonce || saved.Panels.SettingsDraft.GitExecutable != "unsubmitted restart draft" || saved.Panels.PathInput != "unsubmitted local path" {
		t.Fatal("checkpoint lost original raw scene")
	}
	callback := host.callback
	closeRestartFixture(t, a)
	if got := mustUICommandResult(t, a, r.RequestID); got.Status != "accepted" || !a.restarts.Pending() {
		t.Fatal("shutdown canceled original restart root", got.Status, got.Error)
	}
	if a.actions.Snapshot()[0].Status != "running" {
		t.Fatal("shutdown ended original record")
	}
	callback()
	got := mustUICommandResult(t, a, r.RequestID)
	fact, ok := got.Data.(restart.Summary)
	if got.Status != "completed" || !ok || !fact.CheckpointSaved || !fact.SettingsSaved || !fact.CloseSaved || !fact.WorkspaceReleased || !fact.ProcessStarted || fact.ProcessID != 4242 || fact.ResumeFingerprint != hex.EncodeToString(sum[:]) || fact.Executable != service.Metadata().Executable || fact.StateDir != service.Metadata().StateDir || fact.Version != buildinfo.Version || len(presentationFacts(got, "app.restart.process.created")) != 1 || service.calls != 1 || a.restarts.Pending() {
		t.Fatal("missing actual final launch facts", got.Status, got.Error, got.Data)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var metadata appexec.Metadata
	if err := json.Unmarshal(data, &metadata); err != nil || metadata != service.Metadata() {
		t.Fatal("launch was retargeted", metadata, err)
	}
	restart.RestartFact.In(*got.Target).Executable = "caller modified projection"
	if restart.RestartFact.In(*mustUICommandResult(t, a, r.RequestID).Target).Executable != service.Metadata().Executable {
		t.Fatal("result exposed writable target")
	}
	callback()
	if service.calls != 1 || host.removed != 1 {
		t.Fatal("late callback replayed retained authority", service.calls, host.removed)
	}
	records = a.actions.Snapshot()
	if len(records) != 1 || records[0].Status != "succeeded" || len(records[0].Tasks) != 1 || records[0].Tasks[0].Result != "ok" {
		t.Fatal("actual record did not settle", records)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if !a.actions.Close(ctx) {
		t.Fatal("record did not flush")
	}
	reopened := operation.Open(filepath.Join(filepath.Dir(prefPath()), "operations"))
	defer reopened.Close(ctx)
	restoredRecords := reopened.Snapshot()
	if len(restoredRecords) != 1 || restoredRecords[0].Status != "succeeded" {
		t.Fatal("actual terminal record was not durable", restoredRecords)
	}
}

func TestRestartSaveFailuresRetainWindowSceneAndActualCompletedPrefix(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission failure requires non-root")
	}
	for _, mode := range []string{"workspace", "settings"} {
		t.Run(mode, func(t *testing.T) {
			a, host, service, _, output := restartCommandFixture(t)
			oldNonce := a.resume.resumeToken
			oldSettings, err := os.ReadFile(prefPath())
			if err != nil {
				t.Fatal(err)
			}
			oldSession, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
			if err != nil {
				t.Fatal(err)
			}
			path := workspacePath()
			if mode == "settings" {
				path = filepath.Dir(prefPath())
			}
			if err := os.Chmod(path, 0500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(path, 0700) })
			r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`))
			if r.Status != "failed" || a.closing || a.restarts.Pending() || host.requests != 0 || service.calls != 0 || settingsForm(a).GitExecutable != "unsubmitted restart draft" || a.catalog.State.Path() != "unsubmitted local path" {
				t.Fatal("save failure lost live scene or requested quit", mode, r.Status, r.Error)
			}
			if (len(presentationFacts(r, "app.restart.checkpoint.saved")) == 1) != (mode == "settings") || len(presentationFacts(r, "app.restart.settings.saved")) != 0 || len(presentationFacts(r, "app.restart.process.created")) != 0 {
				t.Fatal("fabricated persistence prefix", r.Receipts)
			}
			afterSettings, err := os.ReadFile(prefPath())
			if err != nil || string(afterSettings) != string(oldSettings) {
				t.Fatal("failed save changed applied settings", err)
			}
			afterSession, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
			if err != nil {
				t.Fatal(err)
			}
			if mode == "workspace" && (string(afterSession) != string(oldSession) || a.resume.resumeToken != oldNonce) {
				t.Fatal("failed checkpoint replaced prior scene")
			}
			if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("save failure launched process", err)
			}
			records := a.actions.Snapshot()
			if len(records) != 1 || records[0].Status == "running" || records[0].Status == "succeeded" {
				t.Fatal("save failure was recorded as success", records)
			}
		})
	}
}
func TestRestartClosingSaveFailureCancelsHandoffAndAllowsExplicitRetry(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission failure requires non-root")
	}
	a, host, service, _, _ := restartCommandFixture(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	late := host.callback
	a.sessions.At(0).pages.At(0).timeline = a.sessions.At(0).pages.At(0).timeline.WithDraft(a.sessions.At(0).pages.At(0).timeline.Draft().WithText("latest unsubmitted input"))
	path := workspacePath()
	if err := os.Chmod(path, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0700) })
	if err := a.prepareApplicationClose(); err == nil {
		t.Fatal("closing checkpoint failure ignored")
	}
	got := mustUICommandResult(t, a, r.RequestID)
	if got.Status != "failed" || a.restarts.Pending() || a.closing || service.calls != 0 || host.callback != nil || a.sessions.At(0).pages.At(0).timeline.Draft().Text() != "latest unsubmitted input" || len(presentationFacts(got, "app.restart.close.saved")) != 0 || len(presentationFacts(got, "app.restart.checkpoint.saved")) != 1 {
		t.Fatal("close failure did not retain window and real prefix", got.Status, got.Error)
	}
	late()
	if service.calls != 0 {
		t.Fatal("failed close callback launched")
	}
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	retry := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`))
	if retry.Status != "accepted" {
		t.Fatal("explicit restart retry unavailable", retry.Status, retry.Error)
	}
	callback := host.callback
	closeRestartFixture(t, a)
	callback()
	if got := mustUICommandResult(t, a, retry.RequestID); got.Status != "completed" || service.calls != 1 {
		t.Fatal(got.Status, got.Error, service.calls)
	}
}
func TestRestartLaunchFailureAndCancellationKeepActualPrefix(t *testing.T) {
	for _, mode := range []string{"failed", "created-then-error", "canceled", "missing-result", "invalid-pid"} {
		t.Run(mode, func(t *testing.T) {
			a, host, service, _, _ := restartCommandFixture(t)
			service.launch = func(context.Context, appexec.Plan) (appexec.LaunchResult, error) {
				switch mode {
				case "created-then-error":
					return appexec.LaunchResult{Started: true, ProcessID: 4242}, errors.New("release failed after creation")
				case "canceled":
					return appexec.LaunchResult{}, context.Canceled
				case "missing-result":
					return appexec.LaunchResult{}, nil
				case "invalid-pid":
					return appexec.LaunchResult{Started: true}, nil
				}
				return appexec.LaunchResult{}, errors.New("actual launch failed")
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			callback := host.callback
			closeRestartFixture(t, a)
			callback()
			got := mustUICommandResult(t, a, r.RequestID)
			want := "failed"
			if mode == "canceled" {
				want = "canceled"
			}
			if got.Status != want || service.calls != 1 || a.restarts.Pending() || len(presentationFacts(got, "app.restart.workspace.released")) != 1 || (len(presentationFacts(got, "app.restart.process.created")) == 1) != (mode == "created-then-error") {
				t.Fatal("launch outcome was fabricated or prefix lost", mode, got.Status, got.Error, got.Data)
			}
			if records := a.actions.Snapshot(); len(records) != 1 || records[0].Status == "succeeded" || records[0].Status == "running" {
				t.Fatal("failed launch recorded as success", records)
			}
			callback()
			if service.calls != 1 {
				t.Fatal("failed launch callback replayed")
			}
		})
	}
}
func TestRestartCanceledOrReplacedRequestCannotLaunchFromLateQuit(t *testing.T) {
	for _, mode := range []string{"cancel", "workspace", "store", "authority", "state-directory", "generation", "update-transaction", "update-manager", "early-quit"} {
		t.Run(mode, func(t *testing.T) {
			a, host, service, _, _ := restartCommandFixture(t)
			r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			late := host.callback
			switch mode {
			case "cancel":
				a.commands.Execution(r.RequestID).Kernel.Cancel("test_cancel", "original canceled")
			case "workspace":
				a.resume = &workspaceRuntime{store: a.resume.store}
			case "store":
				a.resume.store = nil
			case "authority":
				a.restarts.Allow(restart.NewAuthority(service, host))
			case "state-directory":
				t.Setenv("XGGIT_STATE_DIR", t.TempDir())
			case "generation":
				*(*uint64)(reflect.ValueOf(&a.restarts).Elem().FieldByName("generation").Addr().UnsafePointer())++
			case "update-transaction":
				setUpdateTransaction(a, selfupdate.Transaction{ID: "replacement", Version: "9.0.0", Phase: "installed"})
			case "update-manager":
				setUpdateManager(a, &selfupdate.Manager{})
			case "early-quit":
				late()
			}
			if mode != "cancel" && mode != "early-quit" {
				if err := a.prepareApplicationClose(); err == nil {
					t.Fatal("replaced restart close admitted")
				}
			}
			late()
			if service.calls != 0 || a.restarts.Pending() {
				t.Fatal("late callback reached replacement", mode, service.calls)
			}
			if got := mustUICommandResult(t, a, r.RequestID); got.Status != "failed" && got.Status != "canceled" {
				t.Fatal(got.Status, got.Error)
			}
		})
	}
}
func TestRestartMissingContractsAndOldFrameFailWithoutFallback(t *testing.T) {
	for _, mode := range []string{"authority", "service", "host", "plan", "callback", "store", "frame"} {
		t.Run(mode, func(t *testing.T) {
			a, host, service, _, _ := restartCommandFixture(t)
			switch mode {
			case "authority":
				a.restarts.Allow(nil)
			case "service":
				a.restarts.Allow(restart.NewAuthority(nil, host))
			case "host":
				a.restarts.Allow(restart.NewAuthority(service, nil))
			case "plan":
				service.missingPlan = true
			case "callback":
				host.missing = true
			case "store":
				a.resume.store = nil
			}
			args := `{}`
			if mode == "frame" {
				args = `{"projectionToken":"old"}`
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", args))
			want := "rejected"
			if mode == "callback" {
				want = "failed"
			}
			if r.Status != want || a.restarts.Pending() || host.requests != 0 || service.calls != 0 {
				t.Fatal(mode, r.Status, r.Error)
			}
		})
	}
	d, ok := findCommand("app.restart")
	if !ok || !d.async || commandNeedsForm(d) {
		t.Fatal("incorrect restart declaration", d)
	}
}
func TestRestartSnapshotInstallationDoesNotReplayOrApplyDraft(t *testing.T) {
	a, host, service, _, _ := restartCommandFixture(t)
	openUpdates(a, true)
	r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	callback := host.callback
	closeRestartFixture(t, a)
	callback()
	beforeCalls := service.calls
	beforeRequests := host.requests
	b := &App{prefs: defaults(), uiPost: func(func()) {}}
	b.loadWorkspace()
	store := b.resume.store
	t.Cleanup(store.Close)
	b.restarts.Allow(restart.NewAuthority(service, host))
	for i := 0; i < 2; i++ {
		data, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
		if err != nil {
			t.Fatal(err)
		}
		var saved workspaceState
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		b.resume.panels = &saved.Panels
		b.restorePanels()
		state := b.UIState()
		if state.Restart.Pending || b.restarts.Pending() || b.commands.Count() != 0 || service.calls != beforeCalls || host.requests != beforeRequests || settingsForm(b).GitExecutable != "unsubmitted restart draft" || b.prefs.GitExecutable == settingsForm(b).GitExecutable || !b.updates.State.Open() {
			t.Fatal("snapshot replayed restart or applied draft", i, state.Restart)
		}
	}
}
func TestRestartQuitVetoDeadlineReleasesRequestAndRetainsWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, host, service, q, _ := restartCommandFixture(t)
		start := time.Now()
		r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`))
		if r.Status != "accepted" {
			t.Fatal(r.Status, r.Error)
		}
		late := host.callback
		select {
		case settle := <-q:
			if elapsed := time.Since(start); elapsed != 15*time.Second {
				t.Fatalf("unexpected deadline after %v", elapsed)
			}
			settle()
		case <-time.After(17 * time.Second):
			t.Fatal("quit veto stranded original root")
		}
		got := mustUICommandResult(t, a, r.RequestID)
		if got.Status != "failed" || got.Error == nil || got.Error.Code != "restart_quit_not_completed" || a.closing || a.restarts.Pending() || service.calls != 0 || host.callback != nil {
			t.Fatal("quit veto did not release retained window", got.Status, got.Error)
		}
		// Reading a result brings its token up to date, so look at what was kept.
		kept := a.commands.Execution(r.RequestID).Result.AfterToken
		if a.error != "退出未完成，当前窗口已保留" || kept != a.uiStateToken() {
			t.Fatal("the window does not say why it stayed", a.error, kept, a.uiStateToken())
		}
		late()
		if service.calls != 0 {
			t.Fatal("late quit replayed expired request")
		}
	})
}

func TestRestartCanceledContextAtQuitReleasesWithoutCallingLauncher(t *testing.T) {
	a, host, service, _, _ := restartCommandFixture(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	callback := host.callback
	closeRestartFixture(t, a)
	a.commands.Execution(r.RequestID).Kernel.CancelCtx()
	callback()
	got := mustUICommandResult(t, a, r.RequestID)
	if got.Status != "canceled" || service.calls != 0 || a.restarts.Pending() || len(presentationFacts(got, "app.restart.workspace.released")) != 1 {
		t.Fatal("canceled context called launcher or lost prefix", got.Status, got.Error, service.calls)
	}
}
func TestNativeCloseSettingsFailureReturnsBeforeWindowDestructionWithoutUserRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission failure requires non-root")
	}
	a, host, service, _, _ := restartCommandFixture(t)
	root := filepath.Dir(prefPath())
	before := a.commands.Count()
	if err := os.Chmod(root, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(root, 0700) })
	if err := a.prepareApplicationClose(); err == nil {
		t.Fatal("normal close silently discarded a settings save failure")
	}
	if a.closing || a.restarts.Pending() || a.commands.Count() != before || host.requests != 0 || service.calls != 0 || settingsForm(a).GitExecutable != "unsubmitted restart draft" {
		t.Fatal("lifecycle flush executed an action or discarded live inputs")
	}
}

func TestRestartStagedUpdateDelegatesAfterCheckpoint(t *testing.T) {
	a, host, service, _, _ := restartCommandFixture(t)
	setUpdateTransaction(a, selfupdate.Transaction{ID: "fixture", Phase: "staged", Version: "9.9.9"})
	if reason := a.restarts.Unavailable(a.restartHost()); reason == "" {
		t.Fatal("fresh old process offered update restart without helper")
	}
	a.updates.State = a.updates.State.WithStaged(a.updates.State.Transaction().ID)
	r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", "{}"))
	if r.Status != "accepted" || host.token == "" || host.token != a.resume.resumeToken || host.stateDir != service.Metadata().StateDir || host.requests != 0 {
		t.Fatal(r.Status, r.Error, host)
	}
	callback := host.callback
	closeRestartFixture(t, a)
	callback()
	got := mustUICommandResult(t, a, r.RequestID)
	fact := got.Data.(restart.Summary)
	if got.Status != "completed" || !fact.UpdateRelaunchRequested || !fact.WorkspaceReleased || fact.TargetVersion != "9.9.9" || fact.ProcessStarted || service.calls != 0 || len(presentationFacts(got, "app.restart.process.created")) != 0 {
		t.Fatal(got.Status, fact, service.calls)
	}
}

func TestRestartCanceledAfterNativeUpdateRequestRetainsHandoffFact(t *testing.T) {
	a, host, service, _, _ := restartCommandFixture(t)
	setUpdateTransaction(a, selfupdate.Transaction{ID: "fixture", Phase: "staged", Version: "9.9.9"})
	a.updates.State = a.updates.State.WithStaged(a.updates.State.Transaction().ID)
	r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", "{}"))
	if r.Status != "accepted" || host.token == "" {
		t.Fatal(r.Status, r.Error)
	}
	callback := host.callback
	closeRestartFixture(t, a)
	a.commands.Execution(r.RequestID).Kernel.CancelCtx()
	callback()
	got := mustUICommandResult(t, a, r.RequestID)
	fact := got.Data.(restart.Summary)
	if got.Status != "canceled" || !fact.UpdateRelaunchRequested || fact.ProcessStarted || service.calls != 0 {
		t.Fatal(got.Status, fact, service.calls)
	}
}
