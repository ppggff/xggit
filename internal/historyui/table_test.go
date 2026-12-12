package historyui

import (
	"github.com/egoist/mygo/ui"
	"reflect"
	"testing"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

func TestReleasedHistoryTableDropsRowsAndRejectsOldMenu(t *testing.T) {
	r := New()
	v := historyview.Values{Scene: "history", Token: "first", Projection: "initial", TargetKey: "table", Cursor: "one",
		Query:  historyview.Field{Key: "query", Lifetime: "input", Label: "query"},
		Search: historyview.Control{Key: "search"}, Records: historyview.Control{Key: "records"}, Filters: historyview.Control{Key: "filters"}}
	snapshot := func(id string) historyview.Snapshot {
		return historyview.New(v, []historyview.Row{{Key: id, OID: id, Subject: id}}, historyview.Style{}, nil, nil)
	}
	calls := 0
	port := historycommand.Bind(nil, func(historycommand.MenuRequest) historyview.MenuSnapshot {
		calls++
		return historyview.MenuSnapshot{}
	}, nil)
	id := "one"
	tt := ui.NewTester(func(c *ui.Context) { r.Render(c, snapshot(id), port) }, 960, 600)
	tt.Frame()
	p := r.panes[v.Scene]
	oldKey, oldMenu := p.list.Key, p.list.CellMenu
	if oldKey(0) != "one" {
		t.Fatal("initial row key")
	}
	// The toolkit can still hold callbacks while a replacement is mounted.
	v.Projection, v.Token, v.Cursor, id = "replacement", "second", "two", "two"
	tt.Frame()
	oldMenu(nil, 0, 0)
	if calls != 0 || oldKey(0) != "one" || p.list.Key(0) != "two" {
		t.Fatal("an old menu resolved against replacement rows", calls)
	}
	r.ReleaseScenes([]string{v.Scene})
	if p.frame.Count() != 1 {
		t.Fatal("released a live pane")
	}
	p.menuCommands, p.spacingCommands = port, port
	p.selected.Add("two")
	detachedMenu := p.list.CellMenu
	r.ReleaseScenes(nil)
	detachedMenu(nil, 0, 0)
	if calls != 0 || p.list.Key != nil || p.list.CellMenu != nil || p.frame.Count() != 0 || p.selected.Len() != 0 ||
		!reflect.ValueOf(p.commands).IsZero() || !reflect.ValueOf(p.menuCommands).IsZero() || !reflect.ValueOf(p.spacingCommands).IsZero() {
		t.Fatal("retired table still owns rows or a command port")
	}
	tt.Frame()
	if r.panes[v.Scene] == p || r.panes[v.Scene].frame.OID(0) != "two" {
		t.Fatal("remount reused the released table")
	}
}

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
