package app

// Cross-feature coordination. Authenticate and dispatch automation requests.

import (
	"encoding/json"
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
	result := a.ExecuteUICommand(authenticatedCommand(req.Command, req.Arguments, discussion.Caller{Actor: &actor, StatusAllowed: status}))
	if result.Error != nil {
		a.reportError(result.Error.Message)
		return automation.Response{Error: &automation.Error{Code: result.Error.Code, Message: result.Error.Message}}
	}
	return cli.Response(map[string]any{"data": result.Data, "status": result.Status, "requestId": result.RequestID, "commandId": result.CommandID}, true)
}

func authenticatedCommand(id string, raw json.RawMessage, caller discussion.Caller) UICommandRequest {
	return UICommandRequest{Version: UICommandSchema, ID: id, Source: "automation", Arguments: raw, capture: &commandCapture{caller: &caller}}
}

func (a *App) collaborationUIState() map[string]any {
	return discussion.Summary(a.collaboration.store, a.collaboration.err)
}
