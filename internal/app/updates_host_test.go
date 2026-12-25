package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/updates"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecheck"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"
	"xggit/internal/updatesui"
	"xggit/internal/updatesview"

	"github.com/egoist/mygo/ui"
)

func TestUpdatesUISnapshotFailurePreservesWindowAndActualPrefix(t *testing.T) {
	a, _, _, candidate := managedUpdateCommandFixture(t)
	var called atomic.Bool
	candidate.install = func(context.Context, string, func(int64, int64)) error {
		called.Store(true)
		return errors.New("must not start")
	}
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	if err := os.Mkdir(filepath.Join(workspacePath(), "window.json"), 0700); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.updatesView, 800, 800)
	if err := tt.Click("下载并安装"); err != nil {
		t.Fatal(err)
	}
	result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if result.Status != "failed" || result.Error.Code != "update_snapshot_failed" || called.Load() || !a.updates.State.Open() || len(presentationFacts(result, "update.checkpoint.saved")) != 1 || len(presentationFacts(result, "update.snapshot.captured")) != 0 {
		t.Fatal("UI failure lost actual prefix or began install", result.Status, result.Error)
	}
	errText := a.updates.Summary(a.updatesHost()).Error
	if errText == "" || !tt.HasText(errText) {
		t.Fatal("snapshot failure hidden", errText, tt.Texts())
	}
}

// The installed marker exercises UI routing only. Launch is the existing
// isolated host fixture, never the daily application or a native update proof.
func TestUpdatesUIRestartRetainsRootUntilOwnedHostAcknowledges(t *testing.T) {
	a, host, service, _, output := restartCommandFixture(t)
	setUpdateTransaction(a, selfupdate.Transaction{Phase: "installed", Version: "99.0.0"})
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	tt := ui.NewTester(a.updatesView, 800, 800)
	roots := len(a.commands.order)
	if err := tt.Click("重启并使用新版本"); err != nil {
		t.Fatal(err)
	}
	id := a.commands.order[len(a.commands.order)-1]
	result := mustUICommandResult(t, a, id)
	if len(a.commands.order) != roots+1 || result.Status != "accepted" || result.CommandID != "app.restart" || host.requests != 1 || host.callback == nil || service.calls != 0 {
		t.Fatal("UI restart detached or launched before host close", result.Status, result.Error)
	}
	callback := host.callback
	closeRestartFixture(t, a)
	callback()
	result = mustUICommandResult(t, a, id)
	if result.Status != "completed" || service.calls != 1 {
		t.Fatal("owned restart did not settle", result.Status, result.Error)
	}
	if _, err := os.ReadFile(output); err != nil {
		t.Fatal("isolated launch output missing", err)
	}
}

func TestUpdatesUIPendingCloseCannotCloseReopenedPanel(t *testing.T) {
	a, _, _, _ := updateCommandFixture(t)
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	tt := ui.NewTester(a.updatesView, 800, 800)
	var frame updates.Panel
	_ = ui.NewTester(func(c *ui.Context) { frame = a.updatesPanel(c) }, 800, 800)
	bounds, ok := tt.Find("关闭")
	if !ok {
		t.Fatal("missing close")
	}
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "updates"})
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	roots := len(a.commands.order)
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	tt.Frame()
	if !a.updates.State.Open() || len(a.commands.order) != roots {
		t.Fatal("pending close adopted reopened panel", a.error)
	}
	v := frame.Model.Values()
	if err := a.consumeUpdatesActions(frame, []updatesui.Action{{Kind: updatesview.Close, Source: "internal", Scene: v.Scene, Token: v.Token}}); err == nil {
		t.Fatal("old close report adopted new panel session")
	}
	if err := tt.Click("关闭"); err != nil || a.UIState().Panels.Updates {
		t.Fatal("fresh semantic close failed", err, a.error)
	}
}

func TestUpdatesUICheckUsesActualOfferAndFailureWithoutQueryExecution(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "offer", true: "failure"}[failure], func(t *testing.T) {
			a, _, q, client := updateCommandFixture(t)
			var calls atomic.Int64
			client.check = func(context.Context) (updateexec.Candidate, error) {
				calls.Add(1)
				if failure {
					return nil, errors.New("owned UI check failure")
				}
				return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "1.1.0", Notes: "## owned UI release notes\n\n- Rendered changelog entry\n\n[Release page](https://example.test/release)"}}, nil
			}
			openTestPanel(t, a, "app.updates", cmdexec.Args{})
			roots := len(a.commands.order)
			tt := ui.NewTester(a.updatesView, 800, 800)
			tt.Frame()
			tt.Frame()
			a.updates.Summary(a.updatesHost())
			if calls.Load() != 0 || len(a.commands.order) != roots {
				t.Fatal("projection executed update")
			}
			if err := tt.Click("检查更新"); err != nil {
				t.Fatal(err)
			}
			if len(a.commands.order) != roots+1 {
				t.Fatal("UI check did not share one formal root")
			}
			requestID := a.commands.order[len(a.commands.order)-1]
			awaitDiagnosticOwner(t, q)()
			tt.Frame()
			result := mustUICommandResult(t, a, requestID)
			if calls.Load() != 1 || result.CommandID != "updates.check" || a.updates.Task().Busy {
				t.Fatal("wrong actual check", result.Status, result.Error)
			}
			if failure {
				if result.Status != "failed" || !tt.HasText("owned UI check failure") || len(presentationFacts(result, "update.checked")) != 0 {
					t.Fatal("failure became success", result.Status, result.Error)
				}
			} else {
				installable := updateInstallable(a)
				if result.Status != "completed" || !tt.HasText("owned UI release notes") || !tt.HasText("Rendered changelog entry") || tt.HasText("## owned UI release notes") || !installable || len(presentationFacts(result, "update.checked")) != 1 {
					t.Fatal("Markdown missing from the actual offer", result.Status, result.Error, tt.Texts())
				}
				if err := tt.Click("Release page"); err != nil || len(a.commands.order) != roots+1 {
					t.Fatal("release notes link submitted a command", err)
				}
			}
		})
	}
}
func TestUpdatesUIPendingCheckAndCloseCannotAdoptNewPanelOrBackend(t *testing.T) {
	for _, mode := range []string{"backend", "panel"} {
		t.Run(mode, func(t *testing.T) {
			a, _, q, client := updateCommandFixture(t)
			openTestPanel(t, a, "app.updates", cmdexec.Args{})
			tt := ui.NewTester(a.updatesView, 800, 800)
			bounds, ok := tt.Find("检查更新")
			if !ok {
				t.Fatal("missing check")
			}
			tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			if mode == "backend" {
				setUpdateBackend(a, updates.NewBackend(client, nil))
			} else {
				auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "updates"})
				openTestPanel(t, a, "app.updates", cmdexec.Args{})
			}
			roots := len(a.commands.order)
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			tt.Frame()
			if len(a.commands.order) != roots || a.updates.Task().Busy {
				t.Fatal("pending check adopted replacement", a.error)
			}
			if err := tt.Click("检查更新"); err != nil {
				t.Fatal(err)
			}
			awaitDiagnosticOwner(t, q)()
			if !updateControl(a).Checked() {
				t.Fatal("fresh check failed", a.error)
			}
		})
	}
}
func TestUpdatesUIInstallAndSnapshotRestoreKeepActualTransactions(t *testing.T) {
	a, m, q, _ := managedUpdateCommandFixture(t)
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	tt := ui.NewTester(a.updatesView, 800, 800)
	roots := len(a.commands.order)
	if err := tt.Click("下载并安装"); err != nil {
		t.Fatal(err)
	}
	id := a.commands.order[len(a.commands.order)-1]
	if len(a.commands.order) != roots+1 || !a.updates.State.Installing() {
		t.Fatal("UI install bypassed original root", a.error)
	}
	_ = ui.NewTester(func(c *ui.Context) {
		if v := a.settingsFrame(c).model.Values(); v.UpdateCheckLabel != "立即检查" {
			t.Error("the settings call an installation a check", v.UpdateCheckLabel)
		}
	}, 800, 800)
	awaitDiagnosticOwner(t, q)()
	tt.Frame()
	result := mustUICommandResult(t, a, id)
	if result.Status != "completed" || len(presentationFacts(result, "update.transaction.settled")) != 1 || !tt.HasText("更新已安装，重启后使用 · 1.1.0") {
		t.Fatal("not actual installed target", result.Status, result.Error)
	}
	if err := selfupdate.VerifyBundle(t.Context(), m.Metadata().Target, m.Metadata().Identity, "1.1.0", m.Metadata().Architecture); err != nil {
		t.Fatal(err)
	}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	roots = len(b.commands.order)
	_ = ui.NewTester(b.updatesView, 800, 800)
	if !b.updates.State.Open() || b.updates.Task().Busy || updateControl(b).CancelRequested() || updateCandidateVersion(b) != "" || len(b.commands.order) != roots {
		t.Fatal("restoration replayed update")
	}
}
func TestUpdatesUIPendingCancelCannotCancelVerificationAndThenFreshCancelSettles(t *testing.T) {
	a, q, original, finish := blockingManagedInstall(t)
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	tt := ui.NewTester(a.updatesView, 800, 800)
	bounds, ok := tt.Find("取消下载")
	if !ok {
		t.Fatal("missing cancel")
	}
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	reportInstallProgress(a, 10, 10)
	roots := len(a.commands.order)
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	tt.Frame()
	if len(a.commands.order) != roots || updateControl(a).CancelRequested() {
		t.Fatal("pending cancellation entered verification", a.error)
	}
	reportInstallProgress(a, 2, 10)
	tt.Frame()
	if err := tt.Click("取消下载"); err != nil {
		t.Fatal(err)
	}
	cancelID := a.commands.order[len(a.commands.order)-1]
	canceled := mustUICommandResult(t, a, cancelID)
	facts := presentationFacts(canceled, "task.cancel.requested")
	if canceled.Status != "completed" || len(facts) != 1 || feature.TaskFact.In(facts[0].After).ExecutionID != original.RequestID || !a.updates.Task().Busy {
		t.Fatal("cancel lost original execution", canceled.Status, canceled.Error)
	}
	finish()
	awaitDiagnosticOwner(t, q)()
	tt.Frame()
	result := mustUICommandResult(t, a, original.RequestID)
	if result.Status != "canceled" || a.updates.Task().Busy || strings.Contains(strings.Join(tt.Texts(), "\n"), "更新已安装") {
		t.Fatal("canceled run reported installed", result.Status, result.Error)
	}
}

func TestUpdatesUILocalRejectionDoesNotHideRemoteResult(t *testing.T) {
	a, _, q, client := updateCommandFixture(t)
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "1.1.0", SwapOnExit: true}}, nil
	}
	for _, rejected := range []bool{true, false} {
		client.localRejected = rejected
		r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
		if r.Status != "accepted" {
			t.Fatal(r)
		}
		awaitDiagnosticOwner(t, q)()
		got := mustUICommandResult(t, a, r.RequestID)
		facts := presentationFacts(got, "update.checked")
		data, ok := got.Data.(updatecontrol.Result)
		state := a.updates.Summary(a.updatesHost())
		if got.Status != "completed" || len(facts) != 1 || !ok || !data.Available || data.LocalRejected != rejected || updates.CheckFact.In(facts[0].After).LocalRejected != rejected || state.Candidate != "1.1.0" || state.LocalRejected != rejected {
			t.Fatal(got.Status, got.Data, state)
		}
		var frame updates.Panel
		_ = ui.NewTester(func(c *ui.Context) { frame = a.updatesPanel(c) }, 800, 800)
		warned := false
		for _, line := range frame.Model.Lines() {
			if line.Section == updatesview.Errors && strings.Contains(line.Text, "local-updates") {
				warned = true
			}
		}
		if warned != rejected {
			t.Fatal(frame.Model.Lines())
		}
	}
}

func TestAutomaticFailureSupersedesUpToDateInPanel(t *testing.T) {
	a, _, q, client := updateCommandFixture(t)
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	for _, offline := range []bool{false, true, false} {
		client.localRejected = offline
		client.check = func(context.Context) (updateexec.Candidate, error) {
			if offline {
				return nil, errors.New("offline")
			}
			return nil, nil
		}
		*updatePart[bool](a, "automatic") = offline
		r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", "{}"))
		*updatePart[bool](a, "automatic") = false
		if r.Status != "accepted" {
			t.Fatal(r)
		}
		awaitDiagnosticOwner(t, q)()
		var frame updates.Panel
		_ = ui.NewTester(func(c *ui.Context) { frame = a.updatesPanel(c) }, 800, 640)
		latest, retry := false, false
		for _, line := range frame.Model.Lines() {
			latest = latest || strings.Contains(line.Text, "当前已是最新版本")
			retry = retry || strings.Contains(line.Text, "上次检查失败")
		}
		if latest == offline || retry != offline || a.updates.Task().Err != "" || (a.updates.Summary(a.updatesHost()).LatestCheckOutcome == updatecheck.Failed) != offline || updateDisabled(a, "updates.check") != "" {
			t.Fatal(offline, frame.Model.Lines(), a.updates.Summary(a.updatesHost()))
		}
	}
}

func TestUpdatesUIShowsWhyAControlWasRefused(t *testing.T) {
	a, _, _, _ := managedUpdateCommandFixture(t)
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	var frame updates.Panel
	draw := ui.NewTester(func(c *ui.Context) { frame = a.updatesPanel(c) }, 800, 800)
	v, reason := frame.Model.Values(), "会话状态存储不可用，当前窗口已保留"
	a.resume.blocked = true
	if err := a.consumeUpdatesActions(frame, []updatesui.Action{{Kind: v.Primary.Kind, Source: "button", Scene: v.Scene, Token: v.Token, Key: v.Primary.Key}}); err == nil {
		t.Fatal("installed without a workspace that can be saved")
	}
	shown := func() bool {
		draw.Frame()
		return slices.ContainsFunc(frame.Model.Lines(), func(l updatesview.Line) bool { return l.Section == updatesview.Errors && l.Text == reason })
	}
	if !shown() {
		t.Fatal(frame.Model.Lines())
	}
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "updates"})
	openTestPanel(t, a, "app.updates", cmdexec.Args{})
	if shown() {
		t.Fatal("a new window shows the error of the last one")
	}
}

func TestAutomaticUpdateChecksWaitForPanelsAndRestarts(t *testing.T) {
	a, _, _, _, _ := restartCommandFixture(t)
	if a.resume.panels = nil; a.updatesHost().Environment().Occupied {
		t.Fatal("an idle application is occupied")
	}
	a.resume.panels = &savedPanels{}
	if !a.updatesHost().Environment().Occupied {
		t.Fatal("checks before the panels are restored")
	}
	a.resume.panels = nil
	if r := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`)); r.Status != "accepted" || !a.updatesHost().Environment().Occupied {
		t.Fatal("checks while the application restarts", r)
	}
}
