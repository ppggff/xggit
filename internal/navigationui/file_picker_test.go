package navigationui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/navigationview"
)

func TestFilePickerReportsDraftSelectionAndIMEWithoutWritingProjection(t *testing.T) {
	runtime := New()
	value := navigationview.Values{FilePicker: navigationview.FilePicker{Open: true, Scene: "scene", Token: "original", TargetKey: "target", RevisionLifetime: "revision", QueryLifetime: "query", FocusQuery: true, FocusSerial: 1, Loaded: true, Selected: 0, Rows: []navigationview.FileRow{{Path: "源/a.go", Key: "one", Head: "源/", Tail: "a.go"}, {Path: "源/b.go", Key: "two", Head: "源/", Tail: "b.go"}}}}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		report := runtime.FilePicker(c, navigationview.New(value, nil, nil))
		actions = append(actions, report.Actions...)
	}, 900, 650)
	tt.Type("草稿")
	tt.Key(0, ui.KeyDown)
	input, selection := false, false
	for _, a := range actions {
		if a.Scene != "scene" || a.Token != "original" {
			t.Fatal("event lost frozen frame")
		}
		input = input || (a.Kind == navigationview.Input && a.Name == "query" && a.Value == "草稿")
		selection = selection || (a.Kind == navigationview.Select && a.Direction == "next")
	}
	if !input || !selection || value.FilePicker.Query != "" || value.FilePicker.Selected != 0 {
		t.Fatal("projection write or missing semantic report", actions)
	}
	actions = nil
	tt.Compose("中文", 2)
	tt.Key(0, ui.KeyDown)
	for _, a := range actions {
		if a.Kind == navigationview.Select {
			t.Fatal("IME arrow moved business selection")
		}
	}
	tt.Key(0, ui.KeyEnter)
	for _, a := range actions {
		if a.Kind == navigationview.Activate || a.Kind == navigationview.Load {
			t.Fatal("IME confirmation executed read", actions, runtime.filePicker.queryComposing, runtime.filePicker.submitRole)
		}
	}
	if _, ok := runtime.FilePickerReading("wrong"); ok {
		t.Fatal("wrong native scene exposed state")
	}
}

func TestFilePickerQuerySubmitDoesNotDependOnOldEmptyMatchProjection(t *testing.T) {
	runtime := New()
	value := navigationview.Values{FilePicker: navigationview.FilePicker{Open: true, Scene: "scene", Token: "old-empty", Loaded: true, Selected: -1, Query: "no match", QueryLifetime: "query", RevisionLifetime: "revision", FocusQuery: true, FocusSerial: 1}}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		report := runtime.FilePicker(c, navigationview.New(value, nil, nil))
		actions = append(actions, report.Actions...)
	}, 900, 650)
	tt.Command("selectAll")
	tt.Type("new match")
	tt.Key(0, ui.KeyEnter)
	activated := false
	for _, a := range actions {
		activated = activated || a.Kind == navigationview.Activate
	}
	if !activated {
		t.Fatal("frozen empty row swallowed query submit")
	}
}

func TestFilePickerReportsMatchLimitAndEmptyStates(t *testing.T) {
	for _, tc := range []struct {
		paths, matched int
		label          string
	}{
		{0, 0, "此版本没有文件"}, {75, 0, "没有匹配的文件路径"}, {75, 50, ""}, {75, 51, "仅显示前 50 项"},
	} {
		r := New()
		f := navigationview.FilePicker{Scene: "test", QueryLifetime: "query", RevisionLifetime: "revision", Open: true, Loaded: true, PathCount: tc.paths, Matched: tc.matched, Selected: -1}
		for i := 0; i < min(50, tc.matched); i++ {
			path := fmt.Sprintf("源/%03d.go", i)
			f.Rows = append(f.Rows, navigationview.FileRow{Path: path, Head: "源/", Tail: path[len("源/"):], Key: path})
		}
		tt := ui.NewTester(func(c *ui.Context) {
			r.FilePicker(c, navigationview.New(navigationview.Values{FilePicker: f}, nil, nil))
		}, 340, 500)
		tt.Frame()
		for _, label := range []string{"仅显示前 50 项", "没有匹配的文件路径", "此版本没有文件"} {
			if tt.HasText(label) != (label == tc.label) {
				t.Fatalf("paths=%d matched=%d label=%q", tc.paths, tc.matched, label)
			}
		}
		for _, label := range []string{"版本草稿", "路径 fuzzy 查询", "打开"} {
			rect, ok := tt.Find(label)
			if !ok || rect.W <= 0 || rect.H <= 0 || rect.X < 0 || rect.Y < 0 || rect.X+rect.W > 340.5 || rect.Y+rect.H > 500.5 {
				t.Fatalf("paths=%d matched=%d control %s outside narrow window: %+v", tc.paths, tc.matched, label, rect)
			}
		}
	}
}
