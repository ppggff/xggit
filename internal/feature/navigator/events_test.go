package navigator

import (
	"testing"
	"xggit/internal/navigationview"
)

func TestNavigatorReportSelectionAndInputChooseDifferentRowSets(t *testing.T) {
	n := panel{row: 1, results: []Match[int, int]{{Item: item{ID: "new0"}}, {Item: item{ID: "new1"}}}}
	frame := &navigationview.Navigator{Selected: 0, Rows: []navigationview.Candidate{{ID: "old0"}, {ID: "old1"}}}
	offered := map[string]item{"old0": {ID: "first"}, "old1": {ID: "second"}}
	var seq ReportSequence
	check := func(want string) {
		t.Helper()
		got, ok := n.ResolveSubmit(seq, frame, offered, item{}, false)
		if got.ID != want || ok != (want != "") {
			t.Fatal(got, ok, want)
		}
	}
	check("first")
	step, e := seq.Interpret(Event{Kind: navigationview.Select, Target: "second", Source: "palette"}, "t", "second")
	if e != nil || !step.Skip {
		t.Fatal(step, e)
	}
	check("second")
	step, e = seq.Interpret(Event{Kind: navigationview.Select, Direction: "next", Source: "button"}, "t", "first")
	if e != nil || !step.Continue || step.ID != "navigation.select" || step.Input.Direction != "next" || step.Input.ProjectionToken != "t" {
		t.Fatal(step, e)
	}
	step, e = seq.Interpret(Event{Kind: navigationview.Input, Value: "new", Source: "internal"}, "t2", "")
	if e != nil || !step.Continue || step.ID != "navigation.input" || *step.Input.Query != "new" || step.Input.ProjectionToken != "t2" {
		t.Fatal(step, e)
	}
	check("new1")
	n.row = -1
	check("")
	if got, ok := n.ResolveSubmit(seq, frame, offered, item{ID: "direct"}, true); !ok || got.ID != "direct" {
		t.Fatal(got, ok)
	}
	if _, err := seq.Interpret(Event{Kind: navigationview.Close, Source: "unknown"}, "", ""); err == nil {
		t.Fatal("source")
	}
	if _, err := seq.Interpret(Event{Source: "menu", Kind: 255}, "", ""); err == nil {
		t.Fatal("intent")
	}
	for _, kind := range []navigationview.ActionKind{navigationview.Category, navigationview.Activate, navigationview.Submit, navigationview.Close, navigationview.MenuAction} {
		step, e := seq.Interpret(Event{Kind: kind, Source: "shortcut", Value: "branch"}, "current", "")
		if e != nil || step.Continue || step.Activate != (kind == navigationview.Submit || kind == navigationview.Activate) || step.UsesMenu != (kind == navigationview.MenuAction) || kind == navigationview.Close && step.Input.Panel != "navigator" || kind == navigationview.Category && step.Input.Category != "branch" {
			t.Fatal(step, e)
		}
	}
}
