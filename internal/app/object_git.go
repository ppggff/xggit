package app

// Cross-feature coordination. Detach a Git read from its window and recheck the source before
// publishing.

import (
	"xggit/internal/feature/cli"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"

	"xggit/internal/address"
	"xggit/internal/automation"

	"xggit/internal/feature/history"
)

func (a *App) planObjectGit(r automation.ObjectRequest, t address.Address, repo objectRepo) (*cli.GitPlan, automation.Response) {
	s := a.objectWindow(repo)
	return a.cliSources().PlanGit(r, t, repo, history.Range{}, func(ex gitread.Executor) (*gitread.Binding, error) { return a.newExecutionBinding(ex) },
		func() string { return a.cliViewToken(s, s.current()) },
		func(applied bool) cli.Traversal {
			if applied && s != nil && s.pages.Len() > 0 {
				main := s.pages.At(0)
				return main.timeline.AppliedRange(main.Kind() == pagekind.File)
			}
			return history.AllReferences()
		})
}

func (a *App) finishObjectGit(req automation.Request, p *cli.GitPlan, data cli.Data) automation.Response {
	return a.automation.references.FinishGit(req, p, data, cli.GitDelivery{
		Sources: a.cliSources(), Check: a.checkObjectView, UI: a.executeCLIUI, Submit: a.submitObject, Open: a.openObjectRef,
		Current: func() (string, string, string) {
			s := a.current()
			return a.cliViewToken(s, s.current()), a.collaborationSpace(s), s.current().ID()
		},
	})
}
