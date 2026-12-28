package history

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyview"
	"xggit/internal/pagekind"
	"xggit/internal/stdwidgets"
)

func TestReadingReportsAreVersionedPerPrimitive(t *testing.T) {
	base := SavedReading{History: stdwidgets.ListPosition{Row: 1}, GraphX: 2, ConditionX: 3, ConditionY: 4, HistoryCursor: "unchanged"}
	native := historyview.Reading{Version: 10, GraphVersion: 20, ConditionVersion: 30, GraphX: 8, ConditionX: 9, ConditionY: 11, Position: stdwidgets.ListPosition{Row: 12}}
	for mask := range 8 {
		var versions ReadingVersions
		if mask&1 != 0 {
			versions.List = 10
		}
		if mask&2 != 0 {
			versions.Graph = 20
		}
		if mask&4 != 0 {
			versions.Conditions = 30
		}
		v := base.WithReport(native, versions)
		if (v.History.Row == 12) != (mask&1 != 0) || (v.GraphX == 8) != (mask&2 != 0) || (v.ConditionX == 9 && v.ConditionY == 11) != (mask&4 != 0) || v.HistoryCursor != "unchanged" {
			t.Fatal(mask, v)
		}
	}
}
func TestResumeKeepsTypedFiltersSeparateFromTheAppliedTraversal(t *testing.T) {
	input := SavedInputs{Path: "typed", Since: "yesterday"}
	state := State{}.WithInputs(RestoreInputs(input)).WithQuery(gitread.Query{Path: "applied"})
	if state.Inputs().SaveForPage(pagekind.Blame, "file").Path != "file" || state.Inputs().SaveForPage(pagekind.File, "file").Path != "applied" || RestoreInputs(input).SaveForPage(pagekind.File, "file").Path != "typed" {
		t.Fatal("input mapping")
	}
	if SavedPath(pagekind.File, "", input) != "typed" || SavedPath(pagekind.History, "", input) != "" || SavedPath(pagekind.File, "kept", input) != "kept" {
		t.Fatal("path precedence")
	}
	next := state.WithLegacyDraft(input, true, true, false)
	if next.Draft().Filter().Path != "typed" || next.Query().Path != "applied" || state.WithLegacyDraft(input, false, true, false).Draft().Filter().Path != "" {
		t.Fatal(next.Query(), next.Draft())
	}
	q := state.RangeFor(state.Query(), nil, true).Resume(nil, nil, nil, 7)
	if q.Limit != 7 || q.Path != "applied" || state.Query().Limit == 7 {
		t.Fatal(q)
	}
}
func TestRestoredCursorAndTopCommitHaveIndependentFallbacks(t *testing.T) {
	a, b := gitread.Commit{OID: "a"}, gitread.Commit{OID: "b"}
	original := State{}.WithGraph(graph.Layout{Rows: []graph.Row{{Commit: &a}, {Commit: &b}}})
	v := SavedReading{History: stdwidgets.ListPosition{Row: 4, Offset: 6}, HistoryCursor: "b", GraphX: 3}
	next := original.RestoreViewport(v)
	if next.Row() != 1 || next.GraphX() != 3 || next.AnchorPosition(v, "a").Row != 0 || next.AnchorPosition(v, "absent") != v.History || next.AnchorPosition(v, "").Offset != 6 {
		t.Fatal(next.Row())
	}
}
