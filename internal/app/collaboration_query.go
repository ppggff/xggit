package app

// Cross-feature coordination. Authenticate and dispatch automation requests.

import (
	"xggit/internal/automation"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"
)

func (port cliService) executeCollaborationAutomation(req automation.Request) automation.Response {
	a := port.window
	if req.Run != a.commandRun() {
		return cli.Error("stale_run")
	}
	actor, status, failure := discussion.Authorize(a.collaboration.store, req.Command, req.Arguments, req.Grant, func(repository, page string) (string, bool) {
		s, _, err := a.collaborationOwner(repository, page)
		if err != nil {
			return "", false
		}
		return a.collaborationSpace(s), true
	})
	if failure != "" {
		return cli.Error(failure)
	}
	a.collaboration.actor = &actor
	a.collaboration.statusAllowed = status
	defer func() { a.collaboration.actor = nil; a.collaboration.statusAllowed = false }()
	result := a.invokeRawCommand(req.Command, "automation", req.Arguments)
	if result.Error != nil {
		return automation.Response{Error: &automation.Error{Code: result.Error.Code, Message: result.Error.Message}}
	}
	return cli.Response(map[string]any{"data": result.Data, "status": result.Status, "requestId": result.RequestID, "commandId": result.CommandID}, true)
}

func (a *App) collaborationUIState() map[string]any {
	return discussion.Summary(a.collaboration.store, a.collaboration.err)
}
