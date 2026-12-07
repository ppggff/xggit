package filetreeview

import "testing"

func TestFileTreeSnapshotDoesNotLeakWritableChildrenMenusOrColumns(t *testing.T) {
	values := Values{Expanded: []string{"src"}, Reading: Reading{ColumnOrder: []string{"name"}, ColumnWidths: []ColumnWidth{{ID: "name", Width: 240}}}, Arrange: []MenuItem{{Children: []MenuItem{{Key: "arrange"}}}}}
	nodes := []Node{{Key: "src", Folder: true, Children: []string{"src/a.go"}}, {Key: "empty", Folder: true}}
	snapshot := New(values, []string{"src", "empty"}, nodes, Style{}, nil, map[string]string{"label": "original"})
	reframed := snapshot.Reframe(Values{Expanded: []string{"other"}}, Style{}, nil, nil)
	if reframed.Values().Expanded[0] != "other" || reframed.Children("src")[0] != "src/a.go" {
		t.Fatal("reframing lost rows or pose")
	}
	values.Expanded[0] = "changed"
	nodes[0].Children[0] = "changed"
	meta := snapshot.Values()
	meta.Reading.ColumnWidths[0].Width = 999
	meta.Arrange[0].Children[0].Key = "changed"
	row, _ := snapshot.Node("src")
	row.Children[0] = "changed"
	children := snapshot.Children("src")
	children[0] = "changed"
	again, _ := snapshot.Node("src")
	if snapshot.Values().Expanded[0] != "src" || snapshot.Values().Reading.ColumnWidths[0].Width != 240 || snapshot.Values().Arrange[0].Children[0].Key != "arrange" || again.Children[0] != "src/a.go" || snapshot.Text("label") != "original" {
		t.Fatal("shared writable file tree projection")
	}
	if snapshot.Children("empty") == nil || snapshot.Children("file") != nil {
		t.Fatal("empty folder became an undelimited leaf")
	}
}
