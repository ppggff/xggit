package app

// Cross-feature coordination. Post admitted requests and polls on the UI thread.

import (
	"context"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
)

type cliUIRuntime struct {
	steering       uint64
	findRevision   uint64
	search         cliSearchReceipt
	markAdmission  *cli.Admission
	showAdmission  *cliShowAdmission
	operations     map[string]cliShowOperation
	operationOrder []string
}

func (a *App) queryCLIUI(ctx context.Context, req automation.Request) automation.Response {
	return cli.Poll[UIHistoryWindow](ctx, req, a.automationOnUI, a.executeCLIUI)
}

func (a *App) executeCLIUI(req automation.Request, r automation.UIRequest) automation.Response {
	if failure := a.cliSourceIdentity(req); failure.Error != nil {
		return failure
	}
	g, author, err := a.cliAccess(req)
	if err != nil {
		return cli.Error("permission_denied")
	}
	request := cli.UIRequest[*App, cliScope]{Host: a, Grant: g, Request: req, View: r, Registered: author != nil, Write: g.write}
	if author != nil {
		request.Actor = collaboration.Actor{ID: author.ID, ClientID: g.ID, PublicNumber: author.Number, Name: author.DisplayName, Kind: "agent"}
	}
	return automationUI.Execute(request)
}
