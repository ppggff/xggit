package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
)

func TestHistoryInputPreparationOwnsTargetAndDoesNotPublish(t *testing.T) {
	a, p, _ := readingFixture(t)
	text := "First"
	before := a.UIState().Token
	old := p.timeline.InputSnapshot()
	v, err := a.prepareHistoryCommand(history.Plan{Command: "history.search", Query: &text, Kind: "message"})
	if err != nil {
		t.Fatal(err)
	}
	text = "changed external pointer"
	if v.inputs == nil || v.inputs.Text() != "First" || !reflect.DeepEqual(p.timeline.InputSnapshot(), old) || a.UIState().Token != before || p.primaryJob.Busy {
		t.Fatal("preparation wrote live inputs or retained argument pointer")
	}
	if _, err := a.prepareHistoryCommand(history.Plan{Command: "future.unhandled"}); err == nil {
		t.Fatal("missing reader contract admitted")
	}
	if err := a.applyReadLifecycle(cmdexec.New(cmdexec.Result{}, nil, &readLifecycleIntent{route: "future.unhandled"})); err == nil {
		t.Fatal("missing reader handler silently succeeded")
	}
}
func TestHistoryInputsActualFactsAreSeparateFromReadAndLaterDraft(t *testing.T) {
	a, p, wait := readingFixture(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"query":"First","kind":"message"}`))
	if r.Status != "accepted" || p.timeline.Draft().Text() != "First" || p.timeline.Query().Text != "Second" || len(presentationFacts(r, "history.inputs.applied")) != 1 || len(presentationFacts(r, "page.body.ready")) != 0 {
		t.Fatal("input publication was confused with successful history", r.Status, r.Error)
	}
	fact := presentationFacts(r, "history.inputs.applied")[0]
	if historyInputsFact.In(fact.After) == nil || fact.After.Owner.PageID != p.ID() || historyInputsFact.In(fact.Before).Key == historyInputsFact.In(fact.After).Key {
		t.Fatal("missing actual inputs/owner")
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("later unsent draft"))
	got := wait(r)
	if got.Status != "completed" || p.timeline.Query().Text != "First" || p.timeline.Draft().Text() != "later unsent draft" || len(presentationFacts(got, "page.body.ready")) == 0 {
		t.Fatal("read lost fixed intent or overwrote later input", got.Status, got.Error)
	}
	// Public targets/facts are detached scalar values.
	historyInputsFact.In(fact.After).Key = "changed"
	frozen := mustUICommandResult(t, a, r.RequestID)
	if historyInputsFact.In(presentationFacts(frozen, "history.inputs.applied")[0].After).Key == "changed" {
		t.Fatal("receipt aliases cached target")
	}
}
func TestHistoryInputsFailureCancellationAndReplacementKeepActualPrefix(t *testing.T) {
	for _, mode := range []string{"failure", "cancel", "replacement"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			applied := p.timeline.Query().Clone()
			if mode == "failure" {
				a.prefs.GitExecutable = filepath.Join(t.TempDir(), "missing-git")
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("history.filter.add", `{"path":"README.md"}`))
			if r.Status != "accepted" || len(p.queries.Requested().Query.Filters) != 1 || !reflect.DeepEqual(p.timeline.Query(), applied) || len(presentationFacts(r, "history.inputs.applied")) != 1 {
				t.Fatal("missing accepted actual prefix", r.Status, r.Error)
			}
			var replacement *page
			if mode == "cancel" {
				cancel := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{}`))
				if cancel.Status != "completed" {
					t.Fatal(cancel.Error)
				}
			}
			if mode == "replacement" {
				replacement = newPage(p.repo, "replacement", "history")
				replacement.installPageState(replacement.WithID(p.ID()))
				s.pages.Replace(0, replacement)
			}
			got := wait(r)
			want := "canceled"
			if mode == "failure" {
				want = "failed"
			}
			if got.Status != want || !reflect.DeepEqual(p.timeline.Query(), applied) || len(presentationFacts(got, "history.inputs.applied")) != 1 || len(presentationFacts(got, "page.body.ready")) != 0 {
				t.Fatal("failed read claimed success or lost prefix", mode, got.Status, got.Error)
			}
			if replacement != nil && (replacement.timeline.Len() != 0 || len(replacement.timeline.Query().Filters) != 0) {
				t.Fatal("late result changed replacement")
			}
			if lifecycleOf(a.commands.Execution(r.RequestID)).inputs != nil {
				t.Fatal("terminal retained input candidate")
			}
		})
	}
}
func TestHistoryInputSaveFailureKeepsOldDiskAndActualInput(t *testing.T) {
	a, p, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(os.Getenv("XGGIT_STATE_DIR"), "workspace")
	path := filepath.Join(workspace, "session.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(workspace, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(workspace, 0700)
	r := a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"query":"First","kind":"message"}`))
	after, err := os.ReadFile(path)
	if r.Status != "failed" || r.Error == nil || r.Error.Code != "history_inputs_save_failed" || p.timeline.Draft().Text() != "First" || p.timeline.Query().Text != "Second" || p.primaryJob.Busy || err != nil || !bytes.Equal(before, after) || len(presentationFacts(r, "history.inputs.applied")) != 1 {
		t.Fatal("save failure lost actual input or ran read", r.Status, r.Error, err)
	}
	records := a.actions.Snapshot()
	last := records[len(records)-1]
	if !last.AfterApplied || last.Status != "partial" || last.Receipts == nil || len(last.Receipts.Items) != 1 || last.Receipts.Items[0].Effects[0].Kind != "history.inputs.applied" {
		t.Fatal("actual prefix absent from failed operation", last.Status, last.AfterApplied)
	}
	if err = os.Chmod(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	if err = a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	saved, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var state workspaceState
	if err = json.Unmarshal(saved, &state); err != nil {
		t.Fatal(err)
	}
	if state.Sessions[0].Pages[0].SearchText != "First" || state.Sessions[0].Pages[0].Query.Text != "Second" {
		t.Fatal("saved draft/applied query merged")
	}
}

func TestFileDialogWorkAndContinuationHaveNoGitAuthority(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue := fileSelectionQueue(a)
	missing := filepath.Join(t.TempDir(), "missing-git")
	a.prefs.GitExecutable = missing
	ran := make(chan struct{})
	observed := ""
	a.localTask(&a.chooseJob, "choose-repository", func(context.Context) (func(), error) {
		close(ran)
		return func() {
			if a.taskExecutor != nil || a.taskBinding != nil || a.taskSourceID != "" {
				t.Error("file result borrowed repository authority")
			}
			observed = a.executionForLocation("").Executable
		}, nil
	})
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("dialog work was blocked by missing Git")
	}
	select {
	case apply := <-queue:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("file result missing")
	}
	if observed != missing || a.chooseJob.Busy || !a.chooseJob.Completed {
		t.Fatal("selected continuation lost actual execution settings", observed)
	}
}
