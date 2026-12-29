package app

// Cross-feature coordination. Bind a server instance to the live catalog and author store.

import (
	"errors"
	"xggit/internal/feature/cli"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

func (a *App) cliInstance() (string, error) {
	if a.collaboration.store == nil {
		return "", errors.New("协作存储不可用")
	}
	return a.collaboration.store.PublicIdentity()
}

func (port cliService) executeCLI(req automation.Request) automation.Response {
	a := port.window
	instance, err := a.cliInstance()
	if err != nil {
		return cli.Failure("instance_unavailable", err)
	}
	return cli.Serve(req, instance, a.commandRun, a.collaboration.store, a.executeCLITodo, func(g collaboration.Grant, author *collaboration.CLIAuthorIdentity) map[string]any {
		return cli.ConnectionStatus(instance, a.commandRun(), g, author, a.catalog.Store(), a.prefs.AutomationContentRead, func(yield func(string) bool) {
			for _, s := range a.sessions.All() {
				if !yield(a.collaborationSpace(s)) {
					return
				}
			}
		})
	})
}

func (a *App) cliConnectionText() (string, error) {
	instance, err := a.cliInstance()
	command, err := cli.AgentCommand(instance, automationDirectory(), err)
	if err != nil {
		return "", err
	}
	return cli.ConnectionText(command, instance, a.catalog.Store(), a.collaboration.store.PublicNumber, func() (string, string, bool) {
		s := a.current()
		if s == nil || s.current() == nil {
			return "", "", false
		}
		return a.collaborationSpace(s), s.current().todoListValue().Selected, true
	}), nil
}

func (a *App) cliAgentCommand() (string, error) {
	instance, err := a.cliInstance()
	return cli.AgentCommand(instance, automationDirectory(), err)
}
