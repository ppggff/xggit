package history

import (
	"slices"
	"testing"
	"time"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
	"xggit/internal/historyview"
)

func TestHistoryFrameRowVersionSelectionAndComparison(t *testing.T) {
	s := linear()
	v := RowVersion{Rows: "rows", Head: tip, Page: "src", Now: time.Date(2026, 1, 1, 12, 5, 0, 0, time.UTC)}
	key := RowKey(s, v)
	v.Now = v.Now.Add(59 * time.Second)
	if RowKey(s, v) != key || RowKey(s.WithQuery(gitread.Query{Text: "word"}), v) == key {
		t.Fatal("wrong row invalidation")
	}
	v.Now = v.Now.Add(time.Second)
	if RowKey(s, v) == key {
		t.Fatal("stale relative date")
	}
	stale := State{}.WithCommits([]gitread.Commit{{OID: side}, {OID: tip}}).Rebuilt(nil).RowIndex()
	for _, state := range []State{s, s.Adding(tip), s.Adding(side), s.Adding(mid).Adding(tip).Adding(base), mergeWindow().WithFolds(map[string]bool{tip: true})} {
		for _, index := range []*graph.CommitIndex{nil, stale, state.RowIndex()} {
			p := Projection{State: state, Index: index}
			if p.HasSelectedCommit() != (len(p.SelectedCommits()) != 0) {
				t.Fatal("selected result command availability", p.State.Selected().Len())
			}
		}
	}
	var cache MatchCache
	doc := cache.Rows(s, Table{}, false, s.RowIndex)
	comp := cache.Rows(State{}, s.Table(), true, nil)
	if i, ok := comp.Index(mid); !ok || i != 1 || doc.Count() != 3 {
		t.Fatal(i, ok, doc.Count())
	}
	labels := SideLabels(doc, func(yield func(string, string) bool) { yield(base, "old"); yield(side, "new"); yield(tip, "common") }, func(s string) string { return s })
	if !slices.Equal(labels, []string{"共同", "", "旧侧"}) {
		t.Fatal(labels)
	}
	view := historyview.Values{ComparisonOpen: true, ComparisonView: "between"}
	if !DisplayTable(&view, TableView{ListProjection: ListProjection{Key: "filtered"}, Unfiltered: 3}, FindResult{query: "missing"}, func(s string) string { return s }) || view.Empty != "无匹配" || view.FilterCount != "显示 0 / 3" || view.Reading.Rows != "filtered" {
		t.Fatal(view.Empty, view.FilterCount)
	}
	if DisplayTable(&historyview.Values{}, TableView{}, FindResult{}, nil) {
		t.Fatal("unexpected comparison")
	}
	if names := Labels(func(s string) string { return "_" + s }); names["搜索模式"] != "_搜索模式" || names["提交"] != "_提交" {
		t.Fatal("missing labels")
	}
}

func TestHistoryRowCacheFocusAndGenerationAreIndependent(t *testing.T) {
	s := mergeWindow()
	fold := FoldRequest{Mode: "collapse", Target: tip}
	plan, err := s.PrepareFold(fold, "rows", false)
	if err != nil {
		t.Fatal(err)
	}
	s, _ = s.ApplyFold(plan, fold, s.Position())
	var cache RowCache
	var projection RowProjection
	projection.Observe(s, 1, 10)
	builds := 0
	build := func() (historyview.Snapshot, *historyrow.Document) {
		builds++
		doc := s.Document(projection.Index(), nil, nil)
		return historyview.NewCommitRows(doc, historyview.CommitStyle{}, nil), &doc
	}
	source := RowSource{Owner: RowOwner{Epoch: 1, Instance: 10}, Key: "one", Cursor: side, Generation: 1}
	_, first, hidden := cache.Frame(source, s, projection, build)
	if hidden != tip || first.Count() != 3 {
		t.Fatal(hidden, first.Count())
	}
	source.Busy = true
	source.Generation++
	source.Cursor = tip
	if _, doc, hidden := cache.Frame(source, s, projection, build); hidden != "" || doc != first || builds != 1 {
		t.Fatal("rebuilt for active read", hidden, builds)
	}
	source.Busy = false
	source.Generation++
	if _, doc, _ := cache.Frame(source, s, projection, build); doc == first || builds != 2 {
		t.Fatal("stale completed generation")
	}
	other := source
	other.Owner.Comparison = true
	cache.Frame(other, s, projection, build)
	cache.Frame(source, s, projection, build)
	if builds != 3 || cache.Len() != 2 || cache.Owner(0) != other.Owner {
		t.Fatal("wrong LRU order", builds)
	}
	cache.Prune(func(owner RowOwner) Retention { return Retention{Present: owner.Comparison} })
	if cache.Len() != 1 || cache.Owner(0) != other.Owner {
		t.Fatal("inactive owner retained")
	}
}
