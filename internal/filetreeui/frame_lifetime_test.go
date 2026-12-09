package filetreeui

import (
	"fmt"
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

func TestFileTreeReplacementKeepsFocusAndInstallsFirstPaintPosition(t *testing.T) {
	values := filetreeview.Values{Scene: "page", TargetKey: "first", CurrentPath: "file-0", SelectionToken: "file-0"}
	values.Input = filetreeview.Field{Key: "filter", Lifetime: "page"}
	values.Reading.Rows = "first"
	var paths []string
	var nodes []filetreeview.Node
	for i := range 100 {
		path := fmt.Sprintf("file-%d", i)
		paths = append(paths, path)
		nodes = append(nodes, filetreeview.Node{Key: path, Label: path})
	}
	frame := filetreeview.New(values, paths, nodes, filetreeview.Style{}, nil, nil)
	r := New()
	type painted struct {
		cursor, anchor string
	}
	var paints []painted
	focus := true
	var focused bool
	tt := ui.NewTester(func(c *ui.Context) {
		r.Render(c, frame, filetreecommand.Client{})
		if focus {
			r.Focus(c, values.Scene)
		}
		focused = r.Focused(c, values.Scene)
		c.Root().DrawOver(func(*ui.Painter, ui.Rect) {
			report, _ := r.Reading(values.Scene)
			paints = append(paints, painted{report.Cursor, report.Reading.Anchor})
		})
	}, 380, 220)
	focus = false
	tt.Frame()
	if !focused {
		t.Fatal("fixture file list has no focus")
	}
	values.TargetKey, values.CurrentPath, values.SelectionToken = "second", "file-24", "file-24"
	values.Reading.Rows, values.Reading.Anchor = "second", "file-24"
	values.Reading.Version, values.Reading.RevealSerial, values.Reading.Installed = 1, 1, true
	frame = filetreeview.New(values, paths[10:], nodes[10:], filetreeview.Style{}, nil, nil)
	paints = nil
	tt.Frame()
	want := painted{cursor: "file-24", anchor: "file-24"}
	if !focused || len(paints) == 0 {
		t.Fatal("replacement lost the mounted and focused outline")
	}
	for _, paint := range paints {
		if paint != want {
			t.Fatalf("replacement painted transitional selection or scroll: %+v; want %+v", paint, want)
		}
	}
}
