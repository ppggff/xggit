package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/updates"
	"xggit/internal/preferences"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"
)

type updateRecoveryFixtureClient struct {
	target string
	reveal func(context.Context, string, string) (updateexec.RevealResult, error)
}

func (c *updateRecoveryFixtureClient) Target() string { return c.target }
func (c *updateRecoveryFixtureClient) RevealRecovery(ctx context.Context, target, path string) (updateexec.RevealResult, error) {
	return c.reveal(ctx, target, path)
}

func installedRecoveryFixture(t *testing.T) (*App, *selfupdate.Manager, chan func(), *updateRecoveryFixtureClient) {
	t.Helper()
	a, m, q, _ := managedUpdateCommandFixture(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	if got := mustUICommandResult(t, a, r.RequestID); got.Status != "completed" {
		t.Fatal(got.Status, got.Error)
	}
	client := &updateRecoveryFixtureClient{target: m.Metadata().Target}
	client.reveal = func(context.Context, string, string) (updateexec.RevealResult, error) {
		return updateexec.RevealResult{Started: true, Accepted: true, ProcessID: 234}, nil
	}
	setRecoveryRevealer(a, client)
	t.Cleanup(func() { a.updates.RevealTask().Stop(); a.cancelUICommands() })
	return a, m, q, client
}

func TestUpdateRecoveryPublishesOriginalRetainedToolAndRequest(t *testing.T) {
	a, m, q, client := installedRecoveryFixture(t)
	tx := a.updates.State.Transaction()
	var called atomic.Int64
	client.reveal = func(ctx context.Context, target, path string) (updateexec.RevealResult, error) {
		called.Add(1)
		if ctx.Err() != nil || target != m.Metadata().Target || path != m.RecoveryScript(tx) {
			return updateexec.RevealResult{}, errors.New("wrong frozen target")
		}
		return updateexec.RevealResult{Started: true, Accepted: true, ProcessID: 234}, nil
	}
	before := a.updates.Summary(a.updatesHost())
	a.UIState()
	a.UIState()
	if called.Load() != 0 {
		t.Fatal("query launched reveal")
	}
	denied := withoutCommandEffect(t, a, "updates.recovery.reveal", `{}`, "update.recovery.reveal.accepted")
	if denied.Status != "failed" || called.Load() != 0 || len(denied.Tasks) != 0 || len(denied.Receipts) != 0 || a.updates.RevealTask().Busy {
		t.Fatal("reveal started without its acknowledgement", denied.Status, denied.Error)
	}
	r := a.ExecuteUICommand(UICommandRequest{Version: 1, ID: "updates.recovery.reveal", Arguments: cmdexec.EncodeArgs(actionExample{ProjectionToken: before.Token})})
	if r.Status != "accepted" || !a.updates.Summary(a.updatesHost()).RecoveryRevealing || a.updates.RevealTask().Binding != nil || a.updates.Task().Busy {
		t.Fatal("reveal did not use independent app task", r)
	}
	if repeat := a.ExecuteUICommand(a.pageCommandRequest("updates.recovery.reveal", `{}`)); repeat.Status != "rejected" {
		t.Fatal("duplicate location task started", repeat)
	}
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	fact, ok := got.Data.(updatecontrol.RevealFact)
	location, err := m.CaptureRecovery(tx)
	expected := location.Metadata()
	if got.Status != "completed" || !ok || err != nil || !fact.Started || !fact.Accepted || fact.ProcessID != 234 || fact.TransactionID != tx.ID || fact.Target != expected.Target || fact.Path != expected.Path || fact.SHA256 != expected.SHA256 || fact.Bytes != expected.Bytes || fact.TaskGeneration == 0 || len(presentationFacts(got, "update.recovery.reveal.accepted")) != 1 || called.Load() != 1 {
		t.Fatal("missing actual retained reveal", got.Status, got.Error, got.Data, expected, err)
	}
	facts := presentationFacts(got, "update.recovery.reveal.accepted")
	updates.RevealFact.In(facts[0].After).Path = "changed caller copy"
	if updates.RevealFact.In(presentationFacts(mustUICommandResult(t, a, r.RequestID), "update.recovery.reveal.accepted")[0].After).Path != expected.Path {
		t.Fatal("receipt projection leaked writable target")
	}
	if *updatePart[updatecontrol.RevealController](a, "reveals") != (updatecontrol.RevealController{}) || a.updates.RevealTask().Busy || a.updates.Summary(a.updatesHost()).RecoveryRevealing || !reflect.DeepEqual(taskGuardOf(a.commands.Execution(r.RequestID), a.updates.RevealTask().Seq), feature.Gone()) {
		t.Fatal("terminal retained recovery authority")
	}
	actual, err := m.Load()
	if err != nil || actual != tx {
		t.Fatal("reveal changed journal", actual, err)
	}
}

func TestUpdateRecoveryPublicationIsBoundToItsTask(t *testing.T) {
	a, m, q, _ := installedRecoveryFixture(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.recovery.reveal", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	slot := a.updates.RevealTask()
	e := a.commands.Execution(r.RequestID)
	want := []cmdkernel.RequestFence{
		{Lane: "update-recovery:" + a.updates.State.Transaction().ID, Generation: slot.Seq},
		{Lane: "update-manager:" + m.Metadata().Target, Generation: m.Metadata().Generation},
	}
	if got := taskGuardOf(e, slot.Seq).Requests; !slices.Equal(got, want) {
		t.Fatal("reveal guard lost a fence", got)
	}
	prior := a.commands.activeTask
	a.commands.activeTask = &cmdexec.Task{Slot: slot, Generation: slot.Seq, Execution: e}
	run := func(e *cmdexec.Execution, slot *cmdexec.Slot) bool {
		return commandAnswer{a, e, slot}.Live()
	}
	own, otherSlot, otherExecution := run(e, slot), run(e, a.updates.Task()), run(&cmdexec.Execution{Kernel: e.Kernel}, slot)
	a.commands.activeTask = prior
	if !own || otherSlot || otherExecution {
		t.Fatal("update run accepted another task", own, otherSlot, otherExecution)
	}
	awaitDiagnosticOwner(t, q)()
	if got := mustUICommandResult(t, a, r.RequestID); got.Status != "completed" {
		t.Fatal(got.Status, got.Error)
	}
}

func TestUpdateRecoveryActualFailureAndPartialRequest(t *testing.T) {
	for _, mode := range []string{"before-start", "after-start", "canceled", "deadline", "inconsistent-accept", "accept-with-error", "missing-pid", "not-accepted", "missing-file", "changed-journal"} {
		t.Run(mode, func(t *testing.T) {
			a, m, q, client := installedRecoveryFixture(t)
			a.updates.Task().Err = "original update error"
			var called atomic.Int64
			client.reveal = func(context.Context, string, string) (updateexec.RevealResult, error) {
				called.Add(1)
				switch mode {
				case "after-start":
					return updateexec.RevealResult{Started: true, ProcessID: 234}, errors.New("native helper failed")
				case "canceled":
					return updateexec.RevealResult{Started: true, ProcessID: 234}, context.Canceled
				case "deadline":
					return updateexec.RevealResult{}, context.DeadlineExceeded
				case "inconsistent-accept":
					return updateexec.RevealResult{Accepted: true, ProcessID: 234}, nil
				case "accept-with-error":
					return updateexec.RevealResult{Started: true, Accepted: true, ProcessID: 234}, errors.New("native helper failed")
				case "missing-pid":
					return updateexec.RevealResult{Started: true, Accepted: true}, nil
				case "not-accepted":
					return updateexec.RevealResult{}, nil
				}
				return updateexec.RevealResult{}, errors.New("native helper could not start")
			}
			switch mode {
			case "missing-file":
				if err := os.Remove(m.RecoveryScript(a.updates.State.Transaction())); err != nil {
					t.Fatal(err)
				}
			case "changed-journal":
				actual, err := m.Load()
				if err != nil {
					t.Fatal(err)
				}
				actual.Error = "changed saved transaction"
				b, _ := json.Marshal(actual)
				if err := os.WriteFile(m.Metadata().StateDir+"/updates/transaction.json", b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("updates.recovery.reveal", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			awaitDiagnosticOwner(t, q)()
			got := mustUICommandResult(t, a, r.RequestID)
			if mode != "canceled" && (a.updates.Summary(a.updatesHost()).RecoveryError == "" || a.updates.Summary(a.updatesHost()).Error != "original update error") {
				t.Fatal("reveal failure invisible or overwrote original update error", a.updates.Summary(a.updatesHost()))
			}
			want := "failed"
			if mode == "canceled" {
				want = "canceled"
			}
			if got.Status != want || len(presentationFacts(got, "update.recovery.reveal.accepted")) != 0 {
				t.Fatal("fabricated accepted request", mode, got.Status, got.Error, got.Data)
			}
			prefix := mode == "after-start" || mode == "canceled" || mode == "accept-with-error"
			if (len(presentationFacts(got, "update.recovery.reveal.started")) == 1) != prefix {
				t.Fatal("lost actual launch prefix", got.Status, got.Data)
			}
			if (mode == "missing-file" || mode == "changed-journal") && called.Load() != 0 {
				t.Fatal("unvalidated recovery file reached OS port")
			}
		})
	}
}

func TestUpdateRecoveryLateResultCannotPublishIntoReplacement(t *testing.T) {
	for _, mode := range []string{"manager", "backend", "transaction", "generation", "scope-close", "close"} {
		t.Run(mode, func(t *testing.T) {
			a, m, q, _ := installedRecoveryFixture(t)
			r := a.ExecuteUICommand(a.pageCommandRequest("updates.recovery.reveal", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			late := awaitDiagnosticOwner(t, q)
			sentinel := selfupdate.Transaction{ID: "replacement", Version: "8.0.0", Phase: "healthy"}
			switch mode {
			case "manager":
				setUpdateManager(a, &selfupdate.Manager{})
				setUpdateTransaction(a, sentinel)
			case "backend":
				setUpdateBackend(a, updates.NewBackend(nil, nil))
			case "transaction":
				setUpdateTransaction(a, sentinel)
			case "generation":
				a.updates.RevealTask().Stop()
			case "scope-close":
				m.Close()
			case "close":
				a.closing = true
				a.cancelUICommands()
				a.updates.RevealTask().Stop()
				m.Close()
			}
			late()
			got := mustUICommandResult(t, a, r.RequestID)
			if got.Status != "canceled" || len(presentationFacts(got, "update.recovery.reveal.accepted")) != 0 {
				t.Fatal("late recovery publication reached replacement", got.Status, got.Error)
			}
			if (mode == "manager" || mode == "transaction") && a.updates.State.Transaction() != sentinel {
				t.Fatal("late callback replaced journal projection")
			}
		})
	}
}

func TestUpdateRecoveryCloseCancelsOriginalWorkerAndRetainsScopeUntilAcknowledged(t *testing.T) {
	a, m, q, client := installedRecoveryFixture(t)
	entered, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(release) }) }
	t.Cleanup(finish)
	client.reveal = func(ctx context.Context, _, _ string) (updateexec.RevealResult, error) {
		close(entered)
		<-ctx.Done()
		close(canceled)
		<-release
		return updateexec.RevealResult{}, ctx.Err()
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.recovery.reveal", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not enter")
	}
	metadata := m.Metadata()
	a.closing = true
	a.cancelUICommands()
	a.updates.RevealTask().Stop()
	m.Close()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("worker lifetime did not cancel")
	}
	if replacement, err := selfupdate.Open(metadata.Target, metadata.StateDir, metadata.Identity, metadata.Version, metadata.Architecture); err == nil {
		replacement.Close()
		t.Fatal("manager lock released while original worker still active")
	}
	finish()
	awaitDiagnosticOwner(t, q)()
	if got := mustUICommandResult(t, a, r.RequestID); got.Status != "canceled" || len(presentationFacts(got, "update.recovery.reveal.accepted")) != 0 {
		t.Fatal(got.Status, got.Error)
	}
	replacement, err := selfupdate.Open(metadata.Target, metadata.StateDir, metadata.Identity, metadata.Version, metadata.Architecture)
	if err != nil {
		t.Fatal("worker did not release original locks", err)
	}
	replacement.Close()
}

func TestUpdateRecoveryRejectsMissingContractsAndRestorationDoesNotReplay(t *testing.T) {
	a, m, q, client := installedRecoveryFixture(t)
	var called atomic.Int64
	original := client.reveal
	client.reveal = func(ctx context.Context, target, path string) (updateexec.RevealResult, error) {
		called.Add(1)
		return original(ctx, target, path)
	}
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.recovery.reveal", `{"projectionToken":"old"}`)); got.Status != "rejected" {
		t.Fatal(got)
	}
	if a.taskOwnerAllowed(testUICommandExecution(t, "updates.recovery.reveal"), nil) {
		t.Fatal("missing formal contract accepted")
	}

	d, ok := findCommand("updates.recovery.reveal")
	if !ok || commandNeedsForm(d) || !d.async {
		t.Fatal("incorrect declaration", d)
	}
	openUpdates(a, true)
	editForm(a, func(f *preferences.Form) { f.GitExecutable = "unsubmitted recovery draft" })
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.recovery.reveal", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	bytes, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(bytes, &saved); err != nil {
		t.Fatal(err)
	}
	awaitDiagnosticOwner(t, q)()
	before := called.Load()
	tx, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{input: workspace.NewInputs(saved.Inputs, "", nil, "")}, uiPost: func(func()) {}}
	setUpdateManager(b, m)
	setUpdateBackend(b, *updatePart[*updates.Backend](a, "backend"))
	setUpdateTransaction(b, tx)
	for i := 0; i < 2; i++ {
		b.resume.panels = &saved.Panels
		b.restorePanels()
		b.UIState()
		if b.updates.RevealTask().Busy || *updatePart[updatecontrol.RevealController](b, "reveals") != (updatecontrol.RevealController{}) || b.updates.Summary(b.updatesHost()).RecoveryRevealing || b.updates.Summary(b.updatesHost()).RecoveryError != "" || !b.updates.State.Open() || b.commands.Count() != 0 || settingsForm(b).GitExecutable != "unsubmitted recovery draft" || called.Load() != before {
			t.Fatal("restoration replayed reveal or submitted input")
		}
	}
	setRecoveryRevealer(a, nil)
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.recovery.reveal", `{}`)); got.Status != "rejected" {
		t.Fatal("missing port accepted", got)
	}
}

func TestUpdateRecoveryButtonFailureIsVisibleAndRetryClearsOnlyItsError(t *testing.T) {
	a, _, q, client := installedRecoveryFixture(t)
	openUpdates(a, true)
	a.updates.Task().Err = "original check error"
	client.reveal = func(context.Context, string, string) (updateexec.RevealResult, error) {
		return updateexec.RevealResult{}, errors.New("owned reveal failure")
	}
	tt := ui.NewTester(func(c *ui.Context) { a.updatesView(c) }, 800, 800)
	if err := tt.Click("打开恢复工具位置"); err != nil {
		t.Fatal(err)
	}
	awaitDiagnosticOwner(t, q)()
	tt.Frame()
	if !tt.HasText("owned reveal failure") || !tt.HasText("original check error") {
		t.Fatal("actual button failure was hidden", tt.Texts())
	}
	client.reveal = func(context.Context, string, string) (updateexec.RevealResult, error) {
		return updateexec.RevealResult{Started: true, Accepted: true, ProcessID: 234}, nil
	}
	if err := tt.Click("打开恢复工具位置"); err != nil {
		t.Fatal(err)
	}
	if a.updates.Summary(a.updatesHost()).RecoveryError != "" || a.updates.Summary(a.updatesHost()).Error != "original check error" {
		t.Fatal("retry error reset crossed task ownership", a.updates.Summary(a.updatesHost()))
	}
	awaitDiagnosticOwner(t, q)()
	tt.Frame()
	if tt.HasText("owned reveal failure") || !tt.HasText("original check error") {
		t.Fatal("retry display retained wrong errors", tt.Texts())
	}
}
