package app

// Cross-feature coordination. Match saved sidebar choices and order to restored pages and
// pending targets.

import (
	"xggit/internal/feature/sidebar"
)

func captureSidebarPage(p *page, v *savedPage) {
	v.Sidebar = capturePageSidebar(p)
}

func installSidebarPage(p *page, v *savedPage) {
	restorePageSidebar(p, v.Sidebar)
}

func installMainSidebar(s *session, v *savedSession) {
	saved := readMainSidebarFields(v)
	s.current().sideReading = s.current().sideReading.Restored(saved.SidePosition)
	s.current().sidebar = s.current().sidebar.RestoreMain(saved)
}

func installSidebarControls(s *session, v *savedSession) {
	s.current().sidebar = s.current().sidebar.RestoreControls(readSidebarControlsFields(v))
}

func captureWaitingSidebar(p *page, v *savedPage) {
	v.Sidebar = capturePageSidebar(p)
}

func readMainSidebarFields(v *savedSession) sidebar.Main {
	return sidebar.Main{
		SidePosition: v.SidePosition, FilterCollapsed: v.FilterCollapsed, GroupSort: v.GroupSort,
		SideMode: v.SideMode, RefsOnly: v.RefsOnly, Collapsed: v.Collapsed,
	}
}

func writeMainSidebarFields(v *savedSession, s sidebar.Main) {
	v.SidePosition, v.FilterCollapsed, v.GroupSort = s.SidePosition, s.FilterCollapsed, s.GroupSort
	v.SideMode, v.RefsOnly, v.Collapsed = s.SideMode, s.RefsOnly, s.Collapsed
}

func readSidebarControlsFields(v *savedSession) sidebar.Controls {
	return sidebar.Controls{
		SideFilter: v.SideFilter, SideSort: v.SideSort, SideCursorKey: v.SideCursorKey,
	}
}

func writeSidebarControlsFields(v *savedSession, s sidebar.Controls) {
	v.SideFilter, v.SideSort, v.SideCursorKey = s.SideFilter, s.SideSort, s.SideCursorKey
}
