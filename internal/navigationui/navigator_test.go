package navigationui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/navigationview"
)

func TestNavigatorInputAndSelectionOnlyReportFrozenIntent(t *testing.T) {
	runtime := New()
	value := navigationview.Values{Navigator: navigationview.Navigator{Open: true, Scene: "scene", Token: "original", QueryLifetime: "input", Category: "all", Selected: 0, FocusSerial: 1, Rows: []navigationview.Candidate{{ID: "one", Title: "one", KindLabel: "命令"}, {ID: "two", Title: "two", KindLabel: "命令"}}}}
	var report Report
	tt := ui.NewTester(func(c *ui.Context) {
		previous := report.Actions
		report = runtime.Navigator(c, navigationview.New(value, nil, nil))
		report.Actions = append(previous, report.Actions...)
	}, 1000, 700)
	if err := tt.Click("快速跳转输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("candidate")
	tt.Key(0, ui.KeyDown)
	if value.Navigator.Query != "" || value.Navigator.Selected != 0 {
		t.Fatal("component mutated business projection")
	}
	input, selection := false, false
	for _, action := range report.Actions {
		if action.Scene != "scene" || action.Token != "original" {
			t.Fatal("intent lost original frame")
		}
		if action.Kind == navigationview.Input && action.Value == "candidate" {
			input = true
		}
		if action.Kind == navigationview.Select && action.Direction == "next" {
			selection = true
		}
	}
	if !input || !selection {
		t.Fatal("input/selection intent missing", report.Actions)
	}
	report.Actions = nil
	tt.Compose("中文", 2)
	tt.Key(0, ui.KeyEnter)
	for _, action := range report.Actions {
		if action.Kind == navigationview.Submit {
			t.Fatal("IME confirmation submitted business target")
		}
	}
}

func TestNavigationSpansPreserveUnicode(t *testing.T) {
	text := "修复提交列表颜色"
	combined := ""
	for _, span := range navigationSpans(text, []int{4, 5}, ui.RGB(0, 0, 0), ui.RGB(0, 0, 0)) {
		combined += span.Text
	}
	if combined != text {
		t.Fatal("highlight corrupted unicode")
	}
}
