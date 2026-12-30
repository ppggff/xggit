package history

import (
	"testing"
	"xggit/internal/gitread"
)

func TestVisitOnlySuppliesAppliedWindow(t *testing.T) {
	current := Saved{ReferenceMode: "selected", Included: map[string]bool{"main": true},
		SearchText: "unsubmitted", Folds: map[string]bool{mid: true}}
	archived := Saved{Query: gitread.Query{Text: "shown", Skip: 4}, Selected: []string{side},
		TopCommit: mid, LoadedCount: 20, AppliedFilter: &Filter{ReferenceMode: "all"},
		ReferenceMode: "all", SearchText: "old", Folds: map[string]bool{tip: true}}
	back := current.AtVisit(archived.Visit())
	if back.Query.Text != "shown" || back.Query.Skip != 4 || len(back.Selected) != 1 || back.Selected[0] != side ||
		back.TopCommit != mid || back.LoadedCount != 20 || back.AppliedFilter.ReferenceMode != "all" {
		t.Fatal("visit lost its applied traversal", back)
	}
	if back.SearchText != "unsubmitted" || back.ReferenceMode != "selected" || !back.Included["main"] || !back.Folds[mid] || back.Folds[tip] ||
		current.Query.Text != "" || archived.SearchText != "old" {
		t.Fatal("visit replaced page controls or mutated an input", back)
	}
}

func TestVisitRestoresGraphSelectionAndAppliedTraversal(t *testing.T) {
	q := gitread.Query{Tips: []string{tip}}
	w := State{}.RebuildVisit(mergeWindow().Series(), q, 10, true)
	r := linear().Adding(base).WithVisitWindow(w).WithVisitSelection([]string{side, mid}, "", side)
	if !r.CanFold()[tip] || r.Len() != 4 || r.Start() != 10 || !r.More() || r.Row() != 1 || !r.Selected().Has(mid) || r.Selected().Has(base) {
		t.Fatal("restored window lost its graph or kept an old selection")
	}
	advanced := gitread.Query{Tips: []string{mid}}
	if r.VisitChanged(q, false, nil) || !r.VisitChanged(advanced, false, nil) {
		t.Fatal("fixed tips")
	}
	d := r.WithReferenceMode("all")
	if d.VisitChanged(advanced, false, func() (Range, bool) { return AllReferences(), true }) || !d.VisitChanged(advanced, false, func() (Range, bool) { return Range{mode: "selected"}, true }) || !d.VisitChanged(advanced, true, nil) {
		t.Fatal("dynamic reference names")
	}
	if !d.VisitChanged(gitread.Query{Exact: []string{base}}, false, nil) {
		t.Fatal("exact traversal")
	}
}

func TestVisitWindowRevealsOnlyOnTheDetachedGraph(t *testing.T) {
	s := mergeWindow().WithFolds(map[string]bool{tip: true})
	s = s.Rebuilt(s.Folds())
	window := s.VisitWindow(s.Series(), gitread.Query{Tips: []string{tip}}, 17, true, side)
	if !s.Folds()[tip] || window.Folds()[tip] || window.Row() < 0 || window.VisibleID(window.Row()) != side || !window.Selected().Has(side) || window.Start() != 17 || !window.More() {
		t.Fatal("lost folded visit or changed original graph")
	}
	absent := s.VisitWindow(s.Series(), gitread.Query{}, 9, false, "missing")
	if !absent.Folds()[tip] || absent.Start() != 9 {
		t.Fatal("unrelated reveal changed folds")
	}
}
