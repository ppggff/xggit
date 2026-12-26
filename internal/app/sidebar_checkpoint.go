// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"maps"
	"xggit/internal/feature/sidebar"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureSidebarPage(p *page, v *savedPage) {
	v.Sidebar = capturePageSidebar(p)
}

func installSidebarPage(p *page, v *savedPage) {
	restorePageSidebar(p, v.Sidebar)
}

func encodeSidebarPage(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.Sidebar = workspacecodec.Pointer(v.Sidebar, encodePageSidebar)
}

func decodeSidebarPage(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.Sidebar = workspacecodec.Pointer(v.Sidebar, decodePageSidebar)
}

func installMainSidebar(s *session, v *savedSession) {
	saved := v
	s.current().sideReading = s.current().sideReading.Restored(saved.SidePosition)
	s.current().sidebar = s.current().sidebar.WithFilterCollapsed(saved.FilterCollapsed)

	s.current().sidebar = s.current().sidebar.WithOrders(saved.GroupSort)
	s.current().sidebar = s.current().sidebar.WithMode(saved.SideMode)
	if s.current().sidebar.Mode() == "" && saved.RefsOnly {
		s.current().sidebar = s.current().sidebar.WithMode("仅引用")
	}
	s.current().sidebar = s.current().sidebar.WithMode(s.current().sidebar.Scope())
	s.current().sidebar = s.current().sidebar.WithCollapsed(saved.Collapsed)
}

func encodeMainSidebar(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.SidePosition = workspacecodec.EncodeListPosition(v.SidePosition)
	out.FilterCollapsed = maps.Clone(v.FilterCollapsed)
	out.GroupSort = workspacecodec.Map(v.GroupSort, encodeAppSidebarOrder)
	out.SideMode = v.SideMode
	out.RefsOnly = v.RefsOnly
	out.Collapsed = maps.Clone(v.Collapsed)
}

func decodeMainSidebar(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.SidePosition = workspacecodec.DecodeListPosition(v.SidePosition)
	out.FilterCollapsed = maps.Clone(v.FilterCollapsed)
	out.GroupSort = workspacecodec.Map(v.GroupSort, decodeAppSidebarOrder)
	out.SideMode = v.SideMode
	out.RefsOnly = v.RefsOnly
	out.Collapsed = maps.Clone(v.Collapsed)
}

func installSidebarControls(s *session, v *savedSession) {
	saved := v
	s.current().sidebar = s.current().sidebar.WithFilter(saved.SideFilter).WithSort(sidebar.KnownSort(saved.SideSort))
	s.current().sidebar = s.current().sidebar.WithCursor(saved.SideCursorKey)
}

func encodeSidebarControls(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.SideFilter = v.SideFilter
	out.SideSort = v.SideSort
	out.SideCursorKey = v.SideCursorKey
}

func decodeSidebarControls(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.SideFilter = v.SideFilter
	out.SideSort = v.SideSort
	out.SideCursorKey = v.SideCursorKey
}

func encodeAppSidebarOrder(v sidebar.Order) workspacesnapshot.AppSidebarOrder {
	var out workspacesnapshot.AppSidebarOrder
	out.Order = v.Order
	out.FoldersFirst = v.FoldersFirst
	out.StarredFirst = v.StarredFirst
	return out
}

func decodeAppSidebarOrder(v workspacesnapshot.AppSidebarOrder) sidebar.Order {
	var out sidebar.Order
	out.Order = v.Order
	out.FoldersFirst = v.FoldersFirst
	out.StarredFirst = v.StarredFirst
	return out
}

func encodePageSidebar(v savedSidebar) workspacesnapshot.AppPageSidebar {
	return workspacesnapshot.AppPageSidebar{Filter: v.Filter, Sort: v.Sort, Mode: v.Mode, Cursor: v.Cursor, Collapsed: maps.Clone(v.Collapsed), FilterCollapsed: maps.Clone(v.FilterCollapsed), GroupSort: workspacecodec.Map(v.GroupSort, encodeAppSidebarOrder), Position: workspacecodec.EncodeListPosition(v.Position)}
}

func decodePageSidebar(v workspacesnapshot.AppPageSidebar) savedSidebar {
	return savedSidebar{Filter: v.Filter, Sort: v.Sort, Mode: v.Mode, Cursor: v.Cursor, Collapsed: maps.Clone(v.Collapsed), FilterCollapsed: maps.Clone(v.FilterCollapsed), GroupSort: workspacecodec.Map(v.GroupSort, decodeAppSidebarOrder), Position: workspacecodec.DecodeListPosition(v.Position)}
}

func captureWaitingSidebar(p *page, v *savedPage) {
	v.Sidebar = capturePageSidebar(p)
}
