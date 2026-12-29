package app

// Cross-feature coordination. Bind saved locations to live pages and their reading commands.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/navigator"
)

type UIRecentPageState = navigator.RecentPageState

func (a *App) recentPageVisit(s *session, id string) (navVisit, error) {
	return a.prefs.NavigatorRecent.PageVisit(a.recentOwner(s), id, func(v navVisit) bool { return recentPageMatch(s, v) != nil }, recentTypedRebuildReason)
}

func recentPageMatch(s *session, v navVisit) *page {
	return navigator.MatchReader(v, func(key navigator.ReadingKey) *page {
		return chooseReadingPage(s, s.repo, func(p *page) bool { return p.matchesReading(key) })
	})
}

func (a *App) recentPageStates(s *session) []UIRecentPageState {
	index := recentPageIndex(s, a.prefs.NavigatorRecent)
	return a.prefs.NavigatorRecent.PageStates(s.repo.Identity(), s.repo.Path, func(v navVisit) (string, string) {
		p, reason := a.recentPageStatus(s, v, index)
		if p == nil {
			return "", a.tr(reason)
		}
		return p.ID(), a.tr(reason)
	})
}

// Fixed file and blame visits are resolved by their primary-read command path.
func (a *App) openRecentPage(e *cmdexec.Execution, s *session, target navVisit) {
	if p := recentPageMatch(s, target); p != nil {
		cancelResultOpen(s)
		a.activateRecentReader(e, p, target)
		return
	}
	a.rebuildRecentTypedPage(e, s, target)
}

func (a *App) activateRecentReader(e *cmdexec.Execution, p *page, target navVisit) {
	v := lifecycleOf(e)
	a.whenReadingReady(v, p, func() {
		if recentPageMatch(v.owner, target) != p {
			e.Fail("target_changed", a.tr("页面目标已变化，请重新选择"))
			return
		}
		a.activateLifecyclePage(v.owner, p)
	})
}
