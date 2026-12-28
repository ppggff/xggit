package sidebar

import (
	"maps"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeSidebarPage(v **Checkpoint, out *workspacesnapshot.AppSavedPage) {
	out.Sidebar = workspacecodec.Pointer(*v, encodePage)
}

func DecodeSidebarPage(v *workspacesnapshot.AppSavedPage, out **Checkpoint) {
	*out = workspacecodec.Pointer(v.Sidebar, decodePage)
}

func encodePage(v Checkpoint) workspacesnapshot.AppPageSidebar {
	return workspacesnapshot.AppPageSidebar{Filter: v.Filter, Sort: v.Sort, Mode: v.Mode, Cursor: v.Cursor, Collapsed: maps.Clone(v.Collapsed), FilterCollapsed: maps.Clone(v.FilterCollapsed), GroupSort: workspacecodec.Map(v.GroupSort, encodeOrder), Position: workspacecodec.EncodeListPosition(v.Position)}
}

func decodePage(v workspacesnapshot.AppPageSidebar) Checkpoint {
	return Checkpoint{Filter: v.Filter, Sort: v.Sort, Mode: v.Mode, Cursor: v.Cursor, Collapsed: maps.Clone(v.Collapsed), FilterCollapsed: maps.Clone(v.FilterCollapsed), GroupSort: workspacecodec.Map(v.GroupSort, decodeOrder), Position: workspacecodec.DecodeListPosition(v.Position)}
}

type Main struct {
	SidePosition               stdwidgets.ListPosition
	FilterCollapsed, Collapsed map[string]bool
	GroupSort                  map[string]Order
	SideMode                   string
	RefsOnly                   bool
}
type Controls struct{ SideFilter, SideSort, SideCursorKey string }

func EncodeMainSidebar(v Main, out *workspacesnapshot.AppSavedSession) {
	out.SidePosition = workspacecodec.EncodeListPosition(v.SidePosition)
	out.FilterCollapsed = maps.Clone(v.FilterCollapsed)
	out.GroupSort = workspacecodec.Map(v.GroupSort, encodeOrder)
	out.SideMode = v.SideMode
	out.RefsOnly = v.RefsOnly
	out.Collapsed = maps.Clone(v.Collapsed)
}

func DecodeMainSidebar(v *workspacesnapshot.AppSavedSession) (out Main) {
	out.SidePosition = workspacecodec.DecodeListPosition(v.SidePosition)
	out.FilterCollapsed = maps.Clone(v.FilterCollapsed)
	out.GroupSort = workspacecodec.Map(v.GroupSort, decodeOrder)
	out.SideMode = v.SideMode
	out.RefsOnly = v.RefsOnly
	out.Collapsed = maps.Clone(v.Collapsed)
	return out
}

func EncodeSidebarControls(v Controls, out *workspacesnapshot.AppSavedSession) {
	out.SideFilter = v.SideFilter
	out.SideSort = v.SideSort
	out.SideCursorKey = v.SideCursorKey
}

func DecodeSidebarControls(v *workspacesnapshot.AppSavedSession) (out Controls) {
	out.SideFilter = v.SideFilter
	out.SideSort = v.SideSort
	out.SideCursorKey = v.SideCursorKey
	return out
}

func encodeOrder(v Order) workspacesnapshot.AppSidebarOrder {
	var out workspacesnapshot.AppSidebarOrder
	out.Order = v.Order
	out.FoldersFirst = v.FoldersFirst
	out.StarredFirst = v.StarredFirst
	return out
}

func decodeOrder(v workspacesnapshot.AppSidebarOrder) Order {
	var out Order
	out.Order = v.Order
	out.FoldersFirst = v.FoldersFirst
	out.StarredFirst = v.StarredFirst
	return out
}

// RestoreMain also accepts the boolean predating named sidebar modes.
func (s State) RestoreMain(v Main) State {
	s = s.WithFilterCollapsed(v.FilterCollapsed).WithOrders(v.GroupSort).WithMode(v.SideMode)
	if s.Mode() == "" && v.RefsOnly {
		s = s.WithMode(References)
	}
	return s.WithMode(s.Scope()).WithCollapsed(v.Collapsed)
}
func (s State) RestoreControls(v Controls) State {
	return s.WithFilter(v.SideFilter).WithSort(KnownSort(v.SideSort)).WithCursor(v.SideCursorKey)
}

// LegacyPage expands a single session sidebar for the page saved before
// per-page settings existed. Installation applies the original defaults.
func (v Main) LegacyPage(c Controls) *Checkpoint {
	return &Checkpoint{Filter: c.SideFilter, Sort: c.SideSort, Mode: v.SideMode, Cursor: c.SideCursorKey, Position: v.SidePosition, Collapsed: v.Collapsed, FilterCollapsed: v.FilterCollapsed, GroupSort: v.GroupSort}
}
