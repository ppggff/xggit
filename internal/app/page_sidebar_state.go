package app

import "xggit/internal/stdwidgets"

import (
	"maps"
	"reflect"

	"xggit/internal/workspacenav"
)

// Only durable view values belong in a page snapshot. Tasks and projections are
// owned by the live page and are reconstructed, never serialized.
type savedSidebar struct {
	Filter, Sort, Mode, Cursor string
	Collapsed, FilterCollapsed map[string]bool
	GroupSort                  map[string]sidebarOrder
	Position                   stdwidgets.ListPosition
}

func capturePageSidebar(p *page) *savedSidebar {
	return &savedSidebar{Filter: p.sideFilter, Sort: p.sideSort, Mode: p.sideMode, Cursor: p.sideCursorKey, Collapsed: maps.Clone(p.collapsed), FilterCollapsed: maps.Clone(p.filterCollapsed), GroupSort: maps.Clone(p.groupSort), Position: p.sidePosition}
}
func restorePageSidebar(p *page, v *savedSidebar) {
	if v == nil {
		return
	}
	p.sideFilter, p.sideSort, p.sideMode, p.sideCursorKey = v.Filter, v.Sort, v.Mode, v.Cursor
	p.collapsed, p.filterCollapsed, p.groupSort = maps.Clone(v.Collapsed), maps.Clone(v.FilterCollapsed), maps.Clone(v.GroupSort)
	p.sidePosition = v.Position
	p.sideReadingVersion++
}

// A short-lived projection context shares repository facts and binds a specific
// page. It is never installed as a session or used as a command owner.
func sidebarContext(s *session, p *page) session {
	v := *s
	v.pages = workspacenav.Of(p)
	v.repo = p.repo
	if p.repo.Path != s.repo.Path || p.repo.Head != s.repo.Head {
		v.modules = nil
	}
	return v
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
	Token             string                `json:"token"`
	Filter            string                `json:"filter"`
	Preferences       *UISidebarPreferences `json:"preferences"`
	Collapsed         []string              `json:"collapsed"`
	FilteredCollapsed []string              `json:"filteredCollapsed"`
	RequestedCursor   string                `json:"requestedCursor"`
	Cursor            string                `json:"cursor"`
}

func (a *App) pageSidebarState(s *session, p *page, refs *navigationReferences) *UIPageSidebarState {
	view := sidebarContext(s, p)
	projection := a.cachedSidebarRows(&view, refs)
	return &UIPageSidebarState{
		Token: a.sidebarPageTokenForRows(s, p, projection.key), Filter: p.sideFilter,
		Preferences: sidebarPreferencesForRemotes(&view, refs.remoteGroups),
		Collapsed:   mapKeys(p.collapsed), FilteredCollapsed: mapKeys(p.filterCollapsed),
		RequestedCursor: p.sideCursorKey, Cursor: sidebarEffectiveCursor(projection.rows, p.sideCursorKey),
	}
}

func sameSidebarIntent(a, b *savedSidebar) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	x, y := *a, *b
	x.Position, y.Position = stdwidgets.ListPosition{}, stdwidgets.ListPosition{}
	return reflect.DeepEqual(x, y)
}
