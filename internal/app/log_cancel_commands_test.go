package app

import (
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"

	"github.com/egoist/mygo"
)

func TestDiagnosticCancelJobRequestUsesSameOwnedGroupContract(t *testing.T) {
	a, store, _ := diagnosticLifetimeFixture(t)
	before := a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
	a.diagnostic.job = cmdexec.Slot{Busy: true, Seq: 4}
	a.diagnostic.liveJob = cmdexec.Slot{Busy: true, Seq: 9}
	request := a.jobCancelRequest(&a.diagnostic.job)
	if request == nil || request.ID != "diagnostics.cancel" {
		t.Fatal("paired log reader lost its explicit cancellation contract")
	}
	a.ExecuteUICommand(*request)
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if r.CommandID != "diagnostics.cancel" || r.Status != "completed" || a.diagnostic.job.Busy || a.diagnostic.liveJob.Busy || before.ctx.Err() == nil || a.diagnostic.lifetime != nil || len(presentationFacts(r, "task.cancel.requested")) != 2 {
		t.Fatal("job control had different cancellation semantics", r.CommandID, r.Status, r.Error)
	}
}

func TestDiagnosticCancelUIReferenceOwnsReadGroupAndLateResult(t *testing.T) {
	a, store, q := diagnosticLifetimeFixture(t)
	_, finish := store.Begin(t.Context(), "", "git", "log")
	finish("ok", 0)
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.refresh", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	late := awaitDiagnosticOwner(t, q)
	life := a.diagnostic.lifetime
	stopped := 0
	a.diagnostic.liveJob = cmdexec.Slot{Busy: true, Seq: 11, Cancel: func() { stopped++ }}
	undoCanceled := 0
	s := a.current()
	s.undo.cancel = func() { undoCanceled++ }
	defer func() { s.undo.cancel = nil }()
	state := a.UIState()
	var request *UICommandRequest
	for _, j := range state.Jobs {
		if j.Name == "diagnostics" {
			request = j.Cancel
		}
	}
	if request == nil || request.ID != "diagnostics.cancel" {
		t.Fatal("UI reference did not share log group semantics")
	}
	before := diagnosticSliceIdentity(a.diagnostic.entries)
	done := a.ExecuteUICommand(*request)
	facts := presentationFacts(done, "task.cancel.requested")
	if done.Status != "completed" || len(facts) != 2 || len((*feature.TasksFact.In(*done.Target))) != 2 || feature.TaskFact.In(facts[0].After).ExecutionID != r.RequestID || feature.TaskFact.In(facts[1].After).Name != "diagnostics-live" || feature.TaskFact.In(facts[1].After).Generation != 11 || a.diagnostic.job.Busy || a.diagnostic.liveJob.Busy || stopped != 1 || undoCanceled != 0 || a.diagnostic.lifetime != nil || life.ctx.Err() == nil || a.UIState().Diagnostics.Watching {
		t.Fatal("group cancellation lost original targets, scope or unrelated Undo", done.Status, done.Error)
	}
	late()
	original, _ := a.UICommandResult(r.RequestID)
	if original.Status != "canceled" || len(presentationFacts(original, "log.snapshot.loaded")) != 0 || diagnosticSliceIdentity(a.diagnostic.entries) != before {
		t.Fatal("canceled read installed late results", original.Status)
	}
	(*feature.TasksFact.In(*done.Target))[1].Name = "mutate returned target"
	cached, _ := a.UICommandResult(done.RequestID)
	if (*feature.TasksFact.In(*cached.Target))[1].Name != "diagnostics-live" || cancelOf(a.commands.executions[done.RequestID]).related != nil || cancelOf(a.commands.executions[done.RequestID]).logLifetime != nil {
		t.Fatal("result shared targets or terminal retained job authority")
	}
}

func TestDiagnosticCancelRejectsOldPairedGenerationAndMissingContract(t *testing.T) {
	for _, mode := range []string{"request", "prepared"} {
		t.Run(mode, func(t *testing.T) {
			a, store, _ := diagnosticLifetimeFixture(t)
			a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
			a.diagnostic.job = cmdexec.Slot{Busy: true, Seq: 4}
			a.diagnostic.liveJob = cmdexec.Slot{Busy: true, Seq: 9}
			request := a.jobCancelRequest(&a.diagnostic.job)
			v, err := a.resolveDiagnosticCancel(cmdexec.Args{Target: "read", TaskToken: a.diagnosticCancelToken("read")})
			if err != nil {
				t.Fatal(err)
			}
			e, err := a.newTaskCancelExecution(cmdexec.Result{RequestID: "prepared-log-cancel", CommandID: "diagnostics.cancel"}, v)
			if err != nil {
				t.Fatal(err)
			}
			a.diagnostic.liveJob.Seq++ // Same console, only the paired task changed.
			if mode == "request" {
				if result := a.ExecuteUICommand(*request); result.Status != "rejected" {
					t.Fatal("old button canceled newer pair", result.Status, result.Error)
				}
			} else {
				if err := a.applyTaskCancel(e); err == nil || len(e.Kernel.Result.Receipts) != 0 {
					t.Fatal("prepared plan canceled replacement")
				}
			}
			if !a.diagnostic.job.Busy || !a.diagnostic.liveJob.Busy || a.diagnostic.liveJob.Seq != 10 || a.diagnostic.lifetime == nil {
				t.Fatal("stale cancellation touched live tasks")
			}
			e.Kernel.Cancel("fixture_done", "done")
		})
	}
	a := diagnosticCommandFixture(t)
	if err := a.applyTaskCancel(&cmdexec.Execution{Result: cmdexec.Result{CommandID: "diagnostics.cancel"}}); err == nil {
		t.Fatal("missing cancel contract accepted")
	}

}

func TestDiagnosticCancelExportKeepsScopeAfterConsoleCloseAndRejectsOtherExport(t *testing.T) {
	a := diagnosticCommandFixture(t)
	q := fileSelectionQueue(a)
	path := filepath.Join(t.TempDir(), "canceled.txt")
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
	original := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.export", `{"scope":"filtered"}`))
	if original.Status != "accepted" {
		t.Fatal(original.Status, original.Error)
	}
	late := awaitDiagnosticOwner(t, q)
	request := a.jobCancelRequest(&a.exportJob)
	if request == nil || request.ID != "diagnostics.cancel" {
		t.Fatal("original export has no canonical cancellation")
	}
	diagnosticExecute(t, a, "close", `{}`)
	// A live reading pulse must not invalidate an unrelated frozen export token.
	a.diagnostic.liveJob.Seq++
	result := a.ExecuteUICommand(*request)
	if result.Status != "completed" || a.exportJob.Busy || len(presentationFacts(result, "task.cancel.requested")) != 1 || feature.TaskFact.In(*result.Target).ExecutionID != original.RequestID {
		t.Fatal("closed source lost its application export cancellation", result.Status, result.Error)
	}
	late()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("canceled closed-source export installed destination", err)
	}
	stopped := 0
	a.exportJob = cmdexec.Slot{Busy: true, Seq: 8, Cancel: func() { stopped++ }}
	a.diagnostic.exportGeneration = 8 // A counter alone does not prove actual ownership.
	if result := a.ExecuteUICommand(*request); result.Status != "rejected" || !a.exportJob.Busy || stopped != 0 {
		t.Fatal("old diagnostic cancel stopped another feature export", result.Status)
	}
	if next := a.jobCancelRequest(&a.exportJob); next == nil || next.ID != "task.cancel" {
		t.Fatal("unowned export was labeled diagnostic")
	}
	a.exportJob.Stop()
}

func TestDiagnosticCancelDoesNotStopReplacementCreatedByOriginalCallback(t *testing.T) {
	a, store, _ := diagnosticLifetimeFixture(t)
	a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
	a.diagnostic.liveJob = cmdexec.Slot{Busy: true, Seq: 9}
	newStopped := 0
	a.diagnostic.job = cmdexec.Slot{Busy: true, Seq: 4, OnResult: func(error) {
		a.diagnostic.liveJob.Stop()
		a.diagnostic.liveJob = cmdexec.Slot{Busy: true, Seq: 10, Cancel: func() { newStopped++ }}
		a.diagnostic.consoleEpoch++
		a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
	}}
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.cancel", `{"target":"read"}`))
	if r.Status != "completed" || len(presentationFacts(r, "task.cancel.requested")) != 2 || !a.diagnostic.liveJob.Busy || a.diagnostic.liveJob.Seq != 10 || newStopped != 0 || a.diagnostic.lifetime == nil || !a.UIState().Diagnostics.Watching {
		t.Fatal("old cancellation consumed a replacement from terminal callback", r.Status, r.Error)
	}
}

func TestDiagnosticCancelReadOnlyAndFollowOnlyReleaseOriginalLifetime(t *testing.T) {
	for _, mode := range []string{"read", "follow"} {
		t.Run(mode, func(t *testing.T) {
			a, store, _ := diagnosticLifetimeFixture(t)
			life := a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
			j := &a.diagnostic.job
			if mode == "follow" {
				j = &a.diagnostic.liveJob
			}
			*j = cmdexec.Slot{Busy: true, Seq: 3}
			r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.cancel", `{"target":"read"}`))
			if r.Status != "completed" || len((*feature.TasksFact.In(*r.Target))) != 1 || j.Busy || j.Seq != 4 || a.diagnostic.lifetime != nil || life.ctx.Err() == nil {
				t.Fatal("single original read was not canceled", mode, r.Status, r.Error)
			}
		})
	}
}

func TestDiagnosticCancelSnapshotRestoresReadingAndDraftWithoutReplayingCancellation(t *testing.T) {
	a, store, _ := diagnosticLifetimeFixture(t)
	a.diagnostic.query = "retained reading filter"
	a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
	a.diagnostic.job = cmdexec.Slot{Busy: true, Seq: 7}
	oldToken := a.diagnosticCancelToken("read")
	diagnosticExecute(t, a, "cancel", `{"target":"read"}`)
	reading := a.snapshotLogView()
	b := diagnosticCommandFixture(t)
	q := fileSelectionQueue(b)
	t.Cleanup(func() { b.diagnostic.job.Stop(); b.diagnostic.liveJob.Stop(); b.releaseDiagnosticLifetime() })
	b.restoreLogView(reading)
	b.restoreCommandPanel(savedCommandPanel{Open: true, ID: "diagnostics.cancel", Values: map[string]string{"target": "read", "taskToken": oldToken}})
	if b.diagnostic.job.Busy || b.diagnostic.liveJob.Busy || b.diagnostic.lifetime != nil || len(b.commands.executions) != 0 || len(b.actions.Snapshot()) != 0 || b.diagnostic.query != reading.Query || b.commands.panel.values["taskToken"] != oldToken {
		t.Fatal("saved cancellation draft or paused runtime was replayed")
	}
	// Reopening a saved scene starts independent derived reading. It does not
	// resume the old user root or turn a saved token into current authority.
	b.startDiagnosticSceneRead()
	if !b.diagnostic.job.Busy || b.diagnostic.job.Command != nil {
		t.Fatal("scene reading borrowed a user command")
	}
	r := b.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "diagnostics.cancel", Arguments: b.panelCommandArguments(mustDiagnosticSpec(t, "diagnostics.cancel"))})
	if r.Status != "rejected" || !b.diagnostic.job.Busy {
		t.Fatal("restored old token canceled a new scene read", r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	if b.diagnostic.job.Busy || !b.UIState().Diagnostics.Watching || b.diagnostic.query != reading.Query || len(b.actions.Snapshot()) != 0 {
		t.Fatal("independent scene read replayed or lost saved business reading")
	}
}
