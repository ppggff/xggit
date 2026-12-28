package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/operations"
	"xggit/internal/operation"
)

func retainedCommandRecord(t *testing.T, a *App, id string) operation.Record {
	t.Helper()
	for _, record := range a.actions.Snapshot() {
		if record.ID == id {
			return record
		}
	}
	t.Fatal("formal record missing", id)
	return operation.Record{}
}
func commandRecordCallback(t *testing.T, q chan func()) func() {
	t.Helper()
	select {
	case fn := <-q:
		return fn
	case <-time.After(10 * time.Second):
		t.Fatal("owned command callback missing")
	}
	return nil
}

func TestCommandRecordRealReadContinuationUsesOneKernelTerminal(t *testing.T) {
	a, p, _ := readingFixture(t)
	q := fileSelectionQueue(a)
	target := p.ParentAt(0)
	r := a.ExecuteUICommand(a.pageExportRequest("history.locate", historyMenuInput{Target: target}))
	if r.Status != "accepted" || retainedCommandRecord(t, a, r.ActionID).Status != "running" {
		t.Fatal("read was not pending", r.Status, r.Error)
	}
	commandRecordCallback(t, q)()
	mid, _ := a.UICommandResult(r.RequestID)
	if mid.Status != "accepted" || len(mid.Tasks) < 2 || retainedCommandRecord(t, a, r.ActionID).Status != "running" {
		t.Fatal("record finished before the actual dependent read", mid.Status, len(mid.Tasks))
	}
	done := waitReadLifecycle(t, a, q, mid)
	record := retainedCommandRecord(t, a, r.ActionID)
	if done.Status != "completed" || a.current().current().CommitID() != target || a.current().current().CurrentPath() == "" || a.current().current().files.Len() == 0 || record.Status != "succeeded" || !record.AfterApplied || len(record.Tasks) < 2 || record.Receipts.Summary().Count != len(done.Receipts) {
		t.Fatal("actual reading/receipt prefix was not retained", done.Status, record.Status, record.AfterApplied)
	}
	for _, task := range record.Tasks {
		if task.Result != "ok" {
			t.Fatal("successful read task not settled", task)
		}
	}
	e := a.commands.Execution(r.RequestID)
	if recordOf(e) != nil || e.OperationKind != "" || e.Kernel.OnTask != nil {
		t.Fatal("terminal retained record/business admission context")
	}
}

func TestCommandRecordCanceledReadRejectsLateCallbackAndNewerDraft(t *testing.T) {
	a, p, _ := readingFixture(t)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageExportRequest("history.locate", historyMenuInput{Target: p.ParentAt(0)}))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	late := commandRecordCallback(t, q)
	canceled := a.ExecuteUICommand(a.pageExportRequest("page.cancel", cmdexec.Empty{}))
	if canceled.Status != "completed" {
		t.Fatal("formal cancellation failed", canceled.Status, canceled.Error)
	}
	next := a.ExecuteUICommand(a.pageExportRequest("search.input", historyMenuInput{Page: p.ID(), Query: cmdexec.Text("later unsubmitted draft")}))
	if next.Status != "completed" {
		t.Fatal(next.Status, next.Error)
	}
	before := retainedCommandRecord(t, a, r.ActionID)
	late()
	done, _ := a.UICommandResult(r.RequestID)
	after := retainedCommandRecord(t, a, r.ActionID)
	if done.Status != "canceled" || len(done.Receipts) != 0 || after.Status != "canceled" || after.AfterApplied || p.timeline.Draft().Text() != "later unsubmitted draft" || !reflect.DeepEqual(before, after) {
		t.Fatal("late result relabeled a canceled execution", done.Status, after.Status, after.AfterApplied)
	}
}

func TestCommandRecordFailedReadKeepsItsActualInputPrefix(t *testing.T) {
	a, p, _ := readingFixture(t)
	q := fileSelectionQueue(a)
	a.prefs.GitExecutable = filepath.Join(t.TempDir(), "missing-git")
	r := a.ExecuteUICommand(a.pageExportRequest("history.search", historyMenuInput{Query: cmdexec.Text("actual input prefix"), Kind: "message"}))
	if r.Status != "accepted" || len(r.Receipts) == 0 {
		t.Fatal("input prefix not published before read", r.Status, r.Error)
	}
	done := waitReadLifecycle(t, a, q, r)
	record := retainedCommandRecord(t, a, r.ActionID)
	if done.Status != "failed" || record.Status != "partial" || !record.AfterApplied || record.Receipts.Summary().Count == 0 || p.timeline.Draft().Text() != "actual input prefix" {
		t.Fatal("failed read lost or fabricated its actual prefix", done.Status, record.Status, record.AfterApplied)
	}
}

func TestCommandRecordsSurviveDiagnosticsOffAndUseActualTraceIdentity(t *testing.T) {
	a, _, wait := readingFixture(t)
	old := diagnostic.Default.Config()
	defer diagnostic.Default.Configure(old)
	cfg := diagnostic.Defaults()
	cfg.Level = "off"
	diagnostic.Default.Configure(cfg)
	off := readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("First"), Kind: "message"})
	if record := retainedCommandRecord(t, a, off.ActionID); record.Status != "succeeded" || !record.AfterApplied {
		t.Fatal("diagnostics disabled execution recording")
	}
	cfg.Level = "info"
	diagnostic.Default.Configure(cfg)
	on := readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("Second"), Kind: "message"})
	found := false
	for _, entry := range diagnostic.Default.Snapshot() {
		if entry.ActionID == on.ActionID {
			found = true
		}
	}
	if !found {
		t.Fatal("real Git diagnostics lost the original formal action")
	}
	record := retainedCommandRecord(t, a, on.ActionID)
	if len(record.Tasks) == 0 || record.Tasks[0].Run == "" || record.Tasks[0].ID == 0 {
		t.Fatal("record borrowed no actual diagnostic task", record.Tasks)
	}
}

func TestCommandRecordNoEffectAndSaveFailureDoNotInventApplication(t *testing.T) {
	a, s, p := operationFixture(t)
	{
		nextQuery := p.timeline.Query()
		nextQuery.Exact = make([]string, 10000)
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		updatedCommit := p.Commit()
		updatedCommit.Message = "private full body not retained"
		p.installPageState(p.WithCommit(updatedCommit))
	}
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", blocked)
	failed := a.ExecuteUICommand(a.pageExportRequest("favorite.set", referenceMenuInput{Kind: "branch", Target: "refs/heads/main", Enabled: cmdexec.Bool(true)}))
	record := retainedCommandRecord(t, a, failed.ActionID)
	if failed.Status != "failed" || record.Status != "failed" || record.AfterApplied || len(failed.Receipts) != 0 || len(a.prefs.Stars[s.repo.Identity()]) != 0 || len(record.Before) > operation.MaxStateBytes || strings.Contains(string(record.Before), "private full body") {
		t.Fatal("save failure invented application", failed.Status, record.Status, record.AfterApplied)
	}
	var state operations.Snapshot[savedPage]
	if err := json.Unmarshal(record.Before, &state); err != nil || state.Complete {
		t.Fatal("unbounded snapshot claimed complete", err)
	}
	noop := a.ExecuteUICommand(a.pageExportRequest("favorite.set", referenceMenuInput{Kind: "branch", Target: "refs/heads/main", Enabled: cmdexec.Bool(false)}))
	record = retainedCommandRecord(t, a, noop.ActionID)
	if noop.Status != "completed" || record.Status != "succeeded" || record.AfterApplied || len(noop.Receipts) != 0 || noop.CommittedToken != nil {
		t.Fatal("idempotent completion invented actual changes", noop.Status, record.Status, record.AfterApplied)
	}
}

func TestCommandTaskSuccessAndUIChangeCannotInventReceipt(t *testing.T) {
	a, _, p := operationFixture(t)
	intent, err := a.finishPanelOpen(&panelOpenIntent{panel: "operations", close: []string{"commands"}})
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.newAuxiliaryExecution(cmdexec.Result{Version: UICommandSchema, RequestID: "test-record-task", CommandID: "operations.open"}, intent)
	if err != nil {
		t.Fatal(err)
	}
	a.beginCommandRecord(e, "open-panel", "operations.open", nil, UICommandRequest{Source: "test"}, 0)
	task, err := e.Kernel.BeginTask("observed-read", e.Kernel.Guard, true)
	if err != nil {
		t.Fatal(err)
	}
	a.observeCommandTask(e, task.State.ID, "observed-read", "run", 1)
	e.Kernel.FinishBody(nil)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unrelated UI state"))
	task.Finish(nil)
	record := retainedCommandRecord(t, a, e.Result.ActionID)
	if record.Status != "succeeded" || record.AfterApplied || record.Receipts.Summary().Count != 0 || len(record.Tasks) != 1 || record.Tasks[0].Result != "ok" || strings.Contains(string(record.After), p.timeline.Draft().Text()) {
		t.Fatal("task counter or UI snapshot became business application", record.Status, record.AfterApplied)
	}
	// The low-level kernel still cannot observe an invalid parent context as success.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cmdkernel.New(canceled, cmdkernel.Start{ExecutionID: "canceled", CommandID: "test"}); err == nil {
		t.Fatal("canceled admission accepted")
	}
}

func TestCommandRecordNestedPartialFreezesActualPrefixBeforeLaterDraft(t *testing.T) {
	a, p, _ := definitionFixture(t)
	child := saveSequence(t, a, `{"name":"child","steps":[{"command":"editor.configure","arguments":{"scope":"defaults","columns":"1"}},{"command":"history.search","arguments":{"query":"First","kind":"message"}}]}`)
	root := saveSequence(t, a, fmt.Sprintf(`{"name":"parent","steps":[{"command":%q}]}`, child))
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	for !p.primaryJob.Busy {
		commandRecordCallback(t, q)()
	}
	late := commandRecordCallback(t, q)
	var originals []operation.Record
	for _, record := range a.actions.Snapshot() {
		if record.Command != nil && (record.Command.RequestID == r.RequestID || record.Command.ID == child && record.Command.RootRequestID == r.RequestID) {
			originals = append(originals, record)
			if !record.AfterApplied || record.Receipts.Summary().Count < 2 || !strings.Contains(string(record.After), "First") {
				t.Fatal("running parent lost actual child effects", record.Command.ID, record.Receipts.Summary())
			}
		}
	}
	if len(originals) != 2 {
		t.Fatal("nested records missing", len(originals))
	}
	input := a.ExecuteUICommand(a.pageExportRequest("search.input", historyMenuInput{Page: p.ID(), Query: cmdexec.Text("newer unsubmitted draft")}))
	if input.Status != "completed" {
		t.Fatal(input.Status, input.Error)
	}
	auxiliaryRun(t, a, "commands.sequence.cancel", formExample{Target: r.RequestID})
	final, _ := a.UICommandResult(r.RequestID)
	if final.Status != "partial" || !sequenceView(t, final).HasEffects || p.timeline.Draft().Text() != "newer unsubmitted draft" {
		t.Fatal("partial prefix lost", final.Status)
	}
	for _, original := range originals {
		record := retainedCommandRecord(t, a, original.ID)
		if record.Status != "partial" || !record.AfterApplied || !reflect.DeepEqual(record.After, original.After) || !reflect.DeepEqual(record.Receipts, original.Receipts) {
			t.Fatal("terminal swallowed a later draft or lost child facts", record.Command.ID, record.Status)
		}
	}
	before := a.actions.Snapshot()
	late()
	if !reflect.DeepEqual(before, a.actions.Snapshot()) {
		t.Fatal("late callback changed sealed records")
	}
}

func TestCommandRecordBackgroundOpenSnapshotsActualRepository(t *testing.T) {
	a, _, _ := readingFixture(t)
	b, bp, _ := readingFixture(t)
	c, cp, _ := readingFixture(t)
	bs, cs := b.current(), c.current()
	a.sessions.Append(bs, cs)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageExportRequest("repo.open", sourceExample{Path: bp.repo.Location()}))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	late := commandRecordCallback(t, q)
	activated := a.ExecuteUICommand(a.pageExportRequest("repo.activate", cmdexec.Address{Repository: a.repositoryCommandKey(cs)}))
	if activated.Status != "completed" {
		t.Fatal(activated.Status, activated.Error)
	}
	late()
	r, _ = a.UICommandResult(r.RequestID)
	r = waitReadLifecycle(t, a, q, r)
	record := retainedCommandRecord(t, a, r.ActionID)
	var state operations.Snapshot[savedPage]
	if err := json.Unmarshal(record.After, &state); err != nil {
		t.Fatal(err)
	}
	if r.Status != "completed" || a.current() != cs || cs.current() != cp || record.RepositoryPath != bp.repo.Location() || state.Worktree != bp.repo.Path || state.PageID != bp.ID() || len(presentationFacts(r, "repository.activated")) != 1 {
		t.Fatal("background publication borrowed foreground identity", r.Status, record.RepositoryPath, state.Worktree, state.PageID)
	}
}
