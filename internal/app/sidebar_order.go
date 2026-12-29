package app

// Cross-feature coordination. The sidebar can use this repository's detached reference index,
// along with the current history's scope.

import (
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
)

type sidebarRefOrder = sidebar.RefOrder

func sidebarSource(s *session) sidebar.Source { return sidebarSourceFor(s, s.current()) }
func sidebarSourceFor(s *session, p *page) sidebar.Source {
	return sidebar.Source{State: p.sidebar, Membership: p.membership, Dynamic: p.dynamicReferences(), ReferenceMode: p.timeline.ReferenceMode(), Included: p.timeline.Included(), Hidden: p.timeline.Hidden(), Path: s.repo.Path, Working: s.repo.Capability(gitread.CapWorkingTree).Available, Worktrees: s.worktrees, Stashes: s.stashes, Modules: s.modules}
}
func (a *App) sidebarSource(s *session) sidebar.Source {
	return a.sidebarSourceFor(s, s.current())
}
func (a *App) sidebarSourceFor(s *session, p *page) sidebar.Source {
	input := sidebarSourceFor(s, p)
	input.Stars, input.Recent = a.prefs.Stars[s.repo.Identity()], a.prefs.Recent[s.repo.Identity()]
	input.HashLength = preferences.HashLength(a.prefs.HashLength)
	return input
}
func (a *App) sortedRefs(s *session) sidebar.RefOrder {
	refs := s.referenceLookup()
	order := sidebar.OrderForPage(s.current().sidebar, s.refs, refs.Index, a.prefs.Stars[s.repo.Identity()], s.current().sidebarRefOrder, refs.sidebarRefOrder, func(order sidebar.RefOrder) { refs.sidebarRefOrder = order })
	s.current().sidebarRefOrder = order
	return order
}

func (a *App) buildSidebarRows(s *session, order sidebar.RefOrder) []sideRow {
	rows, state := a.sidebarSource(s).Rows(order)
	s.current().sidebar = state
	return rows
}
