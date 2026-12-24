package app

import (
	"context"
	"errors"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func TestCommandTaskOwnershipUsesExplicitRootAndSealedParent(t *testing.T) {
	a, _, _ := operationFixture(t)
	q := fileSelectionQueue(a)
	original := testUICommandExecution(t, "original")
	unrelated := testUICommandExecution(t, "unrelated")
	a.commands.active = unrelated
	defer func() { a.commands.active = nil }()
	first := cmdexec.Slot{Busy: true}
	if !a.trackUICommandTask(original, nil, &first, "first", "", 0, 0) {
		t.Fatal("original task rejected")
	}
	parent := first.Command
	original.Kernel.FinishBody(nil)
	second := cmdexec.Slot{}
	defer first.Stop()
	defer second.Stop()
	applied := false
	a.runTask(original, parent, &second, "", "second", taskResources{}, cmdkernel.DiscardCanceledRead, func(context.Context) (func(), error) {
		return func() {
			applied = true
			if a.commands.active != original || a.commands.activeTask == nil || a.commands.activeTask.Execution != original {
				t.Fatal("completion lost original execution")
			}
		}, nil
	})
	if second.Command == nil || second.Command.Execution != original || len(executionResult(unrelated).Tasks) != 0 || original.Kernel.Pending != 2 {
		t.Fatal("registration borrowed unrelated root")
	}
	a.completeTask(&first, first.Seq, nil, nil, cmdkernel.DiscardCanceledRead)
	if executionResult(original).Status != "accepted" {
		t.Fatal("sealed root ended before continuation")
	}
	select {
	case apply := <-q:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("completion missing")
	}
	if !applied || executionResult(original).Status != "completed" || len(executionResult(original).Tasks) != 2 || a.commands.active != unrelated || len(executionResult(unrelated).Tasks) != 0 {
		t.Fatal("original completion or ambient restoration lost")
	}
}

func TestCommandTaskOwnershipRejectsForeignParentBeforeReplacingJob(t *testing.T) {
	for _, mode := range []string{"foreign-parent", "missing-root", "terminal", "sealed-without-parent"} {
		t.Run(mode, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			original := testUICommandExecution(t, "original")
			foreign := testUICommandExecution(t, "foreign")
			parentJob := cmdexec.Slot{Busy: true}
			if !a.trackUICommandTask(foreign, nil, &parentJob, "parent", "", 0, 0) {
				t.Fatal("fixture")
			}
			defer parentJob.Stop()
			target, parent := original, parentJob.Command
			switch mode {
			case "missing-root":
				target = nil
			case "terminal":
				original.Kernel.FinishBody(nil)
				parent = nil
			case "sealed-without-parent":
				hold := cmdexec.Slot{Busy: true}
				if !a.trackUICommandTask(original, nil, &hold, "hold", "", 0, 0) {
					t.Fatal("fixture")
				}
				defer hold.Stop()
				original.Kernel.FinishBody(nil)
				parent = nil
			}
			canceled, called := false, false
			j := cmdexec.Slot{Busy: true, Seq: 42, Cancel: func() { canceled = true }}
			a.runTask(target, parent, &j, "", "rejected", taskResources{}, cmdkernel.DiscardCanceledRead, func(context.Context) (func(), error) { called = true; return nil, nil })
			if canceled || called || !j.Busy || j.Seq != 42 || j.Command != nil || len(executionResult(foreign).Tasks) != 1 {
				t.Fatal("rejected owner replaced existing job")
			}
		})
	}
}

func TestIndependentTaskDoesNotBorrowAmbientExecution(t *testing.T) {
	a, _, _ := operationFixture(t)
	q := fileSelectionQueue(a)
	ambient := testUICommandExecution(t, "ambient")
	a.commands.active = ambient
	defer func() { a.commands.active = nil }()
	entered, release := make(chan struct{}), make(chan struct{})
	j := cmdexec.Slot{}
	defer j.Stop()
	applied := false
	a.runTask(nil, nil, &j, "", "independent", taskResources{}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		close(entered)
		<-release
		return func() { applied = true }, ctx.Err()
	})
	<-entered
	ambient.Kernel.Cancel("fixture_cancel", "cancel unrelated root")
	close(release)
	select {
	case apply := <-q:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("completion missing")
	}
	if !applied || j.Command != nil || j.Result != "ok" || len(executionResult(ambient).Tasks) != 0 {
		t.Fatal("independent scheduler borrowed ambient task/context")
	}
}

func TestIndependentCompletionKeepsOwnBindingAcrossContinuationAndRestoresAmbient(t *testing.T) {
	a, _, p := operationFixture(t)
	q := fileSelectionQueue(a)
	originalBinding := gitread.NewBinding(gitread.Executor{Executable: "/owned/restore/git"})
	ambientBinding := gitread.NewBinding(gitread.Executor{Executable: "/unrelated/command/git"})
	ambient := testUICommandExecution(t, "ambient")
	anchor := cmdexec.Slot{Busy: true}
	if !a.trackUICommandTask(ambient, nil, &anchor, "ambient", "", 0, 0) {
		t.Fatal("fixture")
	}
	defer anchor.Stop()
	ambientTask := anchor.Command
	first, second := cmdexec.Slot{}, cmdexec.Slot{}
	defer first.Stop()
	defer second.Stop()
	onResult, applied, continued := false, false, false

	a.runTask(nil, nil, &first, p.repo.Location(), "independent-first", taskResources{executor: originalBinding.Executor(), binding: originalBinding, sourceID: "restore-source"}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		if gitread.BindingFromContext(ctx) != originalBinding {
			return nil, errors.New("worker lost original binding")
		}
		return func() {
			applied = true
			if a.commands.active != nil || a.commands.activeTask != nil || a.taskBinding != originalBinding {
				t.Fatal("independent application borrowed ambient origin")
			}
			a.taskNamed(&second, p.repo.Location(), "independent-second", func(ctx context.Context) (func(), error) {
				if gitread.BindingFromContext(ctx) != originalBinding {
					return nil, errors.New("continuation lost original binding")
				}
				return func() {
					continued = true
					if a.commands.active != nil || a.commands.activeTask != nil || a.taskBinding != originalBinding {
						t.Fatal("second completion borrowed ambient origin")
					}
				}, nil
			})
		}, nil
	})
	first.OnResult = func(err error) {
		onResult = true
		if err != nil || a.commands.active != nil || a.commands.activeTask != nil || a.taskBinding != originalBinding || a.taskSourceID != "restore-source" {
			t.Fatal("independent result notification borrowed ambient origin")
		}
	}
	a.commands.active, a.commands.activeTask = ambient, ambientTask
	executor := ambientBinding.Executor()
	a.taskExecutor, a.taskBinding, a.taskSourceID = &executor, ambientBinding, "ambient-source"
	defer func() {
		a.commands.active, a.commands.activeTask = nil, nil
		a.taskExecutor, a.taskBinding, a.taskSourceID = nil, nil, ""
	}()
	for i := 0; i < 2; i++ {
		select {
		case apply := <-q:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("independent completion missing")
		}
		if a.commands.active != ambient || a.commands.activeTask != ambientTask || a.taskBinding != ambientBinding || a.taskExecutor != &executor || a.taskSourceID != "ambient-source" {
			t.Fatal("completion failed to restore outer environment")
		}
	}
	if !onResult || !applied || !continued || len(executionResult(ambient).Tasks) != 1 || second.Command != nil || second.Binding != originalBinding {
		t.Fatal("independent continuation joined unrelated execution")
	}
}
