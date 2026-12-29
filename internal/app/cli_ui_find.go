package app

// Cross-feature coordination. Coordinate foreground search commands and validate their
// receipts.

import (
	"xggit/internal/feature/cli"

	"xggit/internal/automation"
)

type cliUIFindView = cli.FindView[UIHistoryWindow]

func (a *App) cliUIFindAvailability(s *session, p *page, g cli.Scope, registered bool) string {
	return g.FindAvailability(registered, a.foregroundPage(s, p), func() cli.FindAccess {
		return cli.FindAccess{Todo: p.notes.HasList(), Table: p.hasCommitTable(), ContentRead: a.prefs.AutomationContentRead, Unavailable: s.unavailable.Present(),
			Editable: func() bool { return p.historyFilter().Editable }, Modal: a.workspaceModalOpen, Panel: a.commandPanel.Open,
			Branch: func() string { return p.notes.List().Branch }, Index: func() (bool, string, string) {
				_, key := a.todoFindProjection(s, p, p.notes.List())
				return p.collaborationIndex.Ready(), p.collaborationIndex.Key(), key
			}}
	})
}

func (a *App) cliUIFindView(instance string, s *session, p *page, g cli.Scope, registered bool) cliUIFindView {
	guard := a.cliFindGuard(s, p, g, registered)
	v := cliUIFindView{Availability: guard.availability, ViewToken: guard.token}
	if p == nil {
		return v
	}
	find := guard.input
	return v.WithPosition(instance, p.ID(), find, p.notes.HasList(), guard.rows.Mode != "", guard.locate.cliLocate(),
		func() (int, int) { return p.findInHistoryList(guard.rows, find).Position(find.Current) },
		func() cli.FindHits {
			todo := p.todoListValue()
			rows, _ := p.todoListRows(guard.todos, todo, guard.indexKey)
			results := p.todoFindResults(guard.todos, rows, todo, guard.indexKey)
			var hits cli.FindHits
			hits.Index, hits.Count = results.Count(find.Current)
			if hits.Index > 0 {
				hits.Current = (cli.TodoScope{}).Row(rows[results.Row(hits.Index-1)], a.collaborationSpace(s))
			}
			return hits
		})
}

func (a *App) cliListSearchInputPending(s *session, p *page) bool {
	return (cli.FindSite{Todo: p.notes.HasList()}).InputPending(func() bool { return a.pendingDiscussionSearch(p) }, func() bool { return a.historyUI.QueryPending(a.historyScene(s, p)) })
}

func (a *App) cliUIFind(req automation.Request, r automation.UIRequest, g cli.Scope) automation.Response {
	if !g.CanWrite() {
		return cli.Error("permission_denied")
	}
	s, p, _ := a.cliUIPage(g, "")
	if p == nil {
		return cli.Error("permission_denied")
	}
	guard := a.cliFindGuard(s, p, g, true)
	site := cli.FindSite{Repository: func() string { return a.repositoryCommandKey(s) }, Page: p.ID(), Availability: guard.availability, Token: guard.token,
		History: hasHistory(p), Todo: p.notes.HasList(), Comparison: p.hasComparisonTable(), Enabled: guard.input.Enabled}
	plan, failure := site.PlanFind(r, req.WaitMillis > 0, func() bool { return a.cliListSearchInputPending(s, p) },
		func(find *automation.UIFindRequest) (string, cli.HistoryInput, error) {
			return a.cliHistoryCommand(s, p, find)
		})
	if failure.Error != nil {
		return failure
	}
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, Source: "automation", ID: plan.ID, Arguments: plan.Arguments})
	if failure := cli.FindFailure(result); failure.Error != nil {
		return failure
	}
	a.automation.ui.findRevision++
	a.automation.ui.search = cli.AcceptedSearch(req.Local, r, hasHistory(p), p.hasComparisonTable(), p.commandInstance, p.historyFindIntent, a.navigationFocus)
	return a.cliSearchResponse(req, s, p, g, r.Find)
}

func (a *App) cliSearchResponse(req automation.Request, s *session, p *page, g cli.Scope, r *automation.UIFindRequest) automation.Response {
	v := a.cliUIFindView(req.Instance, s, p, g, true)
	return v.SearchResponse(r, p.notes.HasList() || p.hasComparisonTable(), func() cli.Data { return cliBackground(s, p) },
		func() cli.FilterView[UIHistoryWindow] { return cliFilter(p.historyFilter(), p) }, func() cli.LocateView { return p.historyLocate().cliLocate() })
}

func (a *App) cliUIFindResult(req automation.Request, id string, g cli.Scope) automation.Response {
	original := a.automation.ui.search
	if !original.Accepts(req.Local, g.CanWrite(), id) {
		return cli.Error("view_changed")
	}
	s, p, _ := a.cliUIPage(g, "")
	if p == nil {
		return cli.Error("permission_denied")
	}
	find, ok := original.Result(p.commandInstance, p.historyFindIntent, a.navigationFocus(), hasHistory(p), p.hasComparisonTable())
	if !ok {
		return cli.Error("view_changed")
	}
	return a.cliSearchResponse(req, s, p, g, find)
}
