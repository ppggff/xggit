package app

// Cross-feature coordination. Resolve local shorthand and snapshot repository access.

import (
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
)

func (a *App) cliAccess(req automation.Request) (cli.Scope, *collaboration.CLIAuthorIdentity, error) {
	return cli.Authorize(req, a.collaboration.store, a.prefs.AutomationEnabled, a.catalog.Store())
}
func (a *App) cliActorLive(actor collaboration.Actor, repo string, revision uint64, navigationRequired bool) bool {
	return cli.ActorLive(actor, repo, revision, navigationRequired, a.collaboration.store, a.prefs.AutomationEnabled, a.catalog.Store())
}

// Freeze shorthand before the first asynchronous handoff.
func (port cliService) prepareLocalRequest(req *automation.Request) automation.Response {
	a := port.window
	if failure := a.cliSourceIdentity(*req); failure.Error != nil {
		return failure
	}
	return cli.FreezeLocal(req, a.objectDiscussion, func(key string) (string, error) {
		target, err := a.objectRepo(key)
		return target.ID, err
	}, func(find bool) (string, automation.Response) {
		s := a.current()
		if s == nil || s.current() == nil {
			return "", cli.Error("no_active_repo")
		}
		if find {
			g, _, err := a.cliAccess(*req)
			if err != nil {
				return "", cli.Error("access_disabled")
			}
			return a.cliFindGuard(s, s.current(), g, true).token, automation.Response{}
		}
		return a.cliViewToken(s, s.current()), automation.Response{}
	})
}
