package history

import (
	"slices"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestObservationSeparatesPagingAndOrderFromSelection(t *testing.T) {
	var o Observation
	s := State{}.WithQuery(gitread.Query{Skip: 2, Limit: 10, Path: "old", Tips: []string{"a", "b"}}).Adding("z").Adding("a")
	ids, key, selected := s.Fingerprints(&o, nil)
	want := []string{"a", "z"}
	if !slices.Equal(ids, want) || selected != cmdkernel.Key(want) || key != cmdkernel.Key(s.Query()) {
		t.Fatal(ids, key, selected)
	}
	menu := s.NavigationQueryToken(&o)
	next := s.WithQuery(gitread.Query{Skip: 25, Limit: 5, Path: "old", Tips: []string{"a", "b"}})
	same, changed, k := next.Fingerprints(&o, ids)
	if &ids[0] != &same[0] || changed == key || k != selected || next.NavigationQueryToken(&o) != menu {
		t.Fatal("pagination refreshed a stable selection or menu")
	}
	next.query.Tips[1] = "tail"
	if next.NavigationQueryToken(&o) == menu {
		t.Fatal("in-place tail edit was missed")
	}
	newIDs, _, newKey := next.Removing("a").Adding("b").Fingerprints(&o, ids)
	if !slices.Equal(newIDs, []string{"b", "z"}) || !slices.Equal(ids, want) || newKey == selected {
		t.Fatal(ids, newIDs)
	}
	current := State{}.WithQuery(gitread.Query{})
	empty, _, emptyKey := current.Fingerprints(&o, newIDs)
	if empty != nil || emptyKey != cmdkernel.Key([]string(nil)) {
		t.Fatal(empty, emptyKey)
	}
}
func TestQueryRetryObservationUsesEveryBusySource(t *testing.T) {
	if (Queries{}).FailureState(nil) != nil {
		t.Fatal("no failure")
	}
	q := RestoreQueries(&QueryFailure{Kind: "history", Status: "failed", Query: gitread.Query{Tips: []string{"a"}}}, nil)
	p := RetryPage{Kind: pagekind.History}
	state := q.FailureState(p.Context)
	if !state.CanRetry || state.Disabled != "" {
		t.Fatal(state)
	}
	state.Query.Tips[0] = "other"
	if q.Failed().Query.Tips[0] != "a" {
		t.Fatal("borrowed failed query")
	}
	for i := range 5 {
		page := p
		*([]*bool{&page.Primary, &page.Detail, &page.File, &page.List, &page.Source}[i]) = true
		if v := q.FailureState(page.Context); v.CanRetry || v.Disabled != "请等待读取或恢复完成" {
			t.Fatal(i, v)
		}
	}
	c := (RetryPage{Kind: pagekind.Search, Revision: "v", Subset: true}).Context()
	if c.History || !c.Search || c.Revision != "v" || !c.Subset {
		t.Fatal(c)
	}
}
