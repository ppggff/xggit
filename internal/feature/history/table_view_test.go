package history

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/listfind"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

func TestTableViewFollowsFilteredComparisonAndOriginalSelection(t *testing.T) {
	s := linear().WithRow(1)
	baseList := s.List("base")
	if i, c := s.Listed(s.RowIndex(), tip); i != 0 || c.OID != tip {
		t.Fatal(i, c)
	}
	if i, c := s.Listed(s.RowIndex(), side); i != -1 || c != nil {
		t.Fatal(i, c)
	}
	v := baseList.History(s, []string{mid})
	if !v.IsSelected(mid) || v.AdjacentCommit(true) != tip || v.AdjacentCommit(false) != base || v.Window(pagekind.History, s, nil).Loaded != 3 {
		t.Fatal(v.Cursor)
	}
	find := workspacesnapshot.AppListFind{}
	if !baseList.ClearCriteria(find) {
		t.Fatal("inactive history retained a search")
	}
	find.Enabled = true
	if got, save := baseList.FindRows(find, FindResult{}, Enrichment{}, nil, func() (string, *Matches) { return "q", Matched([]string{tip}) }); save || got.Query() != "q" {
		t.Fatal(save, got)
	}
	list := ComparisonList(s.Graph(), nil, "compare", "between", true, true)
	find.Enabled = false
	hit := FindResult{query: "filtered", hits: []listfind.Hit{{ID: mid, Row: 1}, {ID: base, Row: 2}}}
	pair := gitread.Comparison{Old: tip, New: base}
	table := list.Comparison(find, hit, tip, pair, false, "")
	if table.Cursor != "" || table.Unfiltered != 3 || table.Layout.Len() != 2 || !table.IsSelected(base) || table.IsSelected(tip) || table.AdjacentCommit(true) != base || table.AdjacentCommit(false) != mid || table.Window(pagekind.Compare, s, nil).TotalKnown {
		t.Fatal(table)
	}
	list.Partial = false
	view := list.Comparison(find, hit, tip, pair, true, mid)
	if !view.IsSelected(mid) || view.IsSelected(base) || view.Cursor != mid || view.AdjacentCommit(true) != "" || view.Window(pagekind.Compare, s, nil).Total != 2 {
		t.Fatal(view)
	}
	if v := list.Comparison(find, hit, base, pair, true, side); v.Cursor != "" || len(v.Selected) != 0 {
		t.Fatal(v)
	}
	find.Enabled = true
	if list.Filtered(find, hit).Layout.Len() != 3 || baseList.Filtered(find, hit).Key != "base" {
		t.Fatal("filter changed original window")
	}
	if _, cache := list.FindRows(find, FindResult{}, Enrichment{}, nil, nil); !cache {
		t.Fatal("local result was not cacheable")
	}
}

func TestTableViewUsesMatcherSnapshotAndQueryBoundPage(t *testing.T) {
	s := linear().WithQuery(gitread.Query{Kind: "提交信息", Text: "fix", Skip: 10, Limit: 1}).WithRow(0)
	var cache MatchCache
	if cache.Field(s, "author") != nil {
		t.Fatal("author matcher")
	}
	pattern := cache.Field(s, "subject")
	if pattern == nil || pattern != cache.Field(s, "subject") || !pattern.MatchString("fix") {
		t.Fatal("matcher reuse")
	}
	doc := s.Document(s.RowIndex(), nil, nil)
	text := func(k string) string { return k }
	if _, _, ok := cache.Decorate(linear(), LocateView{}, false, Enrichment{}, nil, nil, text); ok {
		t.Fatal("no search")
	}
	for _, kind := range []string{"提交信息", "作者", "提交者"} {
		q := &LocateCriteria{key: kind, terms: []gitread.HistoryTerm{{Kind: kind, Text: "x"}}}
		if kind == "提交信息" && cache.Subject(q) == nil {
			t.Fatal("missing subject")
		}
		v := LocateView{LocateCriteria: q, Matches: Matched([]string{mid})}
		_, hint, ok := cache.Decorate(s, v, true, Enrichment{}, nil, &doc, text)
		if !ok || hint == "" {
			t.Fatal(kind, hint)
		}
	}
	if _, _, ok := s.SelectionTab(nil); ok {
		t.Fatal("empty selection")
	}
	if label, q, ok := s.SelectionTab(s.Commits()); !ok || len(q.Exact) != 3 || label != "结果选集 · 3" {
		t.Fatal(label, q)
	}
	if next, err := s.Navigate(1); err != nil || next.Continue || next.Request("r", "p").Commits[0] != mid {
		t.Fatal(next, err)
	}
	if q := s.AppliedRange(false).FirstPage(&gitread.Repo{}, nil, nil, 100); q.Skip != 0 || q.Limit != 100 {
		t.Fatal(q)
	}
	if !s.EditorContext(pagekind.History, "", 0, text).HasCondition("text") || s.EditorContext(pagekind.History, "", 0, text).HasCondition("other") {
		t.Fatal("draft conditions")
	}
}
func TestTableFindRetainsChecksAndLazyRows(t *testing.T) {
	v := Plan{Direction: "next"}
	if v.CheckFind(false, nil) == nil || v.CheckFind(true, func() FilterStatus { return FilterStatus{} }) == nil {
		t.Fatal("unavailable")
	}
	if v.FindRows(false, nil).Count() != 0 || v.FindRows(true, func() FindResult { return FindResult{query: "x"} }).Query() != "x" {
		t.Fatal("local rows")
	}
	if !(FindChange{Next: workspacesnapshot.AppListFind{Enabled: true}}).ChangesInput(workspacesnapshot.AppListFind{}) {
		t.Fatal("missed change")
	}
}
