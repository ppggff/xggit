package app

import (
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
