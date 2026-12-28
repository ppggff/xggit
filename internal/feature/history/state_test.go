package history

import (
	"reflect"
	"slices"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"
)

const (
	tip  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	mid  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	base = "cccccccccccccccccccccccccccccccccccccccc"
	side = "dddddddddddddddddddddddddddddddddddddddd"
)

func linear() State {
	return State{}.WithCommits([]gitread.Commit{{OID: tip, Parents: []string{mid}}, {OID: mid, Parents: []string{base}}, {OID: base}}).Rebuilt(nil)
}
func TestWindowOwnsQueryAndMutableInputs(t *testing.T) {
	q := gitread.Query{Tips: []string{"main"}, Exact: []string{tip}, Filters: []gitread.HistoryFilter{{Path: "a"}}}
	refs := map[string]bool{"main": true}
	filter := &Filter{Query: q, Context: q.Tips, Included: refs, Hidden: refs}
	s := State{}.WithQuery(q).WithIncluded(refs).WithHidden(refs).WithAppliedFilter(filter).WithFolds(refs).WithCanFold(refs)
	key := s.FilterKey()
	q.Tips[0] = "other"
	q.Exact[0] = base
	q.Filters[0].Path = "z"
	delete(refs, "main")
	v := s.Query()
	v.Tips[0] = "other"
	v.Filters[0].Path = "z"
	v.Exact[0] = base
	s.Tips()[0] = "other"
	s.Filters()[0].Path = "z"
	delete(s.Hidden(), "main")
	delete(s.Included(), "main")
	delete(s.CanFold(), "main")
	delete(s.Folds(), "main")
	f := s.AppliedFilter()
	f.Query.Tips[0] = "other"
	f.Context[0] = "other"
	delete(f.Included, "main")
	delete(f.Hidden, "main")
	good := gitread.Query{Tips: []string{"main"}, Exact: []string{tip}, Filters: []gitread.HistoryFilter{{Path: "a"}}}
	if !s.QueryMatches(good) || s.QueryMatches(q) || s.Tip(0) != "main" || s.TipCount() != 1 || s.ExactCount() != 1 || !s.Includes("main") || !s.Excludes("main") || !s.Folded("main") || !s.Foldable("main") || s.FoldableCount() != 1 {
		t.Fatal("mutable input or returned value escaped", s)
	}
	saved := s.AppliedFilter()
	if !s.HasAppliedFilter() || !SameQuery(saved.Query, good) || saved.Context[0] != "main" || !saved.Included["main"] || !saved.Hidden["main"] || key != s.FilterKey() || s.WithAppliedFilter(saved).FilterKey() == key {
		t.Fatal("applied filter was shared or lost its identity", saved)
	}
	for _, q := range []gitread.Query{{Tips: []string{}}, {Exact: []string{}}, {Filters: []gitread.HistoryFilter{}}, {Follow: true}, {Regexp: true}, {Limit: 10}, {Skip: 2}, {Order: "date"}, {Kind: "提交"}, {Text: "a"}, {Path: "p"}, {Since: "yesterday"}, {Until: "today"}} {
		if SameQuery(q, gitread.Query{}) || !SameQuery(q, cloneQuery(q)) {
			t.Fatalf("incomplete query identity %#v", q)
		}
	}
}
func TestPublishedRowsAndSelectionAreImmutable(t *testing.T) {
	cs := []gitread.Commit{{OID: tip, Parents: []string{mid}}, {OID: mid}}
	layout := graph.BuildIndexed(cs, nil)
	original := State{}.WithCommits(cs).WithGraph(layout).Selecting([]string{tip})
	next := original.Adding(mid).Removing(tip).AddingAll([]string{base, base})
	if !original.Selected().Is([]string{tip}) || !next.Selected().Is([]string{mid, base}) || next.Selected().Revision() != original.Selected().Revision()+3 || !original.HasSelection() || original.Selecting([]string{side}).HasSelection() {
		t.Fatal("selection mutation or revision")
	}
	cs[0].Parents[0] = side
	layout.Rows[0].Commit.OID = side
	series, table := original.Series(), original.Table()
	for _, c := range []gitread.Commit{original.Commit(0), original.Commits()[0], original.VisibleCommit(0), *original.Graph().Rows[0].Commit, series.At(0), table.Commit(0), table.Find(tip)} {
		if c.OID != tip || !slices.Equal(c.Parents, []string{mid}) {
			t.Fatal(c)
		}
		c.Parents[0] = side
	}
	if series.Item(0).Metadata().Parents != nil || series.Item(0).ID() != tip || table.Metadata(0).Parents != nil || series.Key() != original.CommitKey() || !series.Same(original.Series()) || !series.Loaded() || table.Len() != 2 || table.ID(0) != tip || table.Find(side).OID != "" {
		t.Fatal("wrong publication")
	}
	if c, ok := original.Lookup(tip); !ok || c.Parents[0] != mid {
		t.Fatal(c)
	}
	if _, ok := original.Lookup(side); ok {
		t.Fatal("lookup of missing row")
	}
	if c, n := next.Preferred(mid); c.OID != mid || n != 1 {
		t.Fatal(c, n)
	}
	if c, n := next.Preferred(side); c.OID != tip || n != 1 {
		t.Fatal(c, n)
	}
	if original.RowsKey() != next.RowsKey() || original.RowsKey() == next.Rebuilt(nil).RowsKey() || original.CommitKey() != next.Rebuilt(nil).CommitKey() {
		t.Fatal("row and traversal generations conflated")
	}
	if original.Remapped(mid).Row() != 1 || original.Remapped(side).Cursor() != "" || original.WithGraph(graph.Layout{}).Remapped(mid).HiddenCursor() != mid {
		t.Fatal("cursor remap")
	}
	if got := linear().Lineage(nil); got.ParentCount() != 2 || !slices.Equal(got.Related(mid), []uint8{2, 3, 1}) || got.Related(side) != nil {
		t.Fatal("lineage", got.Related(mid))
	}
}
func TestRestoreKeepsDraftAndPositionSeparateFromTraversal(t *testing.T) {
	s := linear().WithStart(7).WithQuery(gitread.Query{Text: "applied", Kind: "提交", Path: "a", Follow: true, Filters: []gitread.HistoryFilter{{Path: "b"}}}).
		WithDraft(historyread.RestoreDraft("typing", "作者", true, "2", gitread.HistoryFilter{Since: "today"})).
		WithFind(workspacesnapshot.AppListFind{Enabled: true}).WithFollow(true).WithFiltersOpen(true).WithConditionsHidden(true).
		WithFolds(map[string]bool{side: true}).WithHidden(map[string]bool{"origin": true}).WithIncluded(map[string]bool{"main": true}).
		WithGraphX(9).WithConditionX(3).WithConditionY(5).WithRow(1).WithPosition(stdwidgets.ListPosition{Row: 1, Offset: 2.5}).Adding(tip)
	saved, inputs, reading := s.Checkpoint(1).Save(), s.Inputs().Save(), s.Reading().Save()
	if saved.LoadedCount != 3 || saved.TopCommit != mid || saved.Query.Skip != 7 || saved.SearchText != "typing" || saved.Query.Text != "applied" || reading.HistoryCursor != mid || inputs.EditingTerm != "2" || inputs.FilterDraft.Since != "today" {
		t.Fatal("wrong checkpoint", saved, inputs, reading)
	}
	c, i, r := Restore(saved), RestoreInputs(inputs), RestoreReading(reading)
	if !reflect.DeepEqual(saved, c.Save()) || !reflect.DeepEqual(inputs, i.Save()) || !reflect.DeepEqual(reading, r.Save()) {
		t.Fatal("checkpoint round trip")
	}
	delete(saved.Folds, side)
	saved.Selected[0] = base
	inputs.Filters[0].Path = "mutated"
	saved.Query.Filters[0].Path = "mutated"
	restored := State{}.Restored(c, true, true)
	if restored.Loaded() || restored.Visible() != 0 || restored.ReferenceMode() != "all" || !restored.Folded(side) || !restored.Selected().Has(tip) || restored.Start() != 7 || restored.Draft().Kind() != "作者" || !restored.Follow() || restored.Filters()[0].Path != "b" || i.Save().Filters[0].Path != "b" {
		t.Fatal("restoration executed a read or aliased storage", restored)
	}
	restored = restored.WithRowsOf(linear()).WithInputs(i).Positioned(r)
	if restored.Draft() != s.Draft() || restored.Reading() != s.Reading() || !restored.FiltersOpen() || !restored.ConditionsHidden() || !restored.Find().Enabled || !restored.Includes("main") || !restored.Excludes("origin") {
		t.Fatal("lost independent input, cursor or list pose")
	}
	if bare := (State{}).Restored(c, false, false); bare.Selected().Len() != 0 || bare.Start() != 0 || bare.ReferenceMode() != "" || bare.Criteria().Text != "applied" {
		t.Fatal("non-history page consumed list choices")
	}
	if s.Checkpoint(-1).Save().TopCommit != "" || s.Checkpoint(3).Save().TopCommit != "" {
		t.Fatal("out of range anchor")
	}
	if s.LegacyFilter(false, "x", "y", "z") != s.Draft().Filter() {
		t.Fatal("modern draft replaced")
	}
	old := s.WithDraft(historyread.NewDraft())
	if old.LegacyFilter(true, "x", "y", "z") != (gitread.HistoryFilter{Since: "y", Until: "z"}) || old.LegacyFilter(false, "x", "y", "z").Path != "x" || old.LegacyFilter(false, "a", "", "") != (gitread.HistoryFilter{}) {
		t.Fatal("legacy path and dates")
	}
}

func TestLimitedQueryDropsOversizedListsBeforeCopy(t *testing.T) {
	original := gitread.Query{Text: "shown", Exact: []string{"a", "b"}, Tips: []string{"topic"}, Filters: []gitread.HistoryFilter{{}}}
	s := State{}.WithQuery(original)
	q, ok := s.LimitedQuery(1, 1)
	if ok || q.Exact != nil || q.Text != "shown" || len(q.Tips) != 1 || len(q.Filters) != 1 {
		t.Fatal(q, ok)
	}
	q.Tips[0] = "new"
	full, ok := s.LimitedQuery(1, 2)
	if !ok || !SameQuery(full, original) {
		t.Fatal(full, ok)
	}
	full.Exact[0] = "new"
	if !s.QueryMatches(original) {
		t.Fatal("detached lists alias live history")
	}
	q, ok = s.LimitedQuery(0, 0)
	if ok || q.Tips != nil || q.Exact != nil || q.Filters != nil {
		t.Fatal(q)
	}
}
