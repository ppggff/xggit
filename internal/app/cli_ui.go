package app

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

type cliUIRuntime struct {
	marks          map[uint64]cliMarkGroup
	steering       uint64
	findRevision   uint64
	search         cliSearchReceipt
	markAdmission  *cliMarkAdmission
	showAdmission  *cliShowAdmission
	operations     map[string]cliShowOperation
	operationOrder []string
}

func (a *App) queryCLIUI(ctx context.Context, req automation.Request) automation.Response {
	r, err := automation.DecodeUIRequest(req)
	if err != nil {
		return automationError("invalid_arguments")
	}
	if req.Method == "cli.ui.find" && req.Local && r.Operation == "" {
		r.Operation = automation.NewCallID()
	}
	poll := func() automation.Response { return a.executeCLIUI(req, r) }
	result := a.automationOnUI(ctx, poll)
	if req.WaitMillis == 0 || result.Error != nil || result.Ready {
		return result
	}
	if req.Method == "cli.ui.find" {
		// Only the initial call may mutate. All timer ticks observe its receipt.
		req.Method = "cli.ui.find.result"
		r = automation.UIRequest{Operation: r.Operation}
	}
	if req.Method == "cli.ui.state" && r.Page == "" {
		var state cliUIView
		if json.Unmarshal(result.Data, &state) == nil {
			r.Page = state.Page
		}
	}
	if req.Method == "cli.ui.show" {
		r.Operation = cliUIOperationID(result.Data)
		if r.Operation == "" {
			return result
		}
		req.Method = "cli.ui.result"
	}
	deadline := time.NewTimer(time.Duration(req.WaitMillis) * time.Millisecond)
	defer deadline.Stop()
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for !result.Ready && result.Error == nil {
		select {
		case <-ctx.Done():
			return automationError("query_canceled")
		case <-deadline.C:
			return result
		case <-ticker.C:
			result = a.automationOnUI(ctx, poll)
		}
	}
	return result
}

func (a *App) executeCLIUI(req automation.Request, r automation.UIRequest) automation.Response {
	if failure := a.cliSourceIdentity(req); failure.Error != nil {
		return failure
	}
	g, author, err := a.cliAccess(req)
	if err != nil {
		return automationError("permission_denied")
	}
	if req.Method == "cli.ui.state" {
		return a.cliUIState(req, r, g, author != nil)
	}
	if author == nil {
		return automationError("permission_denied")
	}
	actor := collaboration.Actor{ID: author.ID, ClientID: g.ID, PublicNumber: author.Number, Name: author.DisplayName, Kind: "agent"}
	switch req.Method {
	case "cli.ui.find":
		return a.cliUIFind(req, r, g)
	case "cli.ui.find.result":
		return a.cliUIFindResult(req, r.Operation, g)
	case "cli.ui.show":
		if !g.write {
			return automationError("permission_denied")
		}
		return a.cliShow(req, r, g, actor)
	case "cli.ui.result":
		return a.cliShowResult(r.Operation, g, actor)
	case "cli.ui.mark.set", "cli.ui.mark.get", "cli.ui.mark.clear":
		return a.cliMark(req, r, g, actor)
	}
	return automationError("invalid_arguments")
}

func cliSortedMarks(groups map[uint64]cliMarkGroup) []cliMarkGroup {
	out := make([]cliMarkGroup, 0, len(groups))
	for _, group := range groups {
		out = append(out, group)
	}
	slices.SortFunc(out, func(a, b cliMarkGroup) int {
		if a.Number < b.Number {
			return -1
		}
		if a.Number > b.Number {
			return 1
		}
		return 0
	})
	return out
}
