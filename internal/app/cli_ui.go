package app

// Cross-feature coordination. Post admitted requests and polls on the UI thread.

import (
	"context"

	"xggit/internal/automation"
	"xggit/internal/feature/cli"
)

func (port cliService) queryCLIUI(ctx context.Context, req automation.Request) automation.Response {
	a := port.window
	return cli.Poll[UIHistoryWindow](ctx, req, port.automationOnUI, a.executeCLIUI)
}

func (a *App) executeCLIUI(req automation.Request, r automation.UIRequest) automation.Response {
	if failure := a.cliSourceIdentity(req); failure.Error != nil {
		return failure
	}
	g, author, err := a.cliAccess(req)
	if err != nil {
		return cli.Error("permission_denied")
	}
	request := cli.UIRequest[cliViewPort, cli.Scope]{Host: cliViewPort{window: a}, Grant: g, Request: req, View: r, Registered: author != nil, Write: g.CanWrite(), Actor: g.Actor(author)}
	return automationUI.Execute(request)
}
