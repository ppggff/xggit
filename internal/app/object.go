package app

// Cross-feature coordination. Resolve local addresses against catalog, tabs and command
// access.

import (
	"context"
	"xggit/internal/feature/cli"

	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/buildinfo"
)

type objectRepo = cli.WindowRepository

func (a *App) objectRepos() cli.Repositories {
	return cli.CatalogRepositories(a.catalog.Store(), func(add func(string, cli.OpenSource)) {
		for i, s := range a.sessions.All() {
			if ref, ok := a.catalogRefForSession(s); ok {
				tab := cli.OpenSource{Index: i, Active: s == a.current(), HasRepo: s.repo != nil, HasPage: s.current() != nil}
				if s.repo != nil {
					tab.Location = s.repo.Location()
				}
				if p := s.current(); p != nil {
					tab.Page = p.ID()
				}
				add(ref.SourceID, tab)
			}
		}
	})
}

func (a *App) objectWindow(repo objectRepo) *session {
	if i, opened := repo.Tab(); opened {
		return a.sessions.At(i)
	}
	return nil
}
func (a *App) objectRepo(key string) (objectRepo, error) { return a.objectRepos().Resolve(key) }
func (a *App) objectDiscussion(uri, instance string) (string, error) {
	return cli.DiscussionTarget(uri, instance, a.objectRepo)
}

func (port cliService) queryObject(ctx context.Context, req automation.Request) automation.Response {
	a := port.window
	r, t, err := automation.DecodeObject(req.Arguments)
	if err != nil {
		return cli.Failure("invalid_arguments", err)
	}
	var plan *cli.GitPlan
	initial := port.automationOnUI(ctx, func() automation.Response {
		ports := cli.ObjectDispatch{Enabled: a.prefs.AutomationEnabled, Identity: a.cliSourceIdentity, Check: a.checkObjectView, App: a.objectApp,
			Result: a.objectResult, Repository: a.objectRepo, Panel: a.workspacePanelOpen, Submit: a.submitObject, UI: a.objectUI, Collab: a.objectCollab,
			Git: func(r automation.ObjectRequest, t address.Address, repo objectRepo) automation.Response {
				var failure automation.Response
				plan, failure = a.planObjectGit(r, t, repo)
				return failure
			}}
		return ports.Dispatch(req, r, t)
	})
	if initial.Error != nil || plan == nil {
		return initial
	}
	data, err := plan.Read(ctx)
	if err != nil {
		return cli.ObjectReadFailure(err)
	}
	return port.automationOnUI(ctx, func() automation.Response {
		if failure := cli.ObjectAccess(req, a.prefs.AutomationEnabled, a.cliSourceIdentity); failure.Error != nil {
			return failure
		}
		return plan.Describe(a.finishObjectGit(req, plan, data))
	})
}
func (a *App) objectApp(req automation.Request, r automation.ObjectRequest, t address.Address) automation.Response {
	return a.objectRepos().Application(req, r, t, cli.Build{Version: buildinfo.Version, Build: buildinfo.Build, Channel: buildinfo.Channel}, a.workspacePanelOpen, func() (bool, bool) {
		usage, _ := a.automation.server.UsageState()
		feedback, _ := a.automation.server.FeedbackState()
		return usage, feedback
	}, a.submitObject)
}
func (a *App) objectCollab(req automation.Request, r automation.ObjectRequest, t address.Address, repo objectRepo) automation.Response {
	return a.cliReadAccess().Collaboration(req, r, t, repo, a.submitObject, a.openObjectRef, a.executeCLITodo)
}
