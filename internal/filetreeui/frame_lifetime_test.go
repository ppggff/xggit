package filetreeui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/filetreecommand"
	"xggit/internal/filetreeview"
)

func TestFileTreeFrameLifetime(t *testing.T) {
	snapshot := func(scene, file string) filetreeview.Snapshot {
		values := filetreeview.Values{
			Scene: scene, TargetKey: "tree", Expanded: []string{"dir"},
			Reading: filetreeview.Reading{Rows: scene, Version: 1},
			Input:   filetreeview.Field{Key: "filter", Lifetime: scene},
		}
		nodes := []filetreeview.Node{
			{Key: "dir", Label: "dir", Folder: true, Children: []string{file}},
			{Key: file, Label: file},
		}
		return filetreeview.New(values, []string{"dir"}, nodes, filetreeview.Style{}, nil, nil)
	}
	r := New()
	frame := snapshot("old", "old-file.go")
	tt := ui.NewTester(func(c *ui.Context) {
		r.Render(c, frame, filetreecommand.Client{})
	}, 400, 300)
	old := r.panes["old"]
	if _, ok := tt.Access("old-file.go"); !ok {
		t.Fatal("expanded file is missing from the first accessibility frame")
	}
	frame = snapshot("next", "next-file.go")
	r.ReleaseScenes([]string{"next"})
	if _, exists := r.Reading("old"); exists {
		t.Fatal("released scene still owns the current reading")
	}
	// The mounted outline and the last published accessibility frame are
	// still observable until Render installs the replacement.
	if old.tree.Rows() != 2 || old.tree.Item(1) != "old-file.go" {
		t.Fatal("release reset the still-mounted outline")
	}
	if _, ok := tt.Access("old-file.go"); !ok {
		t.Fatal("released scene lost its retained accessibility frame")
	}
	tt.Frame()
	if _, ok := tt.Access("next-file.go"); !ok {
		t.Fatal("new frame lost the expanded file")
	}
	if _, ok := tt.Access("old-file.go"); ok {
		t.Fatal("new accessibility frame retained obsolete rows")
	}
}
