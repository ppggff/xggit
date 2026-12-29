package pages

import (
	"testing"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/rowset"
)

func TestResultRowsDistinguishSelectionFromNewDocument(t *testing.T) {
	rows := ResultRows{Kind: pagekind.Search, Generation: 1, Revision: "rev", Path: "a", Count: 8, Row: 3}
	if p, s, refresh := rows.Versions(rows, 0, 0); p != 1 || s != 1 || !refresh {
		t.Fatal(p, s, refresh)
	}
	if p, s, refresh := rows.Versions(rows, 2, 7); p != 2 || s != 7 || refresh {
		t.Fatal(p, s, refresh)
	}
	for _, change := range []func(*ResultRows){func(r *ResultRows) { r.Row++ }, func(r *ResultRows) { r.Marks++ }} {
		other := rows
		change(&other)
		if p, s, refresh := other.Versions(rows, 2, 7); p != 2 || s != 8 || !refresh {
			t.Fatal(p, s, refresh)
		}
	}
	for _, change := range []func(*ResultRows){
		func(r *ResultRows) { r.Generation++ }, func(r *ResultRows) { r.Revision = "other" }, func(r *ResultRows) { r.Path = "b" }, func(r *ResultRows) { r.Count++ },
		func(r *ResultRows) { r.Match = rowset.IdentityOf([]gitread.Match{{}}) }, func(r *ResultRows) { r.Kind = pagekind.Blame },
	} {
		other := rows
		change(&other)
		if p, s, refresh := other.Versions(rows, 2, 7); p != 3 || s != 1 || refresh != (other.Kind != pagekind.Blame) {
			t.Fatal(p, s, refresh)
		}
	}
}

func TestResultCacheFreezesTokensAndRefreshesOnlyNewSelections(t *testing.T) {
	var cache ResultCache
	rows := ResultRows{Kind: pagekind.Search, Generation: 4, Count: 3, Row: 1, Revision: "rev"}
	count := 0
	summary := func(rev string) feature.SelectionSummary {
		count++
		return feature.SelectionSummary{Revision: rev, Index: rows.Row}
	}
	first := cache.Observe(rows, summary)
	if first.ProjectionToken(7) != "result:7:1" || first.SelectionToken(7) != "result-selection:7:1:1" || first.Summary().Index != 1 || first.Summary().Revision != "rev" {
		t.Fatal(first)
	}
	if next := cache.Observe(rows, nil); next != first || next.ProjectionToken(9) == first.ProjectionToken(7) {
		t.Fatal(next)
	}
	rows.Row++
	second := cache.Observe(rows, summary)
	if second.SelectionToken(7) != "result-selection:7:1:2" || second.Summary().Index != 2 || first.Summary().Index != 1 || count != 2 {
		t.Fatal(second, first, count)
	}
	rows.Generation++
	if next := cache.Observe(rows, summary); next.SelectionToken(7) != "result-selection:7:2:1" || count != 3 {
		t.Fatal(next, count)
	}
	rows.Kind = pagekind.Blame
	if next := cache.Observe(rows, nil); next.ProjectionToken(7) != "result:7:3" {
		t.Fatal(next)
	}
}
