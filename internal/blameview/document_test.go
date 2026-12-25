package blameview

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestDocumentAndSnapshotDoNotShareWritableContainers(t *testing.T) {
	rows := []Row{{Line: 1, OID: "original", Tokens: []editor.Token{{End: 3}}}}
	document := NewDocument(DocumentValues{ID: "document", Path: "a.go"}, rows)
	rows[0].Tokens[0].End = 99
	row, ok := document.Row(0)
	if !ok || row.Tokens[0].End != 3 {
		t.Fatal("constructor retained native token container")
	}
	row.Tokens[0].End = 88
	again, _ := document.Row(0)
	if again.Tokens[0].End != 3 {
		t.Fatal("row getter leaked native token container")
	}
	reading := Reading{Order: []string{"commit"}, Widths: []ColumnWidth{{ID: "commit", Width: 90}}}
	menus := []PersonMenu{{Key: "person", Items: []MenuItem{{Children: []MenuItem{{Key: "original"}}}}}}
	frame := New(Values{}, Options{}, document, reading, nil, menus)
	reading.Order[0] = "injected"
	menus[0].Items[0].Children[0].Key = "injected"
	copy := frame.Reading()
	copy.Widths[0].Width = 999
	menu := frame.Menu("person")
	menu[0].Children[0].Key = "changed getter"
	if frame.Reading().Order[0] != "commit" || frame.Reading().Widths[0].Width != 90 || frame.Menu("person")[0].Children[0].Key != "original" {
		t.Fatal("snapshot leaks reading/menu containers")
	}
}

func TestADocumentIsRenamedWithoutItsRows(t *testing.T) {
	one := NewDocument(DocumentValues{ID: "one"}, []Row{{Line: 1, Text: "kept"}})
	two := one.WithValues(DocumentValues{ID: "two", Path: "b.go"})
	row, _ := two.Row(0)
	if two.Values() != (DocumentValues{ID: "two", Path: "b.go"}) || one.Values().ID != "one" || two.Len() != 1 || row.Text != "kept" {
		t.Fatal(one.Values(), two.Values(), row)
	}
}

func TestBlameCommitRunsRequireAdjacentNavigableLines(t *testing.T) {
	d := NewDocument(DocumentValues{}, []Row{
		{Line: 1, OID: "A", Navigable: true}, {Line: 2, OID: "A", Navigable: true}, {Line: 3, OID: "B", Navigable: true},
		{Line: 4, OID: "A", Navigable: true}, {Line: 6, OID: "A", Navigable: true}, {Line: 7, OID: "A"},
	})
	for i := 0; i < d.Len(); i++ {
		row, ok := d.Row(i)
		if !ok || row.Continued != (i == 1) {
			t.Fatal(i, row)
		}
	}
}
