package historyui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

func TestHistoryNativeSelectionIsOnlyARejectableFrozenCandidate(t *testing.T) {
	runtime := New()
	values := historyview.Values{Scene: "scene", Token: "original", TargetKey: "target", Projection: "rows", SelectionToken: "selection", Selected: []string{"one"}, Cursor: "one", Query: historyview.Field{Key: "query", Lifetime: "input", Label: "history query"}, Search: historyview.Control{Key: "search", Label: "search"}, Records: historyview.Control{Key: "records", Label: "records"}, Filters: historyview.Control{Key: "filters", Label: "filters"}}
	snapshot := historyview.New(values, []historyview.Row{{OID: "one", Key: "one", Subject: "first"}, {OID: "two", Key: "two", Subject: "second"}}, historyview.Style{}, nil, nil)
	var selections []historyview.Selection
	tt := ui.NewTester(func(c *ui.Context) {
		report := runtime.Render(c, snapshot, historycommand.Bind(func(s historyview.Selection) historycommand.SelectionResult {
			return historycommand.SelectionResult{Sequence: s.Sequence}
		}, nil, nil))
		if report.HasSelection {
			selections = append(selections, report.Selection)
		}
	}, 1000, 700)
	if err := tt.Click("second"); err != nil {
		t.Fatal(err)
	}
	if len(selections) == 0 {
		t.Fatal("actual table selection did not emit candidate")
	}
	selection := selections[len(selections)-1]
	if selection.Projection != "rows" || selection.Base != "selection" || selection.Cursor != "two" || values.Selected[0] != "one" || snapshot.Values().Selected[0] != "one" {
		t.Fatal("native candidate mutated business projection", selection)
	}
	tt.Frame()
	p := runtime.panes["scene"]
	if p.selectedRow != 0 || !p.selected.Has("one") || p.selected.Has("two") {
		t.Fatal("rejected native gesture not reset to projection")
	}
}
