package navigationview

import "testing"

func TestNestedMenusCandidatesAndRowsAreDetached(t *testing.T) {
	value := Values{Sidebar: Sidebar{Rows: []SidebarRow{{Key: "original", Label: "label"}}, Errors: []string{"error"}, Sorts: []Choice{{ID: "sort"}}}, Navigator: Navigator{Rows: []Candidate{{Highlight: []int{1}, Menu: []MenuItem{{Key: "menu", Children: []MenuItem{{Key: "child"}}}}}}, Categories: []Choice{{ID: "all"}}}}
	snapshot := New(value, nil, nil)
	value.Sidebar.Rows[0].Key = "mutated"
	got := snapshot.Values()
	got.Sidebar.Rows[0].Label = "mutated"
	got.Sidebar.Errors[0] = "mutated"
	got.Sidebar.Sorts[0].ID = "mutated"
	got.Navigator.Rows[0].Highlight[0] = 99
	got.Navigator.Rows[0].Menu[0].Key = "mutated"
	value.Navigator.Rows[0].Menu[0].Children[0].Key = "mutated"
	got.Navigator.Categories[0].ID = "mutated"
	after := snapshot.Values()
	if after.Sidebar.Rows[0].Key != "original" || after.Sidebar.Rows[0].Label != "label" || after.Sidebar.Errors[0] != "error" || after.Sidebar.Sorts[0].ID != "sort" || after.Navigator.Rows[0].Highlight[0] != 1 || after.Navigator.Rows[0].Menu[0].Key != "menu" || after.Navigator.Rows[0].Menu[0].Children[0].Key != "child" || after.Navigator.Categories[0].ID != "all" {
		t.Fatal("navigation snapshot retained shared container")
	}
}

func TestSidebarRowsShareOnlyDetachedValues(t *testing.T) {
	input := Values{Sidebar: Sidebar{Scene: "scene", Token: "one", Rows: []SidebarRow{{Key: "row", Label: "stable"}}}, Navigator: Navigator{Query: "first"}}
	first := New(input, nil, nil)
	input.Sidebar.Rows[0].Label = "mutated"
	next := New(Values{Sidebar: Sidebar{Scene: "scene", Token: "two", Cursor: 8}, Style: Style{MenuDecorated: true}}, nil, map[string]string{"new": "value"})
	result := next.WithSidebarRows(first.SidebarRows())
	if &result.values.Sidebar.Rows[0] != &first.values.Sidebar.Rows[0] {
		t.Fatal("row storage copied")
	}
	visible := result.Values()
	if visible.Sidebar.Rows[0].Label != "stable" || visible.Sidebar.Cursor != 8 || visible.Sidebar.Token != "two" || visible.Navigator.Query != "" || !visible.Style.MenuDecorated || result.Text("new") != "value" {
		t.Fatal("inherited old frame metadata or mutable input")
	}
	visible.Sidebar.Rows[0].Label = "mutated"
	if first.SidebarRow(0).Label != "stable" || result.SidebarRow(0).Label != "stable" || next.Values().Sidebar.Rows != nil {
		t.Fatal("mutated a detached frame")
	}
}

// Snapshot consumers may change the returned sidebar metadata, a row or
// style without altering the current frame or borrowing the caller's slices.
func TestSidebarInfoAndRowOwnership(t *testing.T) {
	var row SidebarRow
	row.Key = "one"
	row.Markers[SidebarFavorite].Label = "bookmark"
	v := Values{Sidebar: Sidebar{Rows: []SidebarRow{row, {Key: "two"}}, Sorts: []Choice{{ID: "order"}}, Modes: []Choice{{ID: "mode"}}, Errors: []string{"problem"}, Scene: "scene"}, Style: Style{MenuDecorated: true}}
	f := New(v, nil, nil)
	v.Sidebar.Rows[0].Key = "changed"
	info, count := f.SidebarInfo()
	if count != 2 || info.Scene != "scene" || info.Rows != nil || f.SidebarRow(1).Key != "two" {
		t.Fatal("incomplete sidebar metadata or copied rows")
	}
	info.Sorts[0].ID = "changed"
	info.Modes[0].ID = "changed"
	info.Errors[0] = "changed"
	item := f.SidebarRow(0)
	item.Markers[SidebarFavorite].Label = "changed"
	style := f.Style()
	style.MenuDecorated = false
	after, _ := f.SidebarInfo()
	if after.Sorts[0].ID != "order" || after.Modes[0].ID != "mode" || after.Errors[0] != "problem" || f.SidebarRow(0) != row || !f.Style().MenuDecorated {
		t.Fatal("borrowed a writable value")
	}
	if full := f.Values(); len(full.Sidebar.Rows) != 2 || full.Sidebar.Rows[0] != row || full.Style == style || item == row {
		t.Fatal("full snapshot changed")
	}
	if empty, n := (Snapshot{}).SidebarInfo(); empty.Rows != nil || n != 0 {
		t.Fatal("unexpected empty metadata")
	}
}

func TestFilePickerMatchesAreDetached(t *testing.T) {
	value := Values{FilePicker: FilePicker{Rows: []FileRow{{Path: "源/路径", HeadMatches: []int{0}, TailMatches: []int{1}}}}}
	snapshot := New(value, nil, nil)
	value.FilePicker.Rows[0].HeadMatches[0] = 4
	first := snapshot.Values()
	first.FilePicker.Rows[0].TailMatches[0] = 9
	first.FilePicker.Rows[0].Path = "changed"
	after := snapshot.Values()
	if after.FilePicker.Rows[0].HeadMatches[0] != 0 || after.FilePicker.Rows[0].TailMatches[0] != 1 || after.FilePicker.Rows[0].Path != "源/路径" {
		t.Fatal("file picker shares mutable projection")
	}
}
