package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"xggit/internal/operation"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/updates"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"
)

// installProgress keeps each blocked worker's own progress callback.
var installProgress sync.Map

func reportInstallProgress(a *App, done, total int64) {
	report, _ := installProgress.Load(a)
	report.(func(int64, int64))(done, total)
}

func blockingManagedInstall(t *testing.T) (*App, chan func(), cmdexec.Result, func()) {
	t.Helper()
	a, _, q, candidate := managedUpdateCommandFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(release) }) }
	t.Cleanup(finish)
	t.Cleanup(func() { installProgress.Delete(a) })
	candidate.install = func(ctx context.Context, _ string, progress func(int64, int64)) error {
		progress(1, 10)
		installProgress.Store(a, progress)
		close(entered)
		<-ctx.Done()
		<-release
		return ctx.Err()
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("owned install did not start")
	}
	return a, q, r, finish
}

func TestUpdateCancelBindsOriginalExecutionAndWaitsForSettlement(t *testing.T) {
	a, q, original, finish := blockingManagedInstall(t)
	before := a.updates.Summary(a.updatesHost())
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "updates.cancel", Arguments: cmdexec.EncodeArgs(jobExample{TaskToken: before.CancelToken, ProjectionToken: before.Token})})
	facts := presentationFacts(result, "task.cancel.requested")
	if result.Status != "completed" || len(facts) != 1 || feature.TaskFact.In(facts[0].After).ExecutionID != original.RequestID || !feature.TaskFact.In(facts[0].After).Requested || updates.CheckFact.In(facts[0].After) == nil || updates.CheckFact.In(facts[0].After).Target != a.updates.Manager().Metadata().Target || !a.updates.Task().Busy || !a.updates.Summary(a.updatesHost()).CancelRequested {
		t.Fatal("cancel did not bind actual original task", result)
	}
	if a.updates.Summary(a.updatesHost()).Token == before.Token || a.updates.Summary(a.updatesHost()).CancelToken == before.CancelToken || updateDisabled(a, "updates.cancel") == "" {
		t.Fatal("request state did not invalidate repeated control")
	}
	if repeated := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`)); repeated.Status != "rejected" || len(presentationFacts(repeated, "task.cancel.requested")) != 0 {
		t.Fatal("repeated cancel fabricated another request", repeated)
	}
	if result := mustUICommandResult(t, a, original.RequestID); result.Status != "accepted" {
		t.Fatal("request ended original before acknowledgment", result.Status)
	}
	finish()
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, original.RequestID)
	data, ok := got.Data.(updatecontrol.InstallFact)
	if got.Status != "canceled" || !ok || data.CancelRequestID != result.RequestID || a.updates.Summary(a.updatesHost()).CancelRequested || a.updates.Task().Busy {
		t.Fatal("original settlement lost cancellation link", got.Status, got.Error, got.Data)
	}
}

func TestUpdateCancelCheckingDropsLateOfferAndCannotUseGenericSlot(t *testing.T) {
	a, _, q, checker := updateCommandFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(release) }) }
	t.Cleanup(finish)
	checker.check = func(ctx context.Context) (updateexec.Candidate, error) {
		close(entered)
		<-ctx.Done()
		<-release
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "1.1.0"}}, nil
	}
	original := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("check did not enter")
	}
	if generic := a.ExecuteUICommand(a.pageCommandRequest("task.cancel", `{"job":"updates"}`)); generic.Status != "rejected" || !a.updates.Task().Busy {
		t.Fatal("generic cancellation reached update slot", generic)
	}
	result := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`))
	if result.Status != "completed" || a.updates.Task().Busy || len(presentationFacts(result, "task.cancel.requested")) != 1 {
		t.Fatal(result)
	}
	if got := mustUICommandResult(t, a, original.RequestID); got.Status != "canceled" {
		t.Fatal(got.Status, got.Error)
	}
	finish()
	awaitDiagnosticOwner(t, q)()
	if updateCandidateVersion(a) != "" || updateControl(a).Checked() || a.updates.Summary(a.updatesHost()).LatestCheckAt != "" ||
		len(presentationFacts(mustUICommandResult(t, a, original.RequestID), "update.checked")) != 0 {
		t.Fatal("late canceled check published")
	}
}

func TestUpdateCancelOldControlAndStageCannotReachNewTask(t *testing.T) {
	a, q, original, finish := blockingManagedInstall(t)
	before := a.updates.Summary(a.updatesHost())
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{"taskToken":"old"}`)); got.Status != "rejected" || a.updates.Summary(a.updatesHost()).CancelRequested {
		t.Fatal("old control canceled original", got)
	}
	intent, err := prepareUpdate(a, "updates.cancel", formUpdateExample{TaskToken: before.CancelToken})
	if err != nil {
		t.Fatal(err)
	}
	reportInstallProgress(a, 10, 10)
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`)); got.Status != "rejected" {
		t.Fatal("verification stage accepted cancel", got)
	}
	execution, err := intent.start(cmdexec.Result{Version: 1, RequestID: operation.Token(), CommandID: "updates.cancel"})
	if err == nil {
		t.Fatal("stale prepared cancel survived critical-stage boundary", execution)
	}
	reportInstallProgress(a, 1, 10)
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`)); got.Status != "completed" {
		t.Fatal(got)
	}
	finish()
	awaitDiagnosticOwner(t, q)()
	if mustUICommandResult(t, a, original.RequestID).Status != "canceled" {
		t.Fatal("original did not settle")
	}
	next := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
	if next.Status != "accepted" {
		t.Fatal(next.Status, next.Error)
	}
	if got := a.ExecuteUICommand(UICommandRequest{Version: 1, ID: "updates.cancel", Arguments: cmdexec.EncodeArgs(jobExample{TaskToken: before.CancelToken, ProjectionToken: before.Token})}); got.Status != "rejected" {
		t.Fatal("old UI control canceled replacement task", got)
	}
	awaitDiagnosticOwner(t, q)()
	if got := mustUICommandResult(t, a, next.RequestID); got.Status != "completed" {
		t.Fatal(got.Status, got.Error)
	}
}

func TestUpdateCancelEarlyPreparationSettlesCancellation(t *testing.T) {
	for _, pause := range []time.Duration{0, 2 * time.Millisecond, 8 * time.Millisecond} {
		t.Run(pause.String(), func(t *testing.T) {
			a, _, q, candidate := managedUpdateCommandFixture(t)
			candidate.install = func(ctx context.Context, _ string, _ func(int64, int64)) error { <-ctx.Done(); return ctx.Err() }
			original := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
			if original.Status != "accepted" {
				t.Fatal(original.Status, original.Error)
			}
			if pause > 0 {
				time.Sleep(pause)
			}
			canceled := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`))
			if canceled.Status != "completed" {
				t.Fatal(canceled)
			}
			awaitDiagnosticOwner(t, q)()
			got := mustUICommandResult(t, a, original.RequestID)
			if got.Status != "canceled" || a.updates.State.Installing() || a.updates.Task().Busy {
				t.Fatal("prepare cancellation became business failure", got.Status, got.Error, got.Data)
			}
			actual, err := a.updates.Manager().Load()
			if err != nil || selfupdate.Pending(actual.Phase) || actual != a.updates.State.Transaction() {
				t.Fatal("canceled preparation retained an unretryable or mismatched journal", actual, err, a.updates.State.Transaction())
			}
			retry := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
			if retry.Status != "accepted" {
				t.Fatal("explicit retry blocked after settled cancellation", retry.Status, retry.Error)
			}
			if cancel := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`)); cancel.Status != "completed" {
				t.Fatal(cancel.Status, cancel.Error)
			}
			awaitDiagnosticOwner(t, q)()
			if got := mustUICommandResult(t, a, retry.RequestID); got.Status != "canceled" {
				t.Fatal(got.Status, got.Error)
			}

		})
	}
}

func TestUpdateCancelMissingOriginalContractOrWrongCommandFails(t *testing.T) {
	malformed := &App{prefs: defaults()}
	calls := 0
	malformed.updates.Task().Busy = true
	malformed.updates.Task().Cancel = func() { calls++ }
	if got := malformed.ExecuteUICommand(malformed.pageCommandRequest("updates.cancel", `{}`)); got.Status != "rejected" || calls != 0 {
		t.Fatal("unowned legacy slot was canceled", got, calls)
	}
	a, q, _, finish := blockingManagedInstall(t)
	intent, err := prepareUpdate(a, "updates.cancel", formUpdateExample{})
	if err != nil {
		t.Fatal(err)
	}
	if wrong, err := intent.start(cmdexec.Result{Version: UICommandSchema, RequestID: operation.Token(), CommandID: "task.cancel"}); err == nil || wrong != nil {
		t.Fatal("update cancellation entered generic slot command")
	}
	if err := intent.apply(a, &cmdexec.Execution{Result: cmdexec.Result{CommandID: "updates.cancel"}}); err == nil || updateControl(a).CancelRequested() {
		t.Fatal("missing original cancel contract accepted")
	}
	proper := startPrepared(t, intent, "updates.cancel")
	if duplicate, err := intent.start(proper.Result); err == nil || duplicate != nil {
		t.Fatal("the same preparation started twice")
	}
	other := cmdexec.New(proper.Result, proper.Kernel, intent)
	if err := intent.apply(a, other); err == nil || updateControl(a).CancelRequested() {
		t.Fatal("a different execution borrowed the prepared cancellation")
	}
	reportInstallProgress(a, 10, 10)
	err = intent.apply(a, proper)
	proper.Kernel.FinishBody(err)
	if err == nil || updateControl(a).CancelRequested() || len(executionResult(proper).Receipts) != 0 || !a.updates.Task().Busy {
		t.Fatal("prepared cancel crossed actual critical boundary", executionResult(proper), err)
	}
	reportInstallProgress(a, 1, 10)
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`)); got.Status != "completed" {
		t.Fatal(got)
	}
	finish()
	awaitDiagnosticOwner(t, q)()
	d, ok := findCommand("updates.cancel")
	if !ok || commandNeedsForm(d) {
		t.Fatal("optional task/version fence opened parameter form")
	}
}

func TestUpdateCancelRequestCannotHideActualRacingFailure(t *testing.T) {
	a, _, q, candidate := managedUpdateCommandFixture(t)
	entered := make(chan struct{})
	candidate.install = func(ctx context.Context, _ string, progress func(int64, int64)) error {
		progress(1, 10)
		close(entered)
		<-ctx.Done()
		return errors.New("owned download failed before cancellation")
	}
	original := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
	if original.Status != "accepted" {
		t.Fatal(original.Status, original.Error)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("original download did not start")
	}
	requested := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`))
	if requested.Status != "completed" {
		t.Fatal(requested)
	}
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, original.RequestID)
	data, ok := got.Data.(updatecontrol.InstallFact)
	if got.Status != "failed" || got.Error == nil || got.Error.Code != "update_install_failed" || !ok || data.CancelRequestID != requested.RequestID || !data.PreviousVerified || !data.TerminalSaved || data.Phase != "failed" || a.updates.State.Installing() || a.updates.Task().Busy {
		t.Fatal("cancel hid actual transaction failure", got.Status, got.Error, got.Data)
	}
}
