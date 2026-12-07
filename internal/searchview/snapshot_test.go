package searchview

import "testing"

func TestDetachedResultAndNestedMenuProjections(t *testing.T) {
	rows := []Row{{Path: "a.go", Line: 1, Text: "target", Ranges: []TextRange{{Start: 0, End: 6}}}}
	document := NewDocument(DocumentValues{ID: "original"}, rows)
	rows[0].Path = "mutated"
	rows[0].Ranges[0].End = 1
	row, _ := document.Row(0)
	if row.Path != "a.go" || row.Ranges[0].End != 6 {
		t.Fatal("shared constructor data")
	}
	row.Ranges[0].End = 2
	again, _ := document.Row(0)
	if again.Ranges[0].End != 6 {
		t.Fatal("shared getter range")
	}
	menu := []MenuItem{{Label: "parent", Children: []MenuItem{{Key: "original"}}}}
	reading := Reading{Order: []string{"path"}, Widths: []ColumnWidth{{ID: "path", Width: 350}}}
	selected := []int{0}
	frame := New(Values{}, Style{}, document, reading, selected, []Row{again}, nil, menu, nil, nil)
	menu[0].Children[0].Key = "mutated"
	selected[0] = 99
	reading.Order[0] = "mutated"
	reading.Widths[0].Width = 1
	if frame.Selected()[0] != 0 || frame.Menu()[0].Children[0].Key != "original" || frame.Reading().Order[0] != "path" || frame.Reading().Widths[0].Width != 350 {
		t.Fatal("projection leaked mutable constructor state")
	}
	context := frame.Context()
	context[0].Ranges[0].End = 1
	items := frame.Menu()
	items[0].Children[0].Key = "mutated"
	if frame.Context()[0].Ranges[0].End != 6 || frame.Menu()[0].Children[0].Key != "original" {
		t.Fatal("getter leaked mutable containers")
	}
	snapshot := NewMenu("scope", menu, "")
	menu[0].Children[0].Key = "later"
	if snapshot.Items()[0].Children[0].Key == "later" {
		t.Fatal("menu scope shares mutable items")
	}
}
