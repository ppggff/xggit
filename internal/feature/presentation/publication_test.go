package presentation

import (
	"testing"
	"xggit/internal/feature"
	"xggit/internal/preferences"
)

func TestDisplayRecheckAndNoop(t *testing.T) {
	target := feature.PresentationSummary{Path: "a", Revision: "v1"}
	p := Policy{Input: true, ClearsReference: true, Checkpoint: true}
	after := target
	after.Revision = "v2"
	if _, err := p.Publication(target, target, after, true, nil); err == nil {
		t.Fatal("different revision")
	}
	after = target
	after.Path = "b"
	if _, err := p.Publication(target, target, after, true, nil); err == nil {
		t.Fatal("different file")
	}
	reference := func() bool { return true }
	if v, err := p.Publication(target, target, target, true, reference); err != nil || v != (Publication{CancelLocate: true}) {
		t.Fatal(v, err)
	}
	after = target
	after.Kind = "filter-focus"
	v, err := p.Publication(target, target, after, true, reference)
	if err != nil || !v.Store || !v.CancelLocate || v.Effect != "reading.navigation.requested" {
		t.Fatal(v, err)
	}
	if v, err = (Policy{}).Publication(target, target, after, false, nil); err != nil || v.Store || v.Effect != "reading.presentation.applied" {
		t.Fatal(v, err)
	}
}

func TestDisplayPlanPanelAvailability(t *testing.T) {
	visible := true
	state := PanelState{Ready: true, Details: true, History: true, Reading: true, Explicit: true, Focused: true}
	for _, name := range []string{"details", "files", "conditions", "filters", "search-records", "commit-info"} {
		r := PanelRequest{Panel: name, Visible: &visible}
		before, after, err := r.PlanPanel(state, nil)
		if err != nil || before.Visible || !after.Visible || before.Field != name || name == "details" && after.Focused {
			t.Fatal(name, before, after, err)
		}
		if name != "files" {
			if _, _, err := r.PlanPanel(PanelState{Ready: true}, nil); err == nil {
				t.Fatal("unavailable panel", name)
			}
		}
	}
	side := PanelRequest{Panel: "sidebar", Visible: &visible}
	if b, a, h := side.SidebarChange(true); !side.Sidebar() || b.Visible || !a.Visible || h {
		t.Fatal(b, a, h)
	}
	if _, _, err := side.PlanPanel(PanelState{}, nil); err == nil {
		t.Fatal("missing page")
	}
	called := false
	_, _, err := (PanelRequest{Panel: "comparison-history"}).PlanPanel(state, func(b feature.PresentationSummary) (feature.PresentationSummary, feature.PresentationSummary, error) {
		called = true
		return b, b, nil
	})
	if err != nil || !called {
		t.Fatal(err)
	}
}

func TestDisplayResizeDoesNotMaterializeOtherSplits(t *testing.T) {
	for _, tc := range []struct {
		panel, raw string
		want       PaneSizes
	}{
		{"diff-sides", "75", PaneSizes{DiffSplit: 75}}, {"search-results", "28", PaneSizes{PaneSplit: 28}},
		{"commit-info", "180", PaneSizes{CommitInfoHeight: 180}}, {"sidebar", "140", PaneSizes{Sidebar: 140}},
		{"history", "300", PaneSizes{History: 300}}, {"files", "120", PaneSizes{Files: 120}},
	} {
		var v PaneSizes
		r := ResizeRequest{Panel: tc.panel, Value: tc.raw}
		before, after, err := r.Resize(&v, Parts{Commit: true, Diff: true, Search: true})
		if err != nil || v != tc.want || before.Size != (PaneSizes{}).Size(tc.panel) || after.Size != tc.want.Size(tc.panel) {
			t.Fatal(tc, before, after, v, err)
		}
		r.Value = "0"
		if _, _, err := r.Resize(&v, Parts{}); err == nil || v != tc.want {
			t.Fatal("invalid size applied", tc)
		}
	}
}

func TestDisplayEditorPreservesSourceOverride(t *testing.T) {
	no := false
	v := preferences.Values{SourceWrap: &no, TabSize: 4}
	r := EditorRequest{Scope: "defaults", TabWidth: "6"}
	b, a, err := r.PlanEditor(&v, true, nil)
	if err != nil || !r.Defaults() || v.SourceWrap != &no || b.TabWidth != 4 || a.TabWidth != 6 {
		t.Fatal(v, err)
	}
	r = EditorRequest{Scope: "page", Wrap: &no, WrapEditor: "diff"}
	if _, _, err = r.PlanEditor(&v, true, nil); err == nil {
		t.Fatal("unavailable override")
	}
	b, a, err = r.PlanEditor(&v, false, func() Editor { return Editor{Layout: 1, Wrap: true, SourceWrap: true} })
	if err != nil || !b.Wrap || a.Wrap || !a.SourceWrap || v.SourceWrap == nil || !*v.SourceWrap || v.TabSize != 6 || v.Layout != 1 {
		t.Fatal(v, err)
	}
}
