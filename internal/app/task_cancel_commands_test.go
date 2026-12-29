package app

import (
	"encoding/json"
	"reflect"
	"strconv"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"

	"github.com/egoist/mygo/ui"
)

func TestTaskCancelQueryReferenceTargetsExactJobAndGeneration(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.view", displayExample{Mode: "source"})
	queue := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	p.primaryJob = cmdexec.Slot{Busy: true}
	a.current().recentJob = cmdexec.Slot{Busy: true}
	fileJob := func() UIJobState {
		t.Helper()
		for _, j := range a.UIState().Jobs {
			if j.Name == "file" && j.Owner == p.ID() {
				return j
			}
		}
		t.Fatal("page has no running file job")
		return UIJobState{}
	}
	first := fileJob()
	request := first.Cancel
	if request == nil || request.ID != "task.cancel" || first.ExecutionID != r.RequestID {
		t.Fatal("running file has no cancellation reference for the original request", first)
	}
	oldPath, oldCode := p.CurrentPath(), p.fileBody.Model()
	result := a.ExecuteUICommand(*request)
	if result.Status != "completed" || p.fileJob.Busy || !p.primaryJob.Busy || !a.current().recentJob.Busy || p.CurrentPath() != oldPath || p.fileBody.Model() != oldCode || result.Receipts[0].Effects[0].Kind != "task.cancel.requested" || feature.TaskFact.In(result.Receipts[0].Effects[0].After).ExecutionID != r.RequestID {
		t.Fatal(result)
	}
	fileSelectionApply(t, queue)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "canceled" {
		t.Fatal(done)
	}
	p.primaryJob.Stop()
	a.current().recentJob.Stop()
	// A previous button's captured generation must not cancel a replacement.
	second := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	before := fileJob()
	if second.Status != "accepted" || !before.Loading || before.Cancel == nil || before.Generation <= first.Generation || before.ExecutionID != second.RequestID {
		t.Fatal("expected a new, cancellable file request", second, before)
	}
	// Let the worker finish filling the cache, but hold its UI delivery.
	deliver := receiveProfileCallback(t, queue)
	stale := a.ExecuteUICommand(*request)
	after := fileJob()
	if stale.Status != "rejected" || len(stale.Receipts) != 0 || !after.Loading || after.ExecutionID != before.ExecutionID || after.ExecutionTaskID != before.ExecutionTaskID || after.Generation != before.Generation || !reflect.DeepEqual(after.Cancel, before.Cancel) {
		t.Fatal("stale cancel affected the replacement file job", stale, before, after)
	}
	deliver()
	done, _ = a.UICommandResult(second.RequestID)
	if done.Status != "completed" {
		t.Fatal(done)
	}
}

func TestTaskCancelGenericViewWorktreeAndSearchContext(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	for _, mode := range []string{"history", "file", "search-context", "switch-worktree", "git-configuration", "ssh-probe", "catalog-management", "choose-repository", "export"} {
		t.Run(mode, func(t *testing.T) {
			var ref commandJobRef
			for _, candidate := range a.commandJobRefs() {
				if candidate.name == mode && (candidate.page == nil || candidate.page == p) {
					ref = candidate
					break
				}
			}
			if ref.job == nil {
				t.Fatal("unknown job")
			}
			*ref.job = cmdexec.Slot{Busy: true, Seq: 8}
			s.recentJob = cmdexec.Slot{Busy: true}
			showActivity(a, true)
			title := ""
			for _, j := range a.activityJobs() {
				if j.Name == mode {
					title = j.Title
				}
			}
			if mode == "search-context" {
				// Context preload is not user activity. Its explicit job request
				// remains cancellable through the command interface.
				if title != "" {
					t.Fatal("context preload leaked into activity")
				}
				request := a.jobCancelRequest(ref.job)
				if request == nil {
					t.Fatal("missing context cancel target")
				}
				a.ExecuteUICommand(*request)
			} else {
				tt := ui.NewTester(func(c *ui.Context) { a.activityPanel(c, a.activityJobs()) }, 700, 600)
				if err := tt.Click(a.tr("取消") + " · " + title); err != nil {
					t.Fatal(err)
				}
			}
			last, _ := a.UICommandResult(a.commands.LatestID())
			if last.CommandID != "task.cancel" || last.Status != "completed" || ref.job.Busy || !s.recentJob.Busy {
				t.Fatal("generic button bypassed owner-specific command", last)
			}
			s.recentJob.Stop()
		})
	}
	// The updater is stage-aware and never receives an unrestricted job cancel.
	*a.updates.Task() = cmdexec.Slot{Busy: true}
	for _, j := range a.UIState().Jobs {
		if j.Name == "updates" && j.Cancel != nil {
			t.Fatal("updater exposed unsafe cancellation")
		}
	}
	bad := a.ExecuteUICommand(a.pageCommandRequest("task.cancel", `{"job":"updates"}`))
	if bad.Status != "rejected" || !a.updates.Task().Busy {
		t.Fatal(bad)
	}
	a.updates.Task().Stop()
}

func TestTaskCancelPendingUndoAndRedoPreserveOnlyMatchedReplay(t *testing.T) {
	for _, redo := range []bool{false, true} {
		for _, command := range []string{"page.cancel", "task.cancel"} {
			t.Run(command+"/"+strconv.FormatBool(redo), func(t *testing.T) {
				a, p, wait := readingFixture(t)
				ensureUndoStorage(t, a)
				s := a.current()
				readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("Sec"), Kind: "message"})
				readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("Second"), Kind: "message"})
				if redo {
					readRun(t, a, wait, "history.undo", cmdexec.Empty{})
				}
				before := currentFilter(s, p)
				past, future := s.undo.Len(false), s.undo.Len(true)
				queue := fileSelectionQueue(a)
				id := "history.undo"
				if redo {
					id = "history.redo"
				}
				r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
				if r.Status != "accepted" || !s.undoRun.progress.Busy() || s.undoRun.current == nil || p.primaryJob.Command == nil || undoOf(p.primaryJob.Command.Execution) != s.undoRun.current {
					t.Fatal("no pending replay", r)
				}
				if command == "task.cancel" {
					// An independent lane must not roll back this replay merely
					// because it belongs to the same repository/page.
					p.fileJob = cmdexec.Slot{Busy: true}
					unrelated := a.ExecuteUICommand(a.pageCommandRequest("task.cancel", string(cmdexec.EncodeArgs(jobExample{Job: "file", Page: p.ID()}))))
					if unrelated.Status != "completed" || !s.undoRun.progress.Busy() || !p.primaryJob.Busy {
						t.Fatal("unrelated cancel interrupted Undo", unrelated)
					}
				}
				args := jobExample{}
				if command == "task.cancel" {
					args = jobExample{Job: "history", Page: p.ID(), Generation: strconv.FormatUint(p.primaryJob.Seq, 10)}
				}
				result := a.ExecuteUICommand(a.pageCommandRequest(command, string(cmdexec.EncodeArgs(args))))
				fileSelectionApply(t, queue)
				if result.Status != "completed" || s.undoRun.progress.Busy() || !reflect.DeepEqual(currentFilter(s, p), before) || s.undo.Len(false) != past || s.undo.Len(true) != future {
					t.Fatal("cancel stranded Undo filter", result)
				}
				if _, reason := a.undoReady(s, redo); reason != "" {
					t.Fatal("replay no longer retryable", reason)
				}
			})
		}
	}
}

func TestTaskCancelDraftAndAppliedWorkspaceRestoreNeverReplay(t *testing.T) {
	a, p, _ := readingFixture(t)
	openTestPanel(t, a, "commands.open", formExample{Target: "task.cancel"})
	if a.commandPanel.Value("repository") != "" || a.commandPanel.Value("page") != "" || a.commandPanel.Value("generation") != "" {
		t.Fatal("cancel draft picked an implicit owner/generation")
	}
	a.commandPanel.State = a.commandPanel.WithField("job", "history").WithField("page", p.ID()).WithField("generation", "unsubmitted generation")
	data, _ := json.Marshal(a.snapshotCommandPanel())
	var panel savedCommandPanel
	if err := json.Unmarshal(data, &panel); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(panel)
	if b.commandPanel.Value("generation") != "unsubmitted generation" || b.commands.Count() != 0 {
		t.Fatal("cancel draft replayed")
	}
}
