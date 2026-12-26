package app

import (
	"xggit/internal/bookmark"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
)

// Cross-feature coordination. The sidebar can use this repository's
// detached reference index, along with the current history's scope.
type sidebarRefOrder = sidebar.RefOrder

func sideBookmark(r sideRow) bookmark.Bookmark {
	return bookmark.Bookmark{Kind: r.Kind, Target: r.Target, Path: r.Path}
}

func sidebarSource(s *session) sidebar.Source {
	p := s.current()
	return sidebar.Source{State: p.sidebar, Membership: p.membership, Dynamic: p.dynamicReferences(), ReferenceMode: p.timeline.ReferenceMode(), Included: p.timeline.Included(), Hidden: p.timeline.Hidden(), Path: s.repo.Path, Working: s.repo.Capability(gitread.CapWorkingTree).Available, Worktrees: s.worktrees, Stashes: s.stashes, Modules: s.modules}
}
func (a *App) sidebarSource(s *session) sidebar.Source {
	input := sidebarSource(s)
	input.Stars, input.Recent = a.prefs.Stars[s.repo.Identity()], a.prefs.Recent[s.repo.Identity()]
	input.HashLength = preferences.HashLength(a.prefs.HashLength)
	return input
}
func (a *App) sortedRefs(s *session) *sidebar.RefOrder {
	refs := s.referenceLookup()
	order, replace := sidebar.ReferenceOrder(s.current().sidebar, s.refs, refs.Index, a.prefs.Stars[s.repo.Identity()], s.current().sidebarRefOrder, refs.sidebarRefOrder)
	if replace {
		refs.sidebarRefOrder = order
	}
	s.current().sidebarRefOrder = order
	return order
}
func (a *App) sortedBookmarks(s *session, group string) []bookmark.Bookmark {
	return a.sidebarSource(s).Bookmarks(group)
}
func visibleStarIndices(s *session, xs []bookmark.Bookmark) []int {
	return sidebarSource(s).VisibleStars(xs)
}
func sidebarAllows(s *session, kind, target string) bool {
	return sidebarSource(s).Allows(kind, target)
}

func (a *App) buildSidebarRows(s *session, order *sidebar.RefOrder) []sideRow {
	rows, state := a.sidebarSource(s).Rows(order)
	s.current().sidebar = state
	return rows
}
