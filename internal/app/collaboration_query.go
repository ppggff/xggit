package app

// Cross-feature coordination. Authenticate and dispatch automation requests.

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"
)

func (a *App) executeCollaborationAutomation(req automation.Request) automation.Response {
	if req.Run != a.commandRun() {
		return cli.Error("stale_run")
	}
	if a.collaboration.store == nil {
		return cli.Error("store_unavailable")
	}
	allowed := req.Command == "todo.list" || req.Command == "todo.get" || req.Command == "thread.list" || req.Command == "thread.get"
	for _, id := range discussion.WriteIDs() {
		if id == req.Command && !strings.HasPrefix(id, "collaboration.") && id != "thread.delete" {
			allowed = true
		}
	}
	if !allowed {
		return cli.Error("command_not_allowed")
	}
	var r collaboration.Request
	dec := json.NewDecoder(bytes.NewReader(req.Arguments))
	dec.DisallowUnknownFields()
	if dec.Decode(&r) != nil || dec.Decode(new(any)) != io.EOF || r.DraftID != "" ||
		r.MarkNumber != 0 || len(r.ItemChanges) != 0 || r.TodoType != "" || r.CLICompositeKey != "" {
		return cli.Error("invalid_arguments")
	}
	s, _, err := a.collaborationOwner(r.Repository, r.Page)
	if err != nil {
		return cli.Error("unknown_repository")
	}
	actor, status, err := a.collaboration.store.Authenticate(a.collaborationSpace(s), req.Grant)
	if err != nil {
		return cli.Error("collaboration_unauthorized")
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
