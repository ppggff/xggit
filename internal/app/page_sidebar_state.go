package app

// Cross-feature coordination. Join sidebar checkpoints to the page and its workspace
// projection.

import (
	"xggit/internal/feature/sidebar"
)

// Only durable view values belong in a page snapshot. Tasks and projections are
// owned by the live page and are reconstructed, never serialized.
type savedSidebar = sidebar.Checkpoint

func capturePageSidebar(p *page) *savedSidebar { return p.sidebar.Checkpoint(p.sideReading) }
func restorePageSidebar(p *page, v *savedSidebar) {
	if v != nil {
		p.sidebar, p.sideReading = v.Install(p.sideReading)
	}
}

// Speculative projection changes must not mutate the live page via copied pointers.
func detachedSidebarContext(s *session) session {
	p := *s.current()
	restorePageSidebar(&p, capturePageSidebar(&p))
	return sidebarContext(s, &p)
}

type UIPageSidebarState = sidebar.PageReport

func (a *App) pageSidebarState(s *session, p *page, refs *sessionReferences) *UIPageSidebarState {
	view := sidebarContext(s, p)
	projection := a.cachedSidebarRows(&view, refs)
	return projection.Page(p.sidebar, refs.remoteGroups, projection.Token(a.sidebarBinding(s, p)))
}

func (p *page) initialSidebar()       { p.sidebar = p.sidebar.WithSort("名称") }
func (p *page) invalidateMembership() { p.membership = p.membership.Invalidated() }

func (p *page) installFavoriteOrder()  { p.sidebar = p.sidebar.ArrangedFavorites() }
func (p *page) useSelectedReferences() { p.sidebar = p.sidebar.WithMode("选定引用") }
