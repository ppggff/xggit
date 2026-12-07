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
