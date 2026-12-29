package app

// Cross-feature coordination. Connect result selection and continuation to the original read
// and cache display matchers.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/pagekind"
)

func (a *App) selectedHistoryTab(s *session, p *page) {

	title, query, ok := p.timeline.SelectionTab(selectedHistory(p))
	if !ok {
		return
	}
	q := newPage(p.repo, title, pagekind.Revision)
	q.nextHistory.Opened(q.Kind())
	q.timeline = q.timeline.WithQuery(query)
	if !a.addPage(s, q) {
		return
	}
	a.history(s, q, false)
}

func (a *App) stepHistory(e *cmdexec.Execution, s *session, p *page, delta int) error {
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil || lifecycleOf(e).route != "search.navigate" || lifecycleOf(e).owner != s || lifecycleOf(e).origin != p || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) || !lifecycleOf(e).originGuard.Matches(a.liveOpenPageGuard(s, p)) {
		return fmt.Errorf("历史导航缺少原执行目标")
	}
	next, err := p.timeline.Navigate(delta)
	if err != nil {
		return err
	}
	if next.Continue {
		p.nextHistory.Advance()
		a.history(s, p, true)
		return nil
	}
	intent, err := a.resolveHistorySelection(next.Request(a.repositoryCommandKey(s), p.ID()))
	if err != nil {
		return err
	}
	// Reuse is limited to an identical root command. This navigation owns its
	// own read, including when it continues the original window-loading task.
	intent.reuse, intent.reveal = nil, true
	return a.applyHistorySelection(e, intent)
}

type UIHistorySearch = history.SearchSummary

func historySearchState(s *session, p *page) *UIHistorySearch {
	if !hasHistory(p) || p.hasComparisonTable() {
		return nil
	}
	return p.timeline.SearchSummary(p.historyFilter(), p.enrich.state, s.suspension.Paused(), func() history.LocateView { return p.historyLocate().LocateView })
}
