package filetreeui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/filetreecommand"
	"xggit/internal/filetreeview"
	"xggit/internal/viewui"
)

func TestFileTreeNativeExpansionAndFileCursorOnlyReportSemanticCandidates(t *testing.T) {
	runtime := New()
	values := filetreeview.Values{Scene: "scene", Token: "v1", TargetKey: "tree", SelectionToken: "selection", Input: filetreeview.Field{Key: "input", Lifetime: "life", Label: "文件过滤"}}
	nodes := []filetreeview.Node{{Key: "src", Label: "src", Folder: true, Icon: "folder", Children: []string{"src/a.go"}}, {Key: "src/a.go", Label: "a.go", Icon: "file"}}
	snapshot := filetreeview.New(values, []string{"src"}, nodes, filetreeview.Style{}, nil, nil)
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		report := runtime.Render(c, snapshot, filetreecommand.Client{})
		actions = append(actions, report.Actions...)
	}, 400, 500)
	if err := tt.Click("src"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	var expansion *Action
	for i := range actions {
		if actions[i].Kind == filetreeview.Expand {
			expansion = &actions[i]
		}
	}
	if expansion == nil || len(expansion.Changes) != 1 || expansion.Changes[0].Target != "src" || !expansion.Changes[0].Expanded || len(snapshot.Values().Expanded) != 0 {
		t.Fatal("native expansion wrote model or lost original semantic target", actions)
	}
	runtime.Outcome("scene", false)
	tt.Frame()
	if runtime.panes["scene"].tree.Open.Has("src") {
		t.Fatal("rejected component expansion was not reset")
	}
	values.Expanded = []string{"src"}
	values.Token = "v2"
	values.Reading.Rows = "expanded"
	snapshot = filetreeview.New(values, []string{"src"}, nodes, filetreeview.Style{}, nil, nil)
	tt.Frame()
	if err := tt.Click("a.go"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, action := range actions {
		found = found || action.Kind == filetreeview.SelectFile && action.Target == "src/a.go" && action.Token == "v2" && action.Scene == "scene"
	}
	if !found || snapshot.Values().CurrentPath != "" {
		t.Fatal("native cursor substituted for business file selection", actions)
	}
}

func TestFileNameFillsAvailableWidthWithoutOverwritingSavedColumn(t *testing.T) {
	for _, treeMode := range []bool{false, true} {
		for _, width := range []float32{280, 500} {
			runtime := New()
			label := "a_very_long_repository_snapshot_filename.go"
			values := filetreeview.Values{Scene: "width", Token: "v1", TreeMode: treeMode, Input: filetreeview.Field{Key: "input", Lifetime: "life", Label: "filter"}, Reading: filetreeview.Reading{ColumnWidths: []filetreeview.ColumnWidth{{ID: "name", Width: 90}}}}
			snapshot := filetreeview.New(values, []string{"file"}, []filetreeview.Node{{Key: "file", Label: label}}, filetreeview.Style{}, nil, nil)
			var report Report
			tt := ui.NewTester(func(c *ui.Context) { report = runtime.Render(c, snapshot, filetreecommand.Client{}) }, int(width), 400)
			tt.Frame()
			compact, ok := tt.Find(label)
			if !ok {
				t.Fatal("missing filename")
			}
			runtime.panes["width"].showColumns = true
			tt.Frame()
			editing, ok := tt.Find(label)
			if !ok {
				t.Fatal("missing editable filename")
			}
			if compact.W <= editing.W+50 {
				t.Fatalf("filename did not gain width compact=%v editing=%v", compact, editing)
			}
			if report.HasColumns || runtime.panes["width"].tree.List.Columns.Widths["name"] != 90 {
				t.Fatal("render overwrote column preference")
			}
		}
	}
}

func TestInlineFileStatsKeepNamesFlexibleInBothModes(t *testing.T) {
	for _, treeMode := range []bool{false, true} {
		for _, width := range []int{240, 400, 720} {
			runtime := New()
			values := filetreeview.Values{Scene: "stats", Token: "v1", AddedWidest: "+12345", DeletedWidest: "−6789", TreeMode: treeMode, Input: filetreeview.Field{Key: "input", Lifetime: "life", Label: "filter"}}
			nodes := []filetreeview.Node{
				{Key: "small", Label: "small_long_filename.go", Status: "M", Stats: filetreeview.Stats{Known: true, Added: 2}},
				{Key: "large", Label: "large_long_filename.go", Status: "M", Stats: filetreeview.Stats{Known: true, Added: 12345, Deleted: 6789}},
				{Key: "unknown", Label: "unknown.go", Status: "M"},
				{Key: "binary", Label: "binary.png", Status: "M", Stats: filetreeview.Stats{Known: true, Binary: true}},
				{Key: "plain", Label: "unchanged.go"},
			}
			frame := filetreeview.New(values, []string{"small", "large", "unknown", "binary", "plain"}, nodes, filetreeview.Style{}, nil, nil)
			tt := ui.NewTester(func(c *ui.Context) { runtime.Render(c, frame, filetreecommand.Client{}) }, width, 400)
			tt.Frame()
			name, _ := tt.Find("small_long_filename.go")
			bigger, _ := tt.Find("large_long_filename.go")
			plus, ok := tt.Find("+2")
			if !ok {
				t.Fatal("stats hidden", treeMode, width, tt.Texts())
			}
			minus, ok := tt.Find("−6789")
			if !ok {
				t.Fatal("deletions hidden")
			}
			if name.X+name.W > plus.X || bigger.X+bigger.W > minus.X || name.W != bigger.W || name.W <= 40 {
				t.Fatal("stats overlap or names end apart", treeMode, width, name, bigger, plus, minus)
			}
			largest, _ := tt.Find("+12345")
			if d := plus.X + plus.W - largest.X - largest.W; d < -.5 || d > .5 || minus.X < largest.X+largest.W {
				t.Fatal("additions and deletions do not keep their columns", plus, largest, minus)
			}
			if _, ok := tt.Find("—"); !ok {
				t.Fatal("unknown shown as zero")
			}
			if _, ok := tt.Find("二进制"); !ok {
				t.Fatal("binary missing")
			}
		}
	}
}

func TestNarrowFileStatsPreserveNameAndColumnEditorSkipsUnchanged(t *testing.T) {
	runtime := New()
	values := filetreeview.Values{Scene: "narrow", Token: "v", AddedWidest: "+123456789", DeletedWidest: "−987654321", Input: filetreeview.Field{Key: "input", Lifetime: "life"}}
	nodes := []filetreeview.Node{{Key: "changed", Label: "long_name.go", Status: "M", Stats: filetreeview.Stats{Known: true, Added: 123456789, Deleted: 987654321}}, {Key: "plain", Label: "unchanged.go"}}
	frame := filetreeview.New(values, []string{"changed", "plain"}, nodes, filetreeview.Style{}, nil, nil)
	tt := ui.NewTester(func(c *ui.Context) { runtime.Render(c, frame, filetreecommand.Client{}) }, 100, 300)
	tt.Frame()
	tt.Frame()
	name, _ := tt.Find("long_name.go")
	mark, ok := tt.Find("±")
	if !ok || name.W < 20 || name.X+name.W > mark.X {
		t.Fatal("narrow counts consumed name", name, mark)
	}
	runtime.panes["narrow"].showColumns = true
	tt.Frame()
	if _, ok := tt.Find("—"); ok {
		t.Fatal("unchanged file displayed unknown statistics")
	}
}

func TestFileTreeDisclosureHitArea(t *testing.T) {
	for _, pos := range []struct {
		name string
		x, y float32
	}{
		{"arrow", -29, 0}, {"folder", -11, 0}, {"left", -34, 0}, {"right", -2, 0},
		{"top", -28, -1}, {"bottom", -12, 1},
	} {
		t.Run(pos.name, func(t *testing.T) {
			runtime := New()
			values := filetreeview.Values{Scene: "hit", Token: "v1", TargetKey: "tree", Input: filetreeview.Field{Key: "input", Lifetime: "life", Label: "filter"}}
			nodes := []filetreeview.Node{{Key: "src", Label: "src", Folder: true, Icon: "folder", Children: []string{"src/a.go"}}, {Key: "src/a.go", Label: "a.go"}, {Key: "other", Label: "other", Status: "M"}}
			frame := filetreeview.New(values, []string{"src", "other"}, nodes, filetreeview.Style{FontSize: 13}, nil, nil)
			var actions []Action
			tt := ui.NewTester(func(c *ui.Context) {
				report := runtime.Render(c, frame, filetreecommand.Client{})
				actions = append(actions, report.Actions...)
				for _, a := range report.Actions {
					if a.Kind == filetreeview.Expand {
						runtime.Outcome("hit", true)
						values.Expanded = []string{"src"}
						values.Token, values.Reading.Rows = "v2", "expanded"
						frame = filetreeview.New(values, []string{"src", "other"}, nodes, filetreeview.Style{FontSize: 13}, nil, nil)
					}
				}
			}, 300, 300)
			tt.Frame()
			r, ok := tt.Find("src")
			leaf, ok2 := tt.Find("other")
			if !ok || !ok2 || r.X != leaf.X {
				t.Fatalf("misaligned %v %v", r, leaf)
			}
			tt.ClickAt(r.X+pos.x, r.Y+r.H/2+pos.y*((leaf.Y-r.Y)/2-2))
			tt.Frame()
			expanded, ok := tt.Find("src")
			child, childOK := tt.Find("a.go")
			if !ok || !childOK || expanded.X != r.X || expanded.Y != r.Y || child.X != r.X+viewui.TreeStep {
				t.Fatalf("disclosure alignment changed: closed=%v open=%v child=%v", r, expanded, child)
			}
			count := 0
			for _, a := range actions {
				if a.Kind == filetreeview.SelectFile {
					t.Fatal("unexpected selection", a)
				}
				if a.Kind == filetreeview.Expand {
					count++
					if len(a.Changes) != 1 || !a.Changes[0].Expanded || a.Changes[0].Target != "src" {
						t.Fatal(a)
					}
				}
			}
			if count != 1 {
				t.Fatalf("got %d expansions for %v, next %v, actions %v", count, r, leaf, actions)
			}
		})
	}
}
