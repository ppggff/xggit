package app

// Cross-feature coordination. Read a bound source off-thread and recheck access on return.

import (
	"context"
	"xggit/internal/feature/cli"

	"xggit/internal/automation"
	"xggit/internal/gitread"
)

func (a *App) cliSources() cli.Sources {
	return a.automation.references.Sources(a.catalog.Store(), a.gitExecutor())
}

func (a *App) cliSourceIdentity(req automation.Request) automation.Response {
	instance, err := a.cliInstance()
	if err != nil {
		return cli.Error("instance_unavailable")
	}
	if !cli.Connected(req, instance, a.commandRun) {
		return cli.Error("connection_changed")
	}
	return automation.Response{}
}

// Preparation and disclosure are owner-thread queries. A disabled
// connection cancels the HTTP request. Git I/O owns only admitted values.
func (a *App) queryCLISource(ctx context.Context, req automation.Request, todo automation.TodoRequest) automation.Response {
	var plan cli.SourceRead
	prepared := a.automationOnUI(ctx, func() automation.Response {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		return plan.Prepare(a.cliReadAccess(), req, todo, func(ex gitread.Executor) (*gitread.Binding, error) { return a.newExecutionBinding(ex) })
	})
	if prepared.Error != nil || len(prepared.Data) != 0 {
		return prepared
	}
	plan.Read(ctx)
	return a.automationOnUI(ctx, func() automation.Response {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		return plan.Respond(a.cliReadAccess(), req, todo, &a.automation.references)
	})
}
