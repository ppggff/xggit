package sidebar

import (
	"testing"
	"xggit/internal/workspacesnapshot"
)

func TestSessionSidebarMigrationAndCopies(t *testing.T) {
	v := Main{RefsOnly: true, FilterCollapsed: map[string]bool{"f": true}, Collapsed: map[string]bool{"g": true}}
	s := State{}.RestoreMain(v).RestoreControls(Controls{SideFilter: "typed", SideSort: "unknown", SideCursorKey: "k"})
	v.Collapsed["g"] = false
	v.FilterCollapsed["f"] = false
	if s.Mode() != References || s.Filter() != "typed" || s.Sort() != KnownSort("unknown") || s.Cursor() != "k" || !s.Collapsed()["g"] || !s.FilterCollapsed()["f"] {
		t.Fatal(s)
	}
	if s.RestoreMain(Main{SideMode: Selected, RefsOnly: true}).Mode() != Selected || s.RestoreMain(Main{SideMode: "bad"}).Mode() != All {
		t.Fatal("invalid or current mode")
	}
	c := &Checkpoint{Cursor: "c", Collapsed: map[string]bool{"x": true}}
	var wire workspacesnapshot.AppSavedPage
	EncodeSidebarPage(&c, &wire)
	c.Collapsed["x"] = false
	DecodeSidebarPage(&wire, &c)
	wire.Sidebar.Collapsed["x"] = false
	if !c.Collapsed["x"] {
		t.Fatal("borrowed sidebar")
	}
	wire.Sidebar = nil
	DecodeSidebarPage(&wire, &c)
	if c != nil {
		t.Fatal("invented sidebar")
	}
}
