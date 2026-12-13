package graph

import (
	"slices"
	"testing"

	"xggit/internal/gitread"
)

func TestPublishedPositionsOnlyFollowTheirOwnRows(t *testing.T) {
	cs := []gitread.Commit{{OID: "a"}, {OID: "b"}, {OID: "a"}}
	l := BuildIndexed(cs, nil)
	index := l.RowIndex()
	if l.positions == nil || index == l.positions || &index.slots[0] != &l.positions.slots[0] {
		t.Fatal("expected shared immutable slots with a private descriptor")
	}
	if k, ok := index.Lookup("a"); !ok || k != 2 {
		t.Fatal("lost final duplicate")
	}
	*index = CommitIndex{}
	if k, ok := l.RowIndex().Lookup("b"); !ok || k != 1 {
		t.Fatal("caller changed the published index")
	}
	cut := l
	cut.Rows = cut.Rows[:2]
	if k, ok := cut.RowIndex().Lookup("a"); !ok || k != 0 {
		t.Fatal("truncated view reused positions")
	}
	replaced := l
	replaced.Rows = slices.Clone(l.Rows)
	replaced.Rows[1].Commit = &gitread.Commit{OID: "replacement"}
	if k, ok := replaced.RowIndex().Lookup("replacement"); !ok || k != 1 {
		t.Fatal("copied rows reused stale slots")
	}
	detached := l.CloneRows()
	if detached.positions != nil || &detached.Rows[0] == &l.Rows[0] {
		t.Fatal("row copy retained the original index or row storage")
	}
	detached.Rows[0].Commit = &gitread.Commit{OID: "copied"}
	if _, ok := l.RowIndex().Lookup("copied"); ok {
		t.Fatal("original row was modified")
	}
	if k, ok := detached.RowIndex().Lookup("copied"); !ok || k != 0 {
		t.Fatal("copy lost its independent lookup")
	}
	if BuildPublished(cs, nil).positions != nil || Build(cs, nil).positions != nil {
		t.Fatal("unused lookup retained")
	}
	if _, ok := BuildIndexed(nil, nil).RowIndex().Lookup("a"); ok {
		t.Fatal("empty window has a hit")
	}
}

func TestColorSlotsOnlyFollowOriginalPublishedRows(t *testing.T) {
	cs := []gitread.Commit{
		{OID: "merge", Parents: []string{"left", "right"}},
		{OID: "unrelated", Parents: []string{"base"}},
		{OID: "left", Parents: []string{"base"}},
		{OID: "right", Parents: []string{"base"}},
		{OID: "base"},
	}
	for _, folds := range []map[string]bool{nil, {"merge": true}} {
		l := BuildIndexed(cs, folds)
		if folds != nil && l.Rows[0].Hidden != 1 {
			t.Fatal("expected a folded side branch")
		}
		if l.Rows[0].paletteSlot == 0 {
			t.Fatal("no slot cached for the cross-row line")
		}
		for i, row := range l.Rows {
			if l.ColorSlot(i) != ColorIndex(row.ColorKey) {
				t.Fatal("wrong color on original layout", i)
			}
		}
		clone := l.CloneRows()
		plain := BuildPublished(cs, folds)
		if !slices.Equal(clone.Rows, plain.Rows) {
			t.Fatal("writable copy retained an indexed slot")
		}
		replaced := l
		replaced.Rows = slices.Clone(l.Rows)
		for _, copy := range []Layout{clone, replaced} {
			key := "edited"
			for ColorIndex(key) == l.ColorSlot(0) {
				key += "x"
			}
			copy.Rows[0].ColorKey = key
			if copy.ColorSlot(0) != ColorIndex(key) || l.Rows[0].ColorKey != "merge" {
				t.Fatal("edited rows reused the original palette slot")
			}
		}
	}
}

func TestPublishedPositionsMatchFoldedVisibleRows(t *testing.T) {
	cs := []gitread.Commit{
		{OID: "merge", Parents: []string{"left", "right"}},
		{OID: "left", Parents: []string{"base"}},
		{OID: "right", Parents: []string{"base"}},
		{OID: "base"},
	}
	full := BuildIndexed(cs, nil)
	folded := BuildIndexed(cs, map[string]bool{"merge": true})
	if len(full.Rows) != 4 || len(folded.Rows) != 3 {
		t.Fatal("invalid fixture")
	}
	by := folded.RowIndex()
	if _, ok := by.Lookup("right"); ok || by.MatchesOrder(cs) {
		t.Fatal("hidden child accepted as a visible position")
	}
	if i, ok := by.Lookup("base"); !ok || i != 2 {
		t.Fatal("wrong position in folded window")
	}
	if i, ok := full.RowIndex().Lookup("base"); !ok || i != 3 {
		t.Fatal("old position changed")
	}
}
