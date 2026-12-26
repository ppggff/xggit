package app

import (
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"

	"github.com/egoist/mygo"
)

func TestDiagnosticCancelJobRequestUsesSameOwnedGroupContract(t *testing.T) {
	a, _, q := diagnosticLifetimeFixture(t)
	watchLogs(t, a, q)
	*logTask(a) = cmdexec.Slot{Busy: true, Seq: 4}
	*logFollow(a) = cmdexec.Slot{Busy: true, Seq: 9}
	request := a.jobCancelRequest(logTask(a))
	if request == nil || request.ID != "diagnostics.cancel" {
		t.Fatal("paired log reader lost its explicit cancellation contract")
	}
	a.ExecuteUICommand(*request)
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if r.CommandID != "diagnostics.cancel" || r.Status != "completed" || logTask(a).Busy || logFollow(a).Busy || logState(a).Watching || len(presentationFacts(r, "task.cancel.requested")) != 2 {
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
	stopped := 0
	*logFollow(a) = cmdexec.Slot{Busy: true, Seq: 11, Cancel: func() { stopped++ }}
	undoCanceled := 0
	s := a.current()
	s.undoRun.cancel = func() { undoCanceled++ }
	defer func() { s.undoRun.cancel = nil }()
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
	before := logState(a).Snapshot.Version
	done := a.ExecuteUICommand(*request)
	facts := presentationFacts(done, "task.cancel.requested")
	if done.Status != "completed" || len(facts) != 2 || len((*feature.TasksFact.In(*done.Target))) != 2 || feature.TaskFact.In(facts[0].After).ExecutionID != r.RequestID || feature.TaskFact.In(facts[1].After).Name != "diagnostics-live" || feature.TaskFact.In(facts[1].After).Generation != 11 || logTask(a).Busy || logFollow(a).Busy || stopped != 1 || undoCanceled != 0 || logState(a).Watching || a.UIState().Diagnostics.Watching {
		t.Fatal("group cancellation lost original targets, scope or unrelated Undo", done.Status, done.Error)
	}
	late()
	original, _ := a.UICommandResult(r.RequestID)
	if original.Status != "canceled" || len(presentationFacts(original, "log.snapshot.loaded")) != 0 || logState(a).Snapshot.Version != before {
		t.Fatal("canceled read installed late results", original.Status)
	}
	(*feature.TasksFact.In(*done.Target))[1].Name = "mutate returned target"
	cached, _ := a.UICommandResult(done.RequestID)
	if (*feature.TasksFact.In(*cached.Target))[1].Name != "diagnostics-live" {
		t.Fatal("result shared targets")
	}
}

func TestDiagnosticCancelRejectsOldPairedGenerationAndMissingContract(t *testing.T) {
	a, _, q := diagnosticLifetimeFixture(t)
	watchLogs(t, a, q)
	*logTask(a) = cmdexec.Slot{Busy: true, Seq: 4}
	*logFollow(a) = cmdexec.Slot{Busy: true, Seq: 9}
	request := a.jobCancelRequest(logTask(a))
	logFollow(a).Seq++ // Same console, only the paired task changed.
	if result := a.ExecuteUICommand(*request); result.Status != "rejected" {
		t.Fatal("old button canceled newer pair", result.Status, result.Error)
	}
	if !logTask(a).Busy || !logFollow(a).Busy || logFollow(a).Seq != 10 || !logState(a).Watching {
		t.Fatal("stale cancellation touched live tasks")
	}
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
	request := a.jobCancelRequest(a.exports.Slot())
	if request == nil || request.ID != "diagnostics.cancel" {
		t.Fatal("original export has no canonical cancellation")
	}
	diagnosticExecute(t, a, "close", `{}`)
	// A live reading pulse must not invalidate an unrelated frozen export token.
	logFollow(a).Seq++
	result := a.ExecuteUICommand(*request)
	if result.Status != "completed" || a.exports.Slot().Busy || len(presentationFacts(result, "task.cancel.requested")) != 1 || feature.TaskFact.In(*result.Target).ExecutionID != original.RequestID {
		t.Fatal("closed source lost its application export cancellation", result.Status, result.Error)
	}
	late()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("canceled closed-source export installed destination", err)
	}
	stopped := 0
	*a.exports.Slot() = cmdexec.Slot{Busy: true, Seq: 8, Cancel: func() { stopped++ }}
	if result := a.ExecuteUICommand(*request); result.Status != "rejected" || !a.exports.Slot().Busy || stopped != 0 {
		t.Fatal("old diagnostic cancel stopped another feature export", result.Status)
	}
	if next := a.jobCancelRequest(a.exports.Slot()); next == nil || next.ID != "task.cancel" {
		t.Fatal("unowned export was labeled diagnostic")
	}
	a.exports.Slot().Stop()
}

func TestDiagnosticCancelReadOnlyAndFollowOnlyReleaseOriginalLifetime(t *testing.T) {
	for _, mode := range []string{"read", "follow"} {
		t.Run(mode, func(t *testing.T) {
			a, _, q := diagnosticLifetimeFixture(t)
			watchLogs(t, a, q)
			j := logTask(a)
			if mode == "follow" {
				j = logFollow(a)
			}
			*j = cmdexec.Slot{Busy: true, Seq: 3}
			r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.cancel", `{"target":"read"}`))
			if r.Status != "completed" || len((*feature.TasksFact.In(*r.Target))) != 1 || j.Busy || j.Seq != 4 || logState(a).Watching {
				t.Fatal("single original read was not canceled", mode, r.Status, r.Error)
			}
		})
	}
}

func TestDiagnosticCancelSnapshotRestoresReadingAndDraftWithoutReplayingCancellation(t *testing.T) {
	a, _, q := diagnosticLifetimeFixture(t)
	setLogs(a, func(v *logs.Saved) { v.Logs.Query = "retained reading filter" })
	watchLogs(t, a, q)
	*logTask(a) = cmdexec.Slot{Busy: true, Seq: 7}
	oldToken := a.logs.CancelToken(a.logsHost(), "read")
	diagnosticExecute(t, a, "cancel", `{"target":"read"}`)
	reading := a.logs.Save().Logs
	b := diagnosticCommandFixture(t)
	q = fileSelectionQueue(b)
	t.Cleanup(func() { logTask(b).Stop(); logFollow(b).Stop(); b.logs.Release() })
	restoreLogs(b, reading)
	b.restoreCommandPanel(savedCommandPanel{Open: true, ID: "diagnostics.cancel", Values: map[string]string{"target": "read", "taskToken": oldToken}})
	if logTask(b).Busy || logFollow(b).Busy || logState(b).Watching || len(b.commands.executions) != 0 || len(b.actions.Snapshot()) != 0 || b.logs.State.Query() != reading.Query || b.commands.panel.values["taskToken"] != oldToken {
		t.Fatal("saved cancellation draft or paused runtime was replayed")
	}
	// Reopening a saved scene starts independent derived reading. It does not
	// resume the old user root or turn a saved token into current authority.
	b.logs.Resume(b.logsHost())
	if !logTask(b).Busy || logTask(b).Command != nil {
		t.Fatal("scene reading borrowed a user command")
	}
	r := b.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "diagnostics.cancel", Arguments: b.panelCommandArguments(mustDiagnosticSpec(t, "diagnostics.cancel"))})
	if r.Status != "rejected" || !logTask(b).Busy {
		t.Fatal("restored old token canceled a new scene read", r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	if logTask(b).Busy || !b.UIState().Diagnostics.Watching || b.logs.State.Query() != reading.Query || len(b.actions.Snapshot()) != 0 {
		t.Fatal("independent scene read replayed or lost saved business reading")
	}
}
