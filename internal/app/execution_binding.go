package app

// Cross-feature coordination. Bind work to a single execution and restore the caller's source
// and task after each nested step.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/sourceaccess"
)

// Independent reading resolves current applied configuration, without borrowing
// the execution, source or binding of an unrelated owner-thread callback.
func (a *App) configuredExecutionForLocation(location string) (gitread.Executor, error) {
	if ref, ok := a.catalogLookup(location); ok {
		return sourceaccess.Executor(a.catalog.Snapshot(), ref, a.gitExecutor())
	}
	executor := a.gitExecutor()
	executor.SSH = gitread.SSHConfig{}
	endpoint, _, err := gitread.ParseLocation(location)
	if err != nil {
		return gitread.Executor{}, err
	}
	if endpoint.Host != "" {
		if profile, ok := a.prefs.SSHProfiles[endpoint.ID()]; ok {
			endpoint = profile
		}
		executor.SSH = endpoint
	}
	return executor, nil
}

// Select configuration once per task. A continuation on the same endpoint uses
// its parent snapshot; independent tasks see newly applied preferences.
func (a *App) executionForLocation(location string) gitread.Executor {
	executor := a.gitExecutor()
	if a.taskExecutor != nil {
		executor = *a.taskExecutor
	}
	if location == "" {
		return executor
	}
	if selected, ok := a.catalogExecutor(location); ok {
		ref, _ := a.catalogLookup(location)
		if a.taskExecutor != nil && a.taskSourceID != "" && a.taskSourceID == ref.SourceID {
			return *a.taskExecutor
		}
		return selected
	}
	executor.SSH = gitread.SSHConfig{}
	if endpoint, _, err := gitread.ParseLocation(location); err == nil && endpoint.Host != "" {
		if a.taskExecutor != nil && a.taskExecutor.SSH.Host != "" && a.taskExecutor.SSH.ID() == endpoint.ID() {
			endpoint = a.taskExecutor.SSH
		} else if profile, ok := a.prefs.SSHProfiles[endpoint.ID()]; ok {
			endpoint = profile
		}
		executor.SSH = endpoint
	}
	return executor
}
func (a *App) bindingForTask(executor gitread.Executor) (*gitread.Binding, error) {
	if a.taskBinding != nil && a.taskBinding.Executor() == executor {
		return a.taskBinding, nil
	}
	return a.newExecutionBinding(executor)
}

func (a *App) newExecutionBinding(executor gitread.Executor) (*gitread.Binding, error) {
	if a.bindingFactory == nil {
		a.bindingFactory = gitread.NewBindingFactory(a.sshTransport)
	}
	binding, err := a.bindingFactory.Bind(executor)
	// Retain the legacy transport seam for existing isolated fixtures/lifecycle.
	a.sshTransport = a.bindingFactory.Transport()
	return binding, err
}

// Opening a sequence closes two panels on the root command. The next step
// runs after the previous execution has been restored.
func (a *App) closeSequencePanels(e *cmdexec.Execution) {
	prior := a.commands.active
	a.commands.active = e
	a.coordinatePanelClose(e, "command-library")
	a.coordinatePanelClose(e, "navigator")
	a.commands.active = prior
}

// Leaf commands are separate executions even when the owner-thread caller
// already has an active command or task. Restore both on every exit, including
// a failure to acquire the requested source binding.
func (a *App) dispatchSequenceStep(request UICommandRequest, owner *session, p *page) cmdexec.Result {
	priorCommand, priorTask := a.commands.active, a.commands.activeTask
	priorExecutor, priorBinding, priorSource := a.taskExecutor, a.taskBinding, a.taskSourceID
	a.commands.active, a.commands.activeTask = nil, nil
	defer func() {
		a.commands.active, a.commands.activeTask = priorCommand, priorTask
		a.taskExecutor, a.taskBinding, a.taskSourceID = priorExecutor, priorBinding, priorSource
	}()
	if owner != nil {
		source := request.sequence.run.sources[owner]
		if source.binding == nil {
			var err error
			source.binding, err = a.bindingForTask(source.executor)
			if err != nil {
				return cmdexec.Result{RequestID: newCommandRequestID(), CommandID: request.ID, Status: "rejected", Error: &cmdkernel.Error{Code: "execution_unavailable", Message: err.Error()}}
			}
		}
		a.taskExecutor, a.taskBinding, a.taskSourceID = &source.executor, source.binding, a.historyOwner(owner, p).SourceID
	} else {
		a.taskExecutor, a.taskBinding, a.taskSourceID = nil, nil, ""
	}

	return a.ExecuteUICommand(request)
}
func (a *App) withLocationBinding(e *cmdexec.Execution, fn func()) {
	executor := e.Kernel.Binding.Executor()
	oldExecutor, oldBinding, oldSource := a.taskExecutor, a.taskBinding, a.taskSourceID
	a.taskExecutor, a.taskBinding, a.taskSourceID = &executor, e.Kernel.Binding, e.Kernel.Guard.Owner.SourceID
	defer func() { a.taskExecutor, a.taskBinding, a.taskSourceID = oldExecutor, oldBinding, oldSource }()
	fn()
}

// A scoped synchronous task allows a source-page command to commit a different
// page under that page's guard, without nesting public commands or fake Effects.
func (a *App) locationCommitTask(e *cmdexec.Execution, p *page, kind string, fn func(*cmdexec.Task) error) error {
	prior := a.commands.activeTask
	j := &cmdexec.Slot{Location: p.repo.Location(), SourceID: e.Kernel.Guard.Owner.SourceID, Binding: e.Kernel.Binding}
	if !a.trackUICommandTask(e, prior, j, kind, "", 0, 0) {
		return fmt.Errorf("无法登记定位提交")
	}
	task := j.Command
	a.commands.activeTask = task
	err := fn(task)
	a.commands.activeTask = prior
	if err != nil {
		task.Finish("failed")
	} else {
		task.Finish("ok")
	}
	return err
}

func (a *App) closeExecutionBindings() {
	if a.bindingFactory != nil {
		a.bindingFactory.Close()
	} else {
		a.sshTransport.Close()
	}
}
