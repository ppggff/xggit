package app

// Cross-feature coordination. Validate completion against the active task and install its
// original command and source before publication.

import (
	"errors"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func (a *App) completeTask(j *cmdexec.Slot, id uint64, apply func(), err error, policy cmdkernel.TaskCancellationPolicy) {
	if message := cmdexec.TaskPolicyRejection(policy); message != "" {
		apply, err = nil, errors.New(message)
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
			command.Finish(cmdexec.AppliedTaskResult(j, id, err))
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
	cmdexec.ApplyTaskResult(j, apply, err, policy)
	if command != nil && lifecycleOf(command.Execution) != nil && lifecycleOf(command.Execution).catalogReload != nil {
		a.settleCatalogReloads(command.Execution)
	}
	a.startPreviewResources()
}
