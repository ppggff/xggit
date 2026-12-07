package app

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

func kernelTestStart(id string) commandKernelStart {
	owner := commandKernelOwner{SourceID: "source-a", RepoIdentity: "repo-a", Worktree: "/worktree", PageID: "history-a"}
	return commandKernelStart{
		ExecutionID: id, CommandID: "history.select",
		Target: commandKernelTarget{Owner: owner, ObjectIDs: []string{strings.Repeat("a", 40)}},
		Guard:  commandKernelGuard{Owner: owner, SourceEpoch: 1, PageIncarnation: 10, Requests: []commandKernelRequestFence{{Lane: "detail", Generation: 20}}},
	}
}

func kernelTestExecution(t *testing.T, start commandKernelStart) *commandKernelExecution {
	t.Helper()
	e, err := startCommandKernel(context.Background(), start)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.cancel("test_cleanup", "test finished") })
	return e
}

func kernelTestTask(t *testing.T, e *commandKernelExecution, kind string, required bool) *commandKernelTask {
	t.Helper()
	task, err := e.beginTask(kind, e.guard, required)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func kernelTestEffects(e *commandKernelExecution, kind string) []commandKernelEffect {
	return []commandKernelEffect{{Kind: kind, Before: commandKernelTarget{Owner: e.guard.Owner}, After: e.result.Target.clone()}}
}

func TestCommandKernelAdmissionDoesNotAffectRunningExecution(t *testing.T) {
	old := kernelTestExecution(t, kernelTestStart("existing"))
	kernelTestTask(t, old, "read", true)
	old.finishBody(nil)
	before := old.snapshot()
	cases := map[string]func(*commandKernelStart){
		"missing id":           func(s *commandKernelStart) { s.ExecutionID = "" },
		"missing command":      func(s *commandKernelStart) { s.CommandID = "" },
		"owner mismatch":       func(s *commandKernelStart) { s.Target.Owner.PageID = "other" },
		"missing source epoch": func(s *commandKernelStart) { s.Guard.SourceEpoch = 0 },
		"missing incarnation":  func(s *commandKernelStart) { s.Guard.PageIncarnation = 0 },
		"empty lane":           func(s *commandKernelStart) { s.Guard.Requests[0].Lane = "" },
		"duplicate lane":       func(s *commandKernelStart) { s.Guard.Requests = append(s.Guard.Requests, s.Guard.Requests[0]) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			start := kernelTestStart(name)
			change(&start)
			if e, err := startCommandKernel(context.Background(), start); err == nil || e != nil {
				t.Fatal("invalid admission created an execution", e, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e, err := startCommandKernel(ctx, kernelTestStart("canceled")); e != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled admission", e, err)
	}
	if e, err := startCommandKernel(nil, kernelTestStart("nil")); err == nil || e != nil {
		t.Fatal("nil context admission", e, err)
	}
	if old.ctx.Err() != nil || !reflect.DeepEqual(before, old.snapshot()) {
		t.Fatal("rejection changed or canceled existing work")
	}
}

func TestCommandKernelGuardsRejectObsoletePublications(t *testing.T) {
	cases := map[string]func(*commandKernelGuard){
		"source identity": func(g *commandKernelGuard) { g.Owner.SourceID = "source-b" },
		"repository":      func(g *commandKernelGuard) { g.Owner.RepoIdentity = "repo-b" },
		"worktree":        func(g *commandKernelGuard) { g.Owner.Worktree = "/other" },
		"page":            func(g *commandKernelGuard) { g.Owner.PageID = "page-b" },
		"source epoch":    func(g *commandKernelGuard) { g.SourceEpoch++ },
		"recreated page":  func(g *commandKernelGuard) { g.PageIncarnation++ },
		"replaced read":   func(g *commandKernelGuard) { g.Requests[0].Generation++ },
		"missing lane":    func(g *commandKernelGuard) { g.Requests = nil },
		"ambiguous lane":  func(g *commandKernelGuard) { g.Requests = append(g.Requests, g.Requests[0]) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			e := kernelTestExecution(t, kernelTestStart(name))
			task := kernelTestTask(t, e, "detail", true)
			e.finishBody(nil)
			live := e.guard.clone()
			change(&live)
			applied := false
			err := task.commit(live, kernelTestEffects(e, "detail.ready"), func() UIStateToken { applied = true; return UIStateToken{} })
			if err == nil || applied || len(e.snapshot().Receipts) != 0 || e.snapshot().Status != "canceled" || e.snapshot().Error.Code != "superseded" {
				t.Fatal("obsolete read published", applied, err, e.snapshot())
			}
			frozen := e.snapshot()
			if task.finish(nil) || !reflect.DeepEqual(frozen, e.snapshot()) {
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
	apply := func() UIStateToken {
		modelRevision++
		return UIStateToken{Run: "run", Revision: modelRevision}
	}
	if err := e.commit(e.guard, effects, apply); err != nil {
		t.Fatal(err)
	}
	effects[0].After.ObjectIDs[0] = "changed effect input"
	e.finishBody(nil)
	live := e.guard.clone()
	live.Requests = append(live.Requests, commandKernelRequestFence{Lane: "unrelated", Generation: 999})
	if err := task.commit(live, kernelTestEffects(e, "detail.ready"), apply); err != nil {
		t.Fatal("unrelated lane invalidated commit", err)
	}
	task.finish(errors.New("content failed after files applied"))
	v := e.snapshot()
	if v.Status != "failed" || len(v.Receipts) != 2 || v.ExecutionID != "detached" || v.Receipts[0].Sequence != 1 || v.Receipts[1].Sequence != 2 || v.Receipts[0].CommittedToken.Revision != 12 || v.Receipts[1].CommittedToken.Revision != 13 {
		t.Fatal("lost partial effects or commit-time versions", v)
	}
	if v.Target.ObjectIDs[0] != strings.Repeat("a", 40) || v.Receipts[0].Effects[0].After.ObjectIDs[0] != v.Target.ObjectIDs[0] {
		t.Fatal("input alias changed frozen command", v)
	}
	copy := e.snapshot()
	copy.Target.ObjectIDs[0] = "mutated result target"
	copy.Receipts[0].Effects[0].After.ObjectIDs[0] = "mutated result effect"
	copy.Receipts[0].CommittedToken.Revision = 1000
	copy.Tasks[0].Status = "mutated result task"
	copy.Error.Message = "mutated result error"
	modelRevision = 1001 // A later UI query cannot rewrite old commit receipts.
	if !reflect.DeepEqual(v, e.snapshot()) {
		t.Fatal("snapshot aliases runtime state")
	}
}

func TestCommandKernelCommitValidatesBeforeSwapAndRejectsReentry(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("guarded-swap"))
	task := kernelTestTask(t, e, "detail", true)
	applied := 0
	apply := func() UIStateToken { applied++; return UIStateToken{} }
	bad := kernelTestEffects(e, "history.selected")
	bad[0].After.Owner.PageID = "other-page"
	if err := e.commit(e.guard, bad, apply); err == nil || applied != 0 {
		t.Fatal("invalid fact published state")
	}
	if err := e.commit(e.guard, nil, apply); err == nil || applied != 0 {
		t.Fatal("missing fact published state")
	}
	if err := e.commit(e.guard, kernelTestEffects(e, "history.selected"), nil); err == nil {
		t.Fatal("missing swap accepted")
	}
	err := e.commit(e.guard, kernelTestEffects(e, "history.selected"), func() UIStateToken {
		if e.cancel("cancel", "reentrant") || e.finishBody(nil) || task.finish(nil) {
			t.Fatal("reentrant termination accepted during state swap")
		}
		if _, err := e.beginTask("reentrant", e.guard, true); err == nil {
			t.Fatal("reentrant task accepted during state swap")
		}
		if err := e.commit(e.guard, kernelTestEffects(e, "reentrant"), apply); err == nil {
			t.Fatal("reentrant commit accepted")
		}
		return UIStateToken{Revision: 1}
	})
	if err != nil || len(e.snapshot().Receipts) != 1 {
		t.Fatal(err, e.snapshot())
	}
	task.finish(nil)
	e.finishBody(nil)
	if e.snapshot().Status != "completed" {
		t.Fatal(e.snapshot())
	}
}

func TestCommandKernelContinuationAndDecorationCompletionBarrier(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("continuations"))
	parent := kernelTestTask(t, e, "detail", true)
	decoration := kernelTestTask(t, e, "decoration", false)
	e.finishBody(nil)
	if _, err := e.beginTask("late-root", e.guard, true); err == nil {
		t.Fatal("sealed body registered root work")
	}
	child, err := parent.continueTask("file", e.guard, true)
	if err != nil {
		t.Fatal(err)
	}
	parent.finish(nil)
	if e.snapshot().Status != "accepted" || e.pending != 1 || parent.finish(nil) {
		t.Fatal("completed before continuation or counted a task twice")
	}
	if _, err := decoration.continueTask("undeclared-required", e.guard, true); err == nil {
		t.Fatal("decoration became mandatory after body sealed")
	}
	child.finish(nil)
	frozen := e.snapshot()
	if frozen.Status != "completed" || decoration.state.Status != "canceled" || e.ctx.Err() == nil || decoration.finish(errors.New("late decorative failure")) {
		t.Fatal("decoration blocked or changed terminal result", frozen)
	}
	if !reflect.DeepEqual(frozen, e.snapshot()) {
		t.Fatal("terminal result changed")
	}
}

func TestCommandKernelOmittedTasksStillBlockCompletion(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("many-tasks"))
	var tasks []*commandKernelTask
	for i := 0; i < commandKernelTaskDisplayLimit+15; i++ {
		tasks = append(tasks, kernelTestTask(t, e, "read", true))
	}
	e.finishBody(nil)
	for _, task := range tasks[:len(tasks)-1] {
		task.finish(nil)
	}
	v := e.snapshot()
	if v.Status != "accepted" || e.pending != 1 || len(v.Tasks) != 128 || v.OmittedTasks != 15 {
		t.Fatal("display budget truncated mandatory work", v, e.pending)
	}
	tasks[len(tasks)-1].finish(nil)
	if e.snapshot().Status != "completed" {
		t.Fatal(e.snapshot())
	}
}

func TestCommandKernelCancellationAndCompletionHaveOneTerminalOutcome(t *testing.T) {
	for _, cancelFirst := range []bool{true, false} {
		t.Run(fmt.Sprint(cancelFirst), func(t *testing.T) {
			e := kernelTestExecution(t, kernelTestStart("terminal"))
			task := kernelTestTask(t, e, "read", true)
			if err := e.commit(e.guard, kernelTestEffects(e, "history.selected"), func() UIStateToken { return UIStateToken{Revision: 1} }); err != nil {
				t.Fatal(err)
			}
			e.finishBody(nil)
			want := "completed"
			if cancelFirst {
				want = "canceled"
				e.cancel("user_cancel", "user canceled")
			} else {
				task.finish(nil)
			}
			frozen := e.snapshot()
			lateApplied := false
			err := task.commit(e.guard, kernelTestEffects(e, "detail.ready"), func() UIStateToken { lateApplied = true; return UIStateToken{} })
			if err == nil || lateApplied || task.finish(errors.New("late failure")) || e.finishBody(nil) || e.cancel("again", "again") {
				t.Fatal("late action accepted")
			}
			if frozen.Status != want || len(frozen.Receipts) != 1 || !reflect.DeepEqual(frozen, e.snapshot()) {
				t.Fatal("terminal state or applied effects changed", e.snapshot())
			}
		})
	}
}

func TestCommandKernelParentCancellationIsOwnerAppliedAndQueryIsPure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	e, err := startCommandKernel(ctx, kernelTestStart("parent-cancel"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.cancel("cleanup", "done") })
	task := kernelTestTask(t, e, "read", true)
	e.finishBody(nil)
	before := e.snapshot()
	canceled := make(chan struct{})
	go func() { cancel(); close(canceled) }()
	<-canceled
	if !reflect.DeepEqual(before, e.snapshot()) {
		t.Fatal("state query applied worker cancellation")
	}
	applied := false
	err = task.commit(e.guard, kernelTestEffects(e, "detail.ready"), func() UIStateToken { applied = true; return UIStateToken{} })
	if err == nil || applied || e.snapshot().Status != "canceled" || e.pending != 0 {
		t.Fatal("canceled worker published", err, e.snapshot())
	}
	deadline, cancelDeadline := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelDeadline()
	if _, err := startCommandKernel(deadline, kernelTestStart("expired")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("expired start did not preserve deadline error", err)
	}
}

func TestCommandKernelBindingRemainsCapturedAcrossContinuation(t *testing.T) {
	start := kernelTestStart("captured-binding")
	start.Binding = gitread.NewBinding(gitread.Executor{Executable: "/old/git"})
	e := kernelTestExecution(t, start)
	parent := kernelTestTask(t, e, "detail", true)
	e.finishBody(nil)
	start.Binding = gitread.NewBinding(gitread.Executor{Executable: "/new/git"})
	child, err := parent.continueTask("file", e.guard, true)
	if err != nil || gitread.BindingFromContext(child.owner.ctx) != e.binding || e.binding.Executor().Executable != "/old/git" {
		t.Fatal("continuation replaced captured Binding", err)
	}
	parent.finish(nil)
	child.finish(nil)
	next := kernelTestExecution(t, start)
	if gitread.BindingFromContext(next.ctx).Executor().Executable != "/new/git" || next.result.ExecutionID == "" {
		t.Fatal("new execution did not use supplied new binding or identity")
	}
}

func TestCommandKernelTaskCannotChangeSourceButMayPublishToAnotherPage(t *testing.T) {
	e := kernelTestExecution(t, kernelTestStart("same-source"))
	parent := kernelTestTask(t, e, "locate", true)
	e.finishBody(nil)
	for _, field := range []string{"source", "repository", "worktree", "epoch"} {
		guard := e.guard.clone()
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
		before := e.snapshot()
		if _, err := parent.continueTask("wrong-source", guard, true); err == nil || !reflect.DeepEqual(before, e.snapshot()) || e.pending != 1 {
			t.Fatal("task changed captured source", field, err)
		}
	}
	guard := e.guard.clone()
	guard.Owner.PageID, guard.PageIncarnation = "destination-history", 11
	child, err := parent.continueTask("destination-detail", guard, true)
	if err != nil {
		t.Fatal("same-source cross-page continuation rejected", err)
	}
	guard.Requests[0].Generation++ // Mutating input cannot change the task fence.
	parent.finish(nil)
	target := commandKernelTarget{Owner: child.guard.Owner, ObjectIDs: []string{strings.Repeat("a", 40)}}
	facts := []commandKernelEffect{{Kind: "detail.ready", Before: commandKernelTarget{Owner: target.Owner}, After: target}}
	if err := child.commit(child.guard, facts, func() UIStateToken { return UIStateToken{Revision: 2} }); err != nil {
		t.Fatal(err)
	}
	child.finish(nil)
	v := e.snapshot()
	if v.Status != "completed" || v.Target.Owner.PageID != "history-a" || v.Receipts[0].Effects[0].After.Owner.PageID != "destination-history" {
		t.Fatal("lost original intent or actual publication owner", v)
	}
}

func TestCommandKernelReadReuseChecksEffectiveInheritedBinding(t *testing.T) {
	first := gitread.NewBinding(gitread.Executor{Executable: "/first/git"})
	second := gitread.NewBinding(gitread.Executor{Executable: "/second/git"})
	start := func(id string, inherited, explicit *gitread.Binding) *commandKernelExecution {
		s := kernelTestStart(id)
		s.Binding = explicit
		e, err := startCommandKernel(gitread.WithBinding(context.Background(), inherited), s)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.cancel("cleanup", "done") })
		return e
	}
	producer := start("inherited-producer", first, nil)
	kernelTestTask(t, producer, "read", true)
	producer.finishBody(nil)
	wrong := start("different-inherited-binding", second, nil)
	if wrong.binding != second || gitread.BindingFromContext(wrong.ctx) != second {
		t.Fatal("effective context Binding was not captured")
	}
	if _, err := wrong.reuseRead(producer); err == nil {
		t.Fatal("different inherited Bindings allowed reuse")
	}
	matching := start("matching-inherited-binding", first, nil)
	if _, err := matching.reuseRead(producer); err != nil {
		t.Fatal("matching inherited Binding rejected", err)
	}
	matching.finishBody(nil)
	override := start("explicit-binding-wins", first, second)
	if override.binding != second || gitread.BindingFromContext(override.ctx) != second {
		t.Fatal("explicit Binding did not override inherited Binding")
	}
	if _, err := override.reuseRead(producer); err == nil {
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
			e.finishBody(bodyError)
			if failureAt == "decorative" {
				decoration.finish(errors.New("decorative read failed"))
			}
			if e.snapshot().Status != "accepted" {
				t.Fatal("mandatory task was not awaited")
			}
			var taskError error
			if failureAt == "task" {
				taskError = errors.New("mandatory read failed")
			}
			mandatory.finish(taskError)
			want := "failed"
			if failureAt == "decorative" {
				want = "completed"
			}
			if e.snapshot().Status != want {
				t.Fatal("failure policy", e.snapshot())
			}
		})
	}
	e := kernelTestExecution(t, kernelTestStart("task-cancel"))
	first, second := kernelTestTask(t, e, "first", true), kernelTestTask(t, e, "second", true)
	e.finishBody(nil)
	first.finish(fmt.Errorf("wrapped: %w", context.Canceled))
	if e.snapshot().Status != "canceled" || !second.done || e.pending != 0 || second.finish(nil) {
		t.Fatal("required task cancellation left publication open", e.snapshot())
	}
}

func kernelTestProducer(t *testing.T) (*commandKernelExecution, *commandKernelTask) {
	t.Helper()
	e := kernelTestExecution(t, kernelTestStart("producer"))
	task := kernelTestTask(t, e, "detail", true)
	e.finishBody(nil)
	return e, task
}

func TestCommandKernelReadReuseWaitsForContinuationsWithoutCopyingEffects(t *testing.T) {
	producer, parent := kernelTestProducer(t)
	reader := kernelTestExecution(t, kernelTestStart("reader"))
	if err := reader.commit(reader.guard, kernelTestEffects(reader, "history.selected"), func() UIStateToken { return UIStateToken{Revision: 1} }); err != nil {
		t.Fatal(err)
	}
	dependency, err := reader.reuseRead(producer)
	if err != nil {
		t.Fatal(err)
	}
	reader.finishBody(nil)
	if dependency.finish(nil) || dependency.finishResult("ok", nil) || dependency.owner != reader || parent.owner != producer {
		t.Fatal("reused task lost ownership or could be prematurely completed")
	}
	child, err := parent.continueTask("file", producer.guard, true)
	if err != nil {
		t.Fatal(err)
	}
	parent.finish(nil)
	if producer.snapshot().Status != "accepted" || reader.snapshot().Status != "accepted" {
		t.Fatal("reuse finished at first parent rather than final continuation")
	}
	if err := child.commit(producer.guard, kernelTestEffects(producer, "detail.ready"), func() UIStateToken { return UIStateToken{Revision: 2} }); err != nil {
		t.Fatal(err)
	}
	child.finish(nil)
	p, r := producer.snapshot(), reader.snapshot()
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
				read.finish(nil)
			}
			if _, err := reader.reuseRead(producer); err != nil {
				t.Fatal(err)
			}
			reader.finishBody(nil)
			switch outcome {
			case "reader cancel":
				reader.cancel("user_cancel", "reader canceled")
				frozen := reader.snapshot()
				if producer.ctx.Err() != nil || len(producer.waiters) != 0 {
					t.Fatal("canceling a waiter canceled the producer or leaked subscription")
				}
				read.finish(nil)
				if !reflect.DeepEqual(frozen, reader.snapshot()) || producer.snapshot().Status != "completed" {
					t.Fatal("producer completion changed canceled reader")
				}
			case "producer cancel":
				producer.cancel("user_cancel", "producer canceled")
				if reader.snapshot().Status != "canceled" || len(producer.waiters) != 0 {
					t.Fatal(reader.snapshot())
				}
			case "producer fail":
				read.finish(errors.New("read failed"))
				if reader.snapshot().Status != "failed" || reader.snapshot().Error.Message != "read failed" || len(reader.snapshot().Receipts) != 0 {
					t.Fatal(reader.snapshot())
				}
			case "producer complete before reuse":
				if reader.snapshot().Status != "completed" {
					t.Fatal(reader.snapshot())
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
			if _, err := reader.reuseRead(source); err == nil || reader.pending != 0 || len(source.waiters) != 0 {
				t.Fatal("invalid reuse changed task state", err)
			}
		})
	}
	var readers []*commandKernelExecution
	for i := 0; i < commandKernelReuseLimit; i++ {
		reader := kernelTestExecution(t, kernelTestStart(fmt.Sprintf("reader-%d", i)))
		if _, err := reader.reuseRead(producer); err != nil {
			t.Fatal(err)
		}
		reader.finishBody(nil)
		readers = append(readers, reader)
	}
	last := kernelTestExecution(t, kernelTestStart("over-budget"))
	if _, err := last.reuseRead(producer); err == nil || last.pending != 0 || len(producer.waiters) != 128 {
		t.Fatal("reuse budget was not enforced before registration", err)
	}
	if _, err := last.reuseRead(readers[0]); err == nil {
		t.Fatal("reuse-of-reuse chain accepted")
	}
	producer.cancel("done", "done")
	if len(producer.waiters) != 0 {
		t.Fatal("producer retained canceled readers")
	}
	for _, reader := range readers {
		if reader.snapshot().Status != "canceled" {
			t.Fatal("fanout failed", reader.snapshot())
		}
	}
}
