package cmdkernel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"xggit/internal/gitread"
)

func kernelTestStart(id string) Start {
	owner := Owner{SourceID: "source-a", RepoIdentity: "repo-a", Worktree: "/worktree", PageID: "history-a"}
	return Start{
		ExecutionID: id, CommandID: "history.select",
		Target: Target{Owner: owner, ObjectIDs: []string{strings.Repeat("a", 40)}},
		Guard:  Guard{Owner: owner, SourceEpoch: 1, PageIncarnation: 10, Requests: []RequestFence{{Lane: "detail", Generation: 20}}},
	}
}

func kernelTestExecution(t *testing.T, start Start) *Execution {
	t.Helper()
	e, err := New(context.Background(), start)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Cancel("test_cleanup", "test finished") })
	return e
}

func kernelTestTask(t *testing.T, e *Execution, kind string, required bool) *Task {
	t.Helper()
	task, err := e.BeginTask(kind, e.Guard, required)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func kernelTestEffects(e *Execution, kind string) []Effect {
	return []Effect{{Kind: kind, Before: Target{Owner: e.Guard.Owner}, After: e.Result.Target.Clone()}}
}

func TestCommandKernelAdmissionDoesNotAffectRunningExecution(t *testing.T) {
	old := kernelTestExecution(t, kernelTestStart("existing"))
	kernelTestTask(t, old, "read", true)
	old.FinishBody(nil)
	before := old.Snapshot()
	cases := map[string]func(*Start){
		"missing id":           func(s *Start) { s.ExecutionID = "" },
		"missing command":      func(s *Start) { s.CommandID = "" },
		"owner mismatch":       func(s *Start) { s.Target.Owner.PageID = "other" },
		"missing source epoch": func(s *Start) { s.Guard.SourceEpoch = 0 },
		"missing incarnation":  func(s *Start) { s.Guard.PageIncarnation = 0 },
		"empty lane":           func(s *Start) { s.Guard.Requests[0].Lane = "" },
		"duplicate lane":       func(s *Start) { s.Guard.Requests = append(s.Guard.Requests, s.Guard.Requests[0]) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			start := kernelTestStart(name)
			change(&start)
			if e, err := New(context.Background(), start); err == nil || e != nil {
				t.Fatal("invalid admission created an execution", e, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e, err := New(ctx, kernelTestStart("canceled")); e != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled admission", e, err)
	}
	if e, err := New(nil, kernelTestStart("nil")); err == nil || e != nil {
		t.Fatal("nil context admission", e, err)
	}
	if old.Ctx.Err() != nil || !reflect.DeepEqual(before, old.Snapshot()) {
		t.Fatal("rejection changed or canceled existing work")
	}
}

func TestCommandKernelGuardsRejectObsoletePublications(t *testing.T) {
	cases := map[string]func(*Guard){
		"source identity": func(g *Guard) { g.Owner.SourceID = "source-b" },
		"repository":      func(g *Guard) { g.Owner.RepoIdentity = "repo-b" },
		"worktree":        func(g *Guard) { g.Owner.Worktree = "/other" },
		"page":            func(g *Guard) { g.Owner.PageID = "page-b" },
		"source epoch":    func(g *Guard) { g.SourceEpoch++ },
		"recreated page":  func(g *Guard) { g.PageIncarnation++ },
		"replaced read":   func(g *Guard) { g.Requests[0].Generation++ },
		"missing lane":    func(g *Guard) { g.Requests = nil },
		"ambiguous lane":  func(g *Guard) { g.Requests = append(g.Requests, g.Requests[0]) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			e := kernelTestExecution(t, kernelTestStart(name))
			task := kernelTestTask(t, e, "detail", true)
			e.FinishBody(nil)
			live := e.Guard.Clone()
			change(&live)
			applied := false
			err := task.Commit(live, kernelTestEffects(e, "detail.ready"), func() StateToken { applied = true; return StateToken{} })
			if err == nil || applied || len(e.Snapshot().Receipts) != 0 || e.Snapshot().Status != "canceled" || e.Snapshot().Error.Code != "superseded" {
				t.Fatal("obsolete read published", applied, err, e.Snapshot())
			}
			frozen := e.Snapshot()
			if task.Finish(nil) || !reflect.DeepEqual(frozen, e.Snapshot()) {
				t.Fatal("late completion changed terminal result")
			}
		})
	}
}

func TestCommandKernelSnapshotsAndCommitVersionsAreDetached(t *testing.T) {
	start := kernelTestStart("detached")
	e := kernelTestExecution(t, start)
	start.Target.ObjectIDs[0] = "changed input"
	start.Guard.Requests[0].Generation++
	task := kernelTestTask(t, e, "detail", true)
	effects := kernelTestEffects(e, "history.selected")
	modelRevision := uint64(11)
	apply := func() StateToken {
		modelRevision++
		return StateToken{Run: "run", Revision: modelRevision}
	}
	if err := e.Commit(e.Guard, effects, apply); err != nil {
		t.Fatal(err)
	}
	effects[0].After.ObjectIDs[0] = "changed effect input"
	e.FinishBody(nil)
	live := e.Guard.Clone()
	live.Requests = append(live.Requests, RequestFence{Lane: "unrelated", Generation: 999})
	if err := task.Commit(live, kernelTestEffects(e, "detail.ready"), apply); err != nil {
		t.Fatal("unrelated lane invalidated commit", err)
	}
	task.Finish(errors.New("content failed after files applied"))
	v := e.Snapshot()
	if v.Status != "failed" || len(v.Receipts) != 2 || v.ExecutionID != "detached" || v.Receipts[0].Sequence != 1 || v.Receipts[1].Sequence != 2 || v.Receipts[0].CommittedToken.Revision != 12 || v.Receipts[1].CommittedToken.Revision != 13 {
		t.Fatal("lost partial effects or commit-time versions", v)
	}
	if v.Target.ObjectIDs[0] != strings.Repeat("a", 40) || v.Receipts[0].Effects[0].After.ObjectIDs[0] != v.Target.ObjectIDs[0] {
		t.Fatal("input alias changed frozen command", v)
	}
	copy := e.Snapshot()
	copy.Target.ObjectIDs[0] = "mutated result target"
	copy.Receipts[0].Effects[0].After.ObjectIDs[0] = "mutated result effect"
	copy.Receipts[0].CommittedToken.Revision = 1000
	copy.Tasks[0].Status = "mutated result task"
	copy.Error.Message = "mutated result error"
	modelRevision = 1001 // A later UI query cannot rewrite old commit receipts.
	if !reflect.DeepEqual(v, e.Snapshot()) {
		t.Fatal("snapshot aliases runtime state")
	}
}

func TestCommandKernelCommitValidatesBeforeSwapAndRejectsReentry(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("guarded-swap"))
	task := kernelTestTask(t, e, "detail", true)
	applied := 0
	apply := func() StateToken { applied++; return StateToken{} }
	bad := kernelTestEffects(e, "history.selected")
	bad[0].After.Owner.PageID = "other-page"
	if err := e.Commit(e.Guard, bad, apply); err == nil || applied != 0 {
		t.Fatal("invalid fact published state")
	}
	if err := e.Commit(e.Guard, nil, apply); err == nil || applied != 0 {
		t.Fatal("missing fact published state")
	}
	if err := e.Commit(e.Guard, kernelTestEffects(e, "history.selected"), nil); err == nil {
		t.Fatal("missing swap accepted")
	}
	err := e.Commit(e.Guard, kernelTestEffects(e, "history.selected"), func() StateToken {
		if e.Cancel("cancel", "reentrant") || e.FinishBody(nil) || task.Finish(nil) {
			t.Fatal("reentrant termination accepted during state swap")
		}
		if _, err := e.BeginTask("reentrant", e.Guard, true); err == nil {
			t.Fatal("reentrant task accepted during state swap")
		}
		if err := e.Commit(e.Guard, kernelTestEffects(e, "reentrant"), apply); err == nil {
			t.Fatal("reentrant commit accepted")
		}
		return StateToken{Revision: 1}
	})
	if err != nil || len(e.Snapshot().Receipts) != 1 {
		t.Fatal(err, e.Snapshot())
	}
	task.Finish(nil)
	e.FinishBody(nil)
	if e.Snapshot().Status != "completed" {
		t.Fatal(e.Snapshot())
	}
}

func TestCommandKernelContinuationAndDecorationCompletionBarrier(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("continuations"))
	parent := kernelTestTask(t, e, "detail", true)
	decoration := kernelTestTask(t, e, "decoration", false)
	e.FinishBody(nil)
	if _, err := e.BeginTask("late-root", e.Guard, true); err == nil {
		t.Fatal("sealed body registered root work")
	}
	child, err := parent.ContinueTask("file", e.Guard, true)
	if err != nil {
		t.Fatal(err)
	}
	parent.Finish(nil)
	if e.Snapshot().Status != "accepted" || e.Pending != 1 || parent.Finish(nil) {
		t.Fatal("completed before continuation or counted a task twice")
	}
	if _, err := decoration.ContinueTask("undeclared-required", e.Guard, true); err == nil {
		t.Fatal("decoration became mandatory after body sealed")
	}
	child.Finish(nil)
	frozen := e.Snapshot()
	if frozen.Status != "completed" || decoration.State.Status != "canceled" || e.Ctx.Err() == nil || decoration.Finish(errors.New("late decorative failure")) {
		t.Fatal("decoration blocked or changed terminal result", frozen)
	}
	if !reflect.DeepEqual(frozen, e.Snapshot()) {
		t.Fatal("terminal result changed")
	}
}

func TestCommandKernelOmittedTasksStillBlockCompletion(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("many-tasks"))
	var tasks []*Task
	for i := 0; i < taskDisplayLimit+15; i++ {
		tasks = append(tasks, kernelTestTask(t, e, "read", true))
	}
	e.FinishBody(nil)
	for _, task := range tasks[:len(tasks)-1] {
		task.Finish(nil)
	}
	v := e.Snapshot()
	if v.Status != "accepted" || e.Pending != 1 || len(v.Tasks) != 128 || v.OmittedTasks != 15 {
		t.Fatal("display budget truncated mandatory work", v, e.Pending)
	}
	tasks[len(tasks)-1].Finish(nil)
	if e.Snapshot().Status != "completed" {
		t.Fatal(e.Snapshot())
	}
}

func TestCommandKernelCancellationAndCompletionHaveOneTerminalOutcome(t *testing.T) {
	for _, cancelFirst := range []bool{true, false} {
		t.Run(fmt.Sprint(cancelFirst), func(t *testing.T) {
			e := kernelTestExecution(t, kernelTestStart("terminal"))
			task := kernelTestTask(t, e, "read", true)
			if err := e.Commit(e.Guard, kernelTestEffects(e, "history.selected"), func() StateToken { return StateToken{Revision: 1} }); err != nil {
				t.Fatal(err)
			}
			e.FinishBody(nil)
			want := "completed"
			if cancelFirst {
				want = "canceled"
				e.Cancel("user_cancel", "user canceled")
			} else {
				task.Finish(nil)
			}
			frozen := e.Snapshot()
			lateApplied := false
			err := task.Commit(e.Guard, kernelTestEffects(e, "detail.ready"), func() StateToken { lateApplied = true; return StateToken{} })
			if err == nil || lateApplied || task.Finish(errors.New("late failure")) || e.FinishBody(nil) || e.Cancel("again", "again") {
				t.Fatal("late action accepted")
			}
			if frozen.Status != want || len(frozen.Receipts) != 1 || !reflect.DeepEqual(frozen, e.Snapshot()) {
				t.Fatal("terminal state or applied effects changed", e.Snapshot())
			}
		})
	}
}

func TestCommandKernelParentCancellationIsOwnerAppliedAndQueryIsPure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	e, err := New(ctx, kernelTestStart("parent-cancel"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Cancel("cleanup", "done") })
	task := kernelTestTask(t, e, "read", true)
	e.FinishBody(nil)
	before := e.Snapshot()
	canceled := make(chan struct{})
	go func() { cancel(); close(canceled) }()
	<-canceled
	if !reflect.DeepEqual(before, e.Snapshot()) {
		t.Fatal("state query applied worker cancellation")
	}
	applied := false
	err = task.Commit(e.Guard, kernelTestEffects(e, "detail.ready"), func() StateToken { applied = true; return StateToken{} })
	if err == nil || applied || e.Snapshot().Status != "canceled" || e.Pending != 0 {
		t.Fatal("canceled worker published", err, e.Snapshot())
	}
	deadline, cancelDeadline := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelDeadline()
	if _, err := New(deadline, kernelTestStart("expired")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("expired start did not preserve deadline error", err)
	}
}

func TestCommandKernelBindingRemainsCapturedAcrossContinuation(t *testing.T) {
	start := kernelTestStart("captured-binding")
	start.Binding = gitread.NewBinding(gitread.Executor{Executable: "/old/git"})
	e := kernelTestExecution(t, start)
	parent := kernelTestTask(t, e, "detail", true)
	e.FinishBody(nil)
	start.Binding = gitread.NewBinding(gitread.Executor{Executable: "/new/git"})
	child, err := parent.ContinueTask("file", e.Guard, true)
	if err != nil || gitread.BindingFromContext(child.Owner.Ctx) != e.Binding || e.Binding.Executor().Executable != "/old/git" {
		t.Fatal("continuation replaced captured Binding", err)
	}
	parent.Finish(nil)
	child.Finish(nil)
	next := kernelTestExecution(t, start)
	if gitread.BindingFromContext(next.Ctx).Executor().Executable != "/new/git" || next.Result.ExecutionID == "" {
		t.Fatal("new execution did not use supplied new binding or identity")
	}
}

func TestCommandKernelTaskCannotChangeSourceButMayPublishToAnotherPage(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("same-source"))
	parent := kernelTestTask(t, e, "locate", true)
	e.FinishBody(nil)
	for _, field := range []string{"source", "repository", "worktree", "epoch"} {
		guard := e.Guard.Clone()
		switch field {
		case "source":
			guard.Owner.SourceID = "other-source"
		case "repository":
			guard.Owner.RepoIdentity = "other-repository"
		case "worktree":
			guard.Owner.Worktree = "/other-worktree"
		case "epoch":
			guard.SourceEpoch++
		}
		before := e.Snapshot()
		if _, err := parent.ContinueTask("wrong-source", guard, true); err == nil || !reflect.DeepEqual(before, e.Snapshot()) || e.Pending != 1 {
			t.Fatal("task changed captured source", field, err)
		}
	}
	guard := e.Guard.Clone()
	guard.Owner.PageID, guard.PageIncarnation = "destination-history", 11
	child, err := parent.ContinueTask("destination-detail", guard, true)
	if err != nil {
		t.Fatal("same-source cross-page continuation rejected", err)
	}
	guard.Requests[0].Generation++ // Mutating input cannot change the task fence.
	parent.Finish(nil)
	target := Target{Owner: child.Guard.Owner, ObjectIDs: []string{strings.Repeat("a", 40)}}
	facts := []Effect{{Kind: "detail.ready", Before: Target{Owner: target.Owner}, After: target}}
	if err := child.Commit(child.Guard, facts, func() StateToken { return StateToken{Revision: 2} }); err != nil {
		t.Fatal(err)
	}
	child.Finish(nil)
	v := e.Snapshot()
	if v.Status != "completed" || v.Target.Owner.PageID != "history-a" || v.Receipts[0].Effects[0].After.Owner.PageID != "destination-history" {
		t.Fatal("lost original intent or actual publication owner", v)
	}
}

func TestCommandKernelReadReuseChecksEffectiveInheritedBinding(t *testing.T) {
	first := gitread.NewBinding(gitread.Executor{Executable: "/first/git"})
	second := gitread.NewBinding(gitread.Executor{Executable: "/second/git"})
	start := func(id string, inherited, explicit *gitread.Binding) *Execution {
		s := kernelTestStart(id)
		s.Binding = explicit
		e, err := New(gitread.WithBinding(context.Background(), inherited), s)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.Cancel("cleanup", "done") })
		return e
	}
	producer := start("inherited-producer", first, nil)
	kernelTestTask(t, producer, "read", true)
	producer.FinishBody(nil)
	wrong := start("different-inherited-binding", second, nil)
	if wrong.Binding != second || gitread.BindingFromContext(wrong.Ctx) != second {
		t.Fatal("effective context Binding was not captured")
	}
	if _, err := wrong.ReuseRead(producer); err == nil {
		t.Fatal("different inherited Bindings allowed reuse")
	}
	matching := start("matching-inherited-binding", first, nil)
	if _, err := matching.ReuseRead(producer); err != nil {
		t.Fatal("matching inherited Binding rejected", err)
	}
	matching.FinishBody(nil)
	override := start("explicit-binding-wins", first, second)
	if override.Binding != second || gitread.BindingFromContext(override.Ctx) != second {
		t.Fatal("explicit Binding did not override inherited Binding")
	}
	if _, err := override.ReuseRead(producer); err == nil {
		t.Fatal("explicit different Binding allowed reuse")
	}
}

func TestCommandKernelFailureAndDecorationPolicies(t *testing.T) {
	for _, failureAt := range []string{"body", "task", "decorative"} {
		t.Run(failureAt, func(t *testing.T) {
			e := kernelTestExecution(t, kernelTestStart(failureAt))
			mandatory := kernelTestTask(t, e, "detail", true)
			decoration := kernelTestTask(t, e, "decoration", false)
			var bodyError error
			if failureAt == "body" {
				bodyError = errors.New("body failed")
			}
			e.FinishBody(bodyError)
			if failureAt == "decorative" {
				decoration.Finish(errors.New("decorative read failed"))
			}
			if e.Snapshot().Status != "accepted" {
				t.Fatal("mandatory task was not awaited")
			}
			var taskError error
			if failureAt == "task" {
				taskError = errors.New("mandatory read failed")
			}
			mandatory.Finish(taskError)
			want := "failed"
			if failureAt == "decorative" {
				want = "completed"
			}
			if e.Snapshot().Status != want {
				t.Fatal("failure policy", e.Snapshot())
			}
		})
	}
	e := kernelTestExecution(t, kernelTestStart("task-cancel"))
	first, second := kernelTestTask(t, e, "first", true), kernelTestTask(t, e, "second", true)
	e.FinishBody(nil)
	first.Finish(fmt.Errorf("wrapped: %w", context.Canceled))
	if e.Snapshot().Status != "canceled" || !second.Done || e.Pending != 0 || second.Finish(nil) {
		t.Fatal("required task cancellation left publication open", e.Snapshot())
	}
}

func kernelTestProducer(t *testing.T) (*Execution, *Task) {
	t.Helper()
	e := kernelTestExecution(t, kernelTestStart("producer"))
	task := kernelTestTask(t, e, "detail", true)
	e.FinishBody(nil)
	return e, task
}

func TestCommandKernelReadReuseWaitsForContinuationsWithoutCopyingEffects(t *testing.T) {
	producer, parent := kernelTestProducer(t)
	reader := kernelTestExecution(t, kernelTestStart("reader"))
	if err := reader.Commit(reader.Guard, kernelTestEffects(reader, "history.selected"), func() StateToken { return StateToken{Revision: 1} }); err != nil {
		t.Fatal(err)
	}
	dependency, err := reader.ReuseRead(producer)
	if err != nil {
		t.Fatal(err)
	}
	reader.FinishBody(nil)
	if dependency.Finish(nil) || dependency.FinishResult("ok", nil) || dependency.Owner != reader || parent.Owner != producer {
		t.Fatal("reused task lost ownership or could be prematurely completed")
	}
	child, err := parent.ContinueTask("file", producer.Guard, true)
	if err != nil {
		t.Fatal(err)
	}
	parent.Finish(nil)
	if producer.Snapshot().Status != "accepted" || reader.Snapshot().Status != "accepted" {
		t.Fatal("reuse finished at first parent rather than final continuation")
	}
	if err := child.Commit(producer.Guard, kernelTestEffects(producer, "detail.ready"), func() StateToken { return StateToken{Revision: 2} }); err != nil {
		t.Fatal(err)
	}
	child.Finish(nil)
	p, r := producer.Snapshot(), reader.Snapshot()
	if p.Status != "completed" || r.Status != "completed" || len(p.Receipts) != 1 || len(r.Receipts) != 1 || r.Receipts[0].Effects[0].Kind != "history.selected" || r.Tasks[0].ReusedExecutionID != "producer" || len(producer.waiters) != 0 {
		t.Fatal("reused read duplicated effects, lost relation or leaked waiter", p, r)
	}
}

func TestCommandKernelReadReuseCancellationAndFailure(t *testing.T) {
	for _, outcome := range []string{"reader cancel", "producer cancel", "producer fail", "producer complete before reuse"} {
		t.Run(outcome, func(t *testing.T) {
			producer, read := kernelTestProducer(t)
			reader := kernelTestExecution(t, kernelTestStart("reader"))
			if outcome == "producer complete before reuse" {
				read.Finish(nil)
			}
			if _, err := reader.ReuseRead(producer); err != nil {
				t.Fatal(err)
			}
			reader.FinishBody(nil)
			switch outcome {
			case "reader cancel":
				reader.Cancel("user_cancel", "reader canceled")
				frozen := reader.Snapshot()
				if producer.Ctx.Err() != nil || len(producer.waiters) != 0 {
					t.Fatal("canceling a waiter canceled the producer or leaked subscription")
				}
				read.Finish(nil)
				if !reflect.DeepEqual(frozen, reader.Snapshot()) || producer.Snapshot().Status != "completed" {
					t.Fatal("producer completion changed canceled reader")
				}
			case "producer cancel":
				producer.Cancel("user_cancel", "producer canceled")
				if reader.Snapshot().Status != "canceled" || len(producer.waiters) != 0 {
					t.Fatal(reader.Snapshot())
				}
			case "producer fail":
				read.Finish(errors.New("read failed"))
				if reader.Snapshot().Status != "failed" || reader.Snapshot().Error.Message != "read failed" || len(reader.Snapshot().Receipts) != 0 {
					t.Fatal(reader.Snapshot())
				}
			case "producer complete before reuse":
				if reader.Snapshot().Status != "completed" {
					t.Fatal(reader.Snapshot())
				}
			}
		})
	}
}

func TestCommandKernelReadReuseRejectsWrongIdentityCyclesAndExcessWaiters(t *testing.T) {
	producer, _ := kernelTestProducer(t)
	for _, wrong := range []string{"target", "command", "guard", "binding", "self", "unlaunched"} {
		t.Run(wrong, func(t *testing.T) {
			start := kernelTestStart("wrong-reader")
			switch wrong {
			case "target":
				start.Target.ObjectIDs[0] = strings.Repeat("b", 40)
			case "command":
				start.CommandID = "file.blame"
			case "guard":
				start.Guard.Requests[0].Generation++
			case "binding":
				start.Binding = gitread.NewBinding(gitread.Executor{Executable: "/other/git"})
			}
			reader := kernelTestExecution(t, start)
			source := producer
			if wrong == "self" {
				source = reader
			} else if wrong == "unlaunched" {
				source = kernelTestExecution(t, kernelTestStart("unlaunched"))
			}
			if _, err := reader.ReuseRead(source); err == nil || reader.Pending != 0 || len(source.waiters) != 0 {
				t.Fatal("invalid reuse changed task state", err)
			}
		})
	}
	var readers []*Execution
	for i := 0; i < reuseLimit; i++ {
		reader := kernelTestExecution(t, kernelTestStart(fmt.Sprintf("reader-%d", i)))
		if _, err := reader.ReuseRead(producer); err != nil {
			t.Fatal(err)
		}
		reader.FinishBody(nil)
		readers = append(readers, reader)
	}
	last := kernelTestExecution(t, kernelTestStart("over-budget"))
	if _, err := last.ReuseRead(producer); err == nil || last.Pending != 0 || len(producer.waiters) != 128 {
		t.Fatal("reuse budget was not enforced before registration", err)
	}
	if _, err := last.ReuseRead(readers[0]); err == nil {
		t.Fatal("reuse-of-reuse chain accepted")
	}
	producer.Cancel("done", "done")
	if len(producer.waiters) != 0 {
		t.Fatal("producer retained canceled readers")
	}
	for _, reader := range readers {
		if reader.Snapshot().Status != "canceled" {
			t.Fatal("fanout failed", reader.Snapshot())
		}
	}
}

// Completion coordination can add one last real receipt. No intermediate
// success is enough while another required task can fail.
func TestCommandKernelCoordinatesOnlySuccessfulSettledExecutions(t *testing.T) {
	for _, outcome := range []string{"ok", "failure", "cancel", "late error", "reentrant cancel", "close error"} {
		t.Run(outcome, func(t *testing.T) {
			e := kernelTestExecution(t, kernelTestStart(outcome))
			first := kernelTestTask(t, e, "read", true)
			second := kernelTestTask(t, e, "detail", true)
			count := 0
			e.BeforeSuccess = func() {
				count++
				if e.BeforeSuccess != nil || e.Pending != 0 || !e.Sealed || !e.Running() {
					t.Fatal("premature coordination")
				}
				if outcome == "reentrant cancel" {
					e.Cancel("interrupted", "replaced")
					return
				}
				if outcome == "close error" {
					e.MarkFailure(&Error{Code: "followup"})
					return
				}
				if err := e.CommitGuard(e.Guard, e.Guard, kernelTestEffects(e, "panel.closed"), func() StateToken { return StateToken{Revision: 9} }); err != nil {
					t.Fatal(err)
				}
			}
			e.FinishBody(nil)
			first.Finish(nil)
			if !e.Running() || count != 0 {
				t.Fatal("dismissed after only one read")
			}
			want, status := 0, "failed"
			switch outcome {
			case "ok":
				want, status = 1, "completed"
			case "failure":
				second.Finish(errors.New("failed"))
			case "cancel":
				e.Cancel("canceled", "stop")
				status = "canceled"
			case "late error":
				e.MarkFailure(&Error{Code: "late"})
			case "reentrant cancel":
				want, status = 1, "canceled"
			case "close error":
				want = 1
			}
			second.Finish(nil)
			if e.Result.Status != status || count != want || e.BeforeSuccess != nil || second.Finish(nil) {
				t.Fatal(e.Result.Status, count, want)
			}
			if outcome == "ok" {
				if len(e.Result.Receipts) != 1 || e.Result.Receipts[0].CommittedToken.Revision != 9 {
					t.Fatal("missing final receipt")
				}
			} else if len(e.Result.Receipts) != 0 {
				t.Fatal("false dismissal")
			}
		})
	}
}

func TestCommandKernelRequiresAnExactPublisherOwnerAndStage(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("permission"))
	links := []Related{{Source: "toolbar", Effect: "usage.saved", AfterCommit: true}}
	r := (ResultContract{Effects: []string{"history.selection.applied"}}).Bind(e.Result.CommandID, links)
	e.EffectContract = &r
	links[0].Source = "other"
	r.Related()[0].Source = "mutated"
	applied := 0
	apply := func() StateToken { applied++; return StateToken{Revision: uint64(applied)} }
	change := kernelTestEffects(e, "history.selection.applied")
	usage := kernelTestEffects(e, "usage.saved")
	for _, k := range []string{"", "history.selection.fake", "history.selection.*", "usage.saved", "history.selection"} {
		if e.RequireEffects(k) == nil || e.Commit(e.Guard, kernelTestEffects(e, k), apply) == nil {
			t.Fatal(k, "allowed")
		}
	}
	foreign := r.Bind("other.command", nil)
	e.EffectContract = &foreign
	if e.Commit(e.Guard, change, apply) == nil {
		t.Fatal("capability used by another command")
	}
	e.EffectContract = &r
	cross := kernelTestEffects(e, "history.selection.applied")
	cross[0].After.Owner.SourceID = "unrelated"
	if e.Commit(e.Guard, cross, apply) == nil {
		t.Fatal("mismatched target admitted")
	}
	for _, source := range []string{"", "other", "mutated", "toolbar"} {
		if e.RequireRelated(source, "usage.saved") == nil || e.CommitRelated(source, e.Guard, e.Guard, usage, apply) == nil {
			t.Fatal("unowned or early consequence", source)
		}
	}
	if applied != 0 || len(e.Result.Receipts) != 0 {
		t.Fatal("checked after mutation")
	}
	if err := e.Commit(e.Guard, change, apply); err != nil {
		t.Fatal(err)
	}
	if e.RequireRelated("toolbar", "usage.saved") != nil || e.RequireEffects("usage.saved") == nil || e.RequireRelated("another", "usage.saved") == nil || e.RequireRelated("toolbar", "history.selection.applied") == nil {
		t.Fatal("mixed sources")
	}
	if err := e.CommitRelated("toolbar", e.Guard, e.Guard, usage, apply); err != nil {
		t.Fatal(err)
	}
	e.FinishBody(nil)
	if e.CommitRelated("toolbar", e.Guard, e.Guard, usage, apply) == nil || applied != 2 || len(e.Result.Receipts) != 2 || e.Snapshot().Receipts[1].Source != "toolbar" || e.Result.Receipts[0].Source != "" {
		t.Fatal("lost provenance or committed late")
	}
}

func TestSourceDismissalCannotStandInForAPrimaryCommit(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("no-op"))
	r := ResultContract{Effects: []string{"history.selection.applied"}}.Bind(e.Result.CommandID, []Related{
		{Source: "navigator", Effect: "panel.closed"},
		{Source: "toolbar", Effect: "usage.saved", AfterCommit: true},
	})
	e.EffectContract = &r
	if r.Allows("", "", "history.selection.applied", true) || r.BoundTo("") || !r.BoundTo(e.Result.CommandID) {
		t.Fatal("missing command identity")
	}
	install := func() StateToken { return StateToken{} }
	if err := e.CommitRelated("navigator", e.Guard, e.Guard, kernelTestEffects(e, "panel.closed"), install); err != nil {
		t.Fatal(err)
	}
	if e.RequireRelated("toolbar", "usage.saved") == nil || e.CommitRelated("toolbar", e.Guard, e.Guard, kernelTestEffects(e, "usage.saved"), func() StateToken {
		t.Fatal("source dismissal authorized unrelated persistence")
		return StateToken{}
	}) == nil {
		t.Fatal("wrong stage")
	}
	if e.Commit(e.Guard, kernelTestEffects(e, "history.selection.applied"), install) != nil || e.RequireRelated("toolbar", "usage.saved") != nil || len(e.Result.Receipts) != 2 {
		t.Fatal("primary publication was ignored")
	}
}

func TestWritePreflightRefusesOmittedStagesAndTaskDowngrade(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("preflight"))
	kinds, tasks := []string{"save", "launch"}, []string{"transaction"}
	contract := ResultContract{Effects: kinds, TaskPolicies: tasks}.Bind(e.Result.CommandID, nil)
	e.EffectContract = &contract
	if err := e.RequirePlan(kinds, tasks); err != nil {
		t.Fatal(err)
	}
	contract.Effects = kinds[:1]
	if e.RequirePlan(kinds, tasks) == nil {
		t.Fatal("lost launch")
	}
	contract.Effects = kinds
	contract.TaskPolicies = []string{"read"}
	if e.RequirePlan(kinds, tasks) == nil {
		t.Fatal("transaction treated as a read")
	}
	e.Cancel("canceled", "withdrawn")
	if !errors.Is(e.RequirePlan(kinds, nil), ErrClosed) || len(e.Result.Receipts) != 0 || len(e.Result.Tasks) != 0 {
		t.Fatal("preflight published work or survived cancellation")
	}
}
