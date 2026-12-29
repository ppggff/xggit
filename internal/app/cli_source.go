package app

// Cross-feature coordination. Read a bound source off-thread and recheck access on return.

import (
	"context"

	"xggit/internal/automation"
	"xggit/internal/feature/cli"
	"xggit/internal/gitread"
)

func (a *App) cliSources() cli.Sources {
	return a.automation.references.Sources(a.catalog.Store(), a.gitExecutor())
}

func (a *App) cliSourceIdentity(req automation.Request) automation.Response {
	return cli.SourceIdentity(req, a.cliInstance, a.commandRun)
}

// Preparation and disclosure are owner-thread queries. A disabled
// connection cancels the HTTP request. Git I/O owns only admitted values.
func (port cliService) queryCLISource(ctx context.Context, req automation.Request, todo automation.TodoRequest) automation.Response {
	a := port.window
	var plan cli.SourceRead
	prepared := port.automationOnUI(ctx, func() automation.Response {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		return plan.Prepare(a.cliReadAccess(), req, todo, func(ex gitread.Executor) (*gitread.Binding, error) { return a.newExecutionBinding(ex) })
	})
	if prepared.Error != nil || len(prepared.Data) != 0 {
		return prepared
	}
	plan.Read(ctx)
	return port.automationOnUI(ctx, func() automation.Response {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		return plan.Respond(a.cliReadAccess(), req, todo, &a.automation.references)
	})
}
