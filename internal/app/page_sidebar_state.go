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

// The query exposes each page independently, including background pages. These
// values are observations; the durable serializer uses the full savedSidebar.
type UIPageSidebarState struct {
	Token             string          `json:"token"`
	Filter            string          `json:"filter"`
	Preferences       *sidebar.Report `json:"preferences"`
	Collapsed         []string        `json:"collapsed"`
	FilteredCollapsed []string        `json:"filteredCollapsed"`
	RequestedCursor   string          `json:"requestedCursor"`
	Cursor            string          `json:"cursor"`
}

func (a *App) pageSidebarState(s *session, p *page, refs *sessionReferences) *UIPageSidebarState {
	view := sidebarContext(s, p)
	projection := a.cachedSidebarRows(&view, refs)
	return &UIPageSidebarState{
		Token: a.sidebarPageTokenForRows(s, p, projection.key), Filter: p.sidebar.Filter(),
		Preferences: sidebar.NewReport(p.sidebar, refs.remoteGroups),
		Collapsed:   sidebar.EnabledKeys(p.sidebar.Collapsed()), FilteredCollapsed: sidebar.EnabledKeys(p.sidebar.FilterCollapsed()),
		RequestedCursor: p.sidebar.Cursor(), Cursor: sidebarEffectiveCursor(projection.rows, p.sidebar.Cursor()),
	}
}

func sameSidebarIntent(a, b *savedSidebar) bool { return sidebar.SameIntent(a, b) }

func (p *page) initialSidebar()       { p.sidebar = p.sidebar.WithSort("名称") }
func (p *page) invalidateMembership() { p.membership = p.membership.Invalidated() }

// arrangedFavorites makes a sidebar show the favorites in the order that the
// user gave them.
func arrangedFavorites(v sidebar.State) sidebar.State {
	return v.WithOrder(sidebar.Favorites, sidebar.Order{Order: sidebar.Custom})
}
func (p *page) installFavoriteOrder()  { p.sidebar = arrangedFavorites(p.sidebar) }
func (p *page) useSelectedReferences() { p.sidebar = p.sidebar.WithMode("选定引用") }
