package app

// Cross-feature coordination. Validate completion against the active task and install its
// original command and source before publication.

import (
	"context"
	"errors"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func (a *App) completeTask(j *cmdexec.Slot, id uint64, apply func(), err error, policy cmdkernel.TaskCancellationPolicy) {
	if policy != cmdkernel.DiscardCanceledRead && policy != cmdkernel.SettleCanceledTransaction {
		apply = nil
		err = fmt.Errorf("missing task cancellation contract")
	}
	if a.closing || id != j.Seq || !j.Busy {
		return
	}
	if command := j.Command; command != nil {
		if command.Kernel.Done || !command.Execution.Kernel.CheckContext() {
			j.Stop()
			return
		}
		if e := command.Execution; !command.Kernel.Guard.Matches(a.typedTaskGuard(e, j, j.Seq)) {
			j.Stop()
			return
		}
	}
	// Resume an independent locate only after restoring the original command
	// and repository binding, including on filter failure or a pending jump.
	defer a.reconcileHistoryScan()
	priorExecutor, priorBinding, priorSource := a.taskExecutor, a.taskBinding, a.taskSourceID
	// File/native dialog work has no repository execution authority. Its
	// continuation resolves the selected location before capturing a Binding.
	a.taskExecutor, a.taskBinding, a.taskSourceID = nil, nil, ""
	if j.Binding != nil {
		executor := j.Executor
		a.taskExecutor, a.taskBinding, a.taskSourceID = &executor, j.Binding, j.SourceID
	}
	defer func() { a.taskExecutor, a.taskBinding, a.taskSourceID = priorExecutor, priorBinding, priorSource }()
	command := j.EndRead(err)
	prior, priorTask := a.commands.active, a.commands.activeTask
	// Every accepted completion installs its own origin. An independent read
	// has no user execution, even when delivered inside an unrelated callback.
	a.commands.active, a.commands.activeTask = nil, nil
	if command != nil {
		a.commands.active, a.commands.activeTask = command.Execution, command
	}
	defer func() {
		if command != nil {
			command.Finish(appliedTaskResult(j, id, err))
		}
		a.commands.active, a.commands.activeTask = prior, priorTask
	}()
	if a.openingRepository(j) {
		defer a.nextOpen()
	}
	resultCallback := j.TakeObserver()
	if resultCallback != nil {
		resultCallback(err)
	}
	applyTaskResult(j, apply, err, policy)
	if command != nil && lifecycleOf(command.Execution) != nil && lifecycleOf(command.Execution).catalogReload != nil {
		a.settleCatalogReloads(command.Execution)
	}
	a.startPreviewResources()
}

// UI apply may fail to persist a successfully probed configuration.
// A chained replacement of the same job must not relabel its parent task.
func appliedTaskResult(j *cmdexec.Slot, id uint64, err error) string {
	if j.Seq == id && j.Result != "" && j.Result != "running" {
		return j.Result
	}
	result, _ := gitread.ClassifyDiagnosticError(err)
	return result
}

// Failure results may carry a UI cleanup, guarded by the same task generation
// as successes. Cancellation must never apply that cleanup to a newer view.
func applyTaskResult(j *cmdexec.Slot, apply func(), err error, policy cmdkernel.TaskCancellationPolicy) {
	if errors.Is(err, context.Canceled) && policy != cmdkernel.SettleCanceledTransaction {
		return
	}
	if err != nil {
		j.ReportError(err.Error())
	}
	if apply != nil {
		apply()
	}
}
