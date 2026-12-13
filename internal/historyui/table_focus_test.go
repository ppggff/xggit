package historyui

import (
	"fmt"
	"runtime"
	"testing"
	"weak"

	"github.com/egoist/mygo/ui"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

func TestRetiredHistoryPanesReleasedWithWindowOpen(t *testing.T) {
	r := New()
	v := historyview.Values{Scene: "sample", Token: "t", Projection: "p", TargetKey: "table", Cursor: "one",
		Query:  historyview.Field{Key: "query", Lifetime: "input", Label: "query"},
		Search: historyview.Control{Key: "search"}, Records: historyview.Control{Key: "records"}, Filters: historyview.Control{Key: "filters"}}
	var refs []weak.Pointer[pane]
	draw := true
	tt := ui.NewTester(func(c *ui.Context) {
		if !draw {
			ui.Text(c, "empty")
			return
		}
		snap := historyview.New(v, []historyview.Row{{Key: "one", OID: "one", Subject: "one"}}, historyview.Style{}, nil, nil)
		r.Render(c, snap, historycommand.Client{})
	}, 960, 600)
	for i := range 32 {
		v.Scene = fmt.Sprintf("scene-%d", i)
		r.ReleaseScenes([]string{v.Scene})
		tt.Frame()
		refs = append(refs, weak.Make(r.panes[v.Scene]))
	}
	draw = false
	r.ReleaseScenes(nil)
	// Let committed controls and their input callbacks leave the tester.
	for range 10 {
		tt.Frame()
	}
	runtime.GC()
	runtime.GC()
	n := 0
	for _, ref := range refs {
		if ref.Value() != nil {
			n++
		}
	}
	if n != 0 {
		t.Fatalf("window retained %d out of %d removed panes", n, len(refs))
	}
	runtime.KeepAlive(tt)
	runtime.KeepAlive(r)
}

func TestHistoryFocusFollowsCurrentTableOnly(t *testing.T) {
	r := New()
	v := historyview.Values{Scene: "A", Token: "t", Projection: "p", SelectionToken: "selection", Selected: []string{"one"}, TargetKey: "table", Cursor: "one",
		Query:  historyview.Field{Key: "query", Lifetime: "input", Label: "query"},
		Search: historyview.Control{Key: "search"}, Records: historyview.Control{Key: "records"}, Filters: historyview.Control{Key: "filters"}}
	var focused, activate bool
	var choices []historyview.Selection
	tt := ui.NewTester(func(c *ui.Context) {
		rows := []historyview.Row{{Key: "one", OID: "one", Subject: "first"}, {Key: "two", OID: "two", Subject: "second"}}
		snap := historyview.New(v, rows, historyview.Style{}, nil, map[string]string{"历史列表": "history"})
		r.ReleaseScenes([]string{v.Scene})
		report := r.Render(c, snap, historycommand.Bind(func(s historyview.Selection) historycommand.SelectionResult {
			return historycommand.SelectionResult{Sequence: s.Sequence}
		}, nil, nil))
		if activate {
			activate = false
			r.Focus(c, v.Scene)
		}
		if report.HasSelection {
			choices = append(choices, report.Selection)
		}
		focused = r.FocusWithin(c, v.Scene)
	}, 960, 600)
	check := func(want bool, stage string) {
		t.Helper()
		tt.Frame()
		tt.Frame()
		if focused != want {
			t.Fatalf("%s table focus=%v want=%v", stage, focused, want)
		}
	}
	activate = true
	check(true, "first mount")
	v.Token, v.TargetKey, v.Projection = "new", "replacement", "updated"
	check(true, "new target in same scene")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if len(choices) == 0 || choices[len(choices)-1].Cursor != "two" || choices[len(choices)-1].Projection != "updated" {
		t.Fatal("key did not use the current projection", choices)
	}
	if err := tt.Click("query"); err != nil {
		t.Fatal(err)
	}
	v.TargetKey = "read-again"
	check(false, "input focused")
	if !tt.Focused("query") {
		t.Fatal("lost focus in the query")
	}
	activate = true
	check(true, "requested table focus")
	v.Scene = "B"
	check(false, "another scene")
	v.Scene = "A"
	// Reconstructing the same exact widget ID lets the toolkit restore
	// its own focus. Real tab activations use a fresh scene identity.
	check(true, "same widget identity")
	v.Scene = "A-reopened"
	check(false, "new lifetime for original page")
}
