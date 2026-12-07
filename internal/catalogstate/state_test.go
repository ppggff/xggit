package catalogstate

import (
	"reflect"
	"testing"
)

func TestPanelPreparationDefaultsAndExplicitIntents(t *testing.T) {
	p, err := Prepare(State{}, Intent{ID: "catalog.open", Visible: true})
	if err != nil || !p.After.Open || p.After.Selected != "new" {
		t.Fatal(p, err)
	}
	before := p.After
	before.Query = "unsent filter"
	p, err = Prepare(before, Intent{ID: "catalog.section", Mode: "connections"})
	if err != nil || p.After.Query != before.Query || before.Section != "" {
		t.Fatal("section altered unrelated draft", p, err)
	}
	p, err = Prepare(before, Intent{ID: "catalog.open", Visible: false})
	if err != nil || p.After.Open || p.After.Query != before.Query {
		t.Fatal("close discarded draft")
	}
	if _, err = Prepare(before, Intent{ID: "catalog.profile.select", Kind: "execution", Target: "new"}); err != nil {
		t.Fatal(err)
	}
	for _, in := range []Intent{{ID: "unknown"}, {ID: "catalog.filter", Mode: "invalid"}, {ID: "catalog.section", Mode: "invalid"}, {ID: "catalog.select"}, {ID: "catalog.profile.select", Kind: "unknown", Target: "new"}} {
		if _, err := Prepare(before, in); err == nil {
			t.Fatal("invalid intent accepted", in)
		}
	}
	p, err = Prepare(before, Intent{ID: "catalog.filter", Query: "", SetQuery: true})
	if err != nil || p.After.Query != "" || !p.Changed {
		t.Fatal("explicit empty filter ignored")
	}
}
func TestVisibleDetachedOrderingAndFilters(t *testing.T) {
	entries := []Entry{{ID: "one", Name: "Alpha", Group: "g", Order: 2, LastOpened: 1}, {ID: "two", Name: "beta", Group: "g", Order: 0, LastOpened: 3, Favorite: true}, {ID: "old", Name: "Old", Archived: true}, {ID: "unicode", Name: "文件", Location: "目录/文件", Group: "g", Order: 1, LastOpened: 2}}
	original := append([]Entry(nil), entries...)
	tests := []struct {
		query, mode, order string
		want               []string
	}{{"", "normal", "recent", []string{"two", "unicode", "one"}}, {"", "favorites", "name", []string{"two"}}, {"", "archived", "name", []string{"old"}}, {"目录", "normal", "custom", []string{"unicode"}}, {"", "normal", "custom", []string{"two", "unicode", "one"}}}
	for _, x := range tests {
		got := Visible(entries, x.query, x.mode, x.order)
		if !reflect.DeepEqual(got, x.want) {
			t.Fatal(x, got)
		}
		if len(got) > 0 {
			got[0] = "caller mutation"
		}
	}
	if !reflect.DeepEqual(entries, original) {
		t.Fatal("read-only sort/filter mutated input")
	}
}

func TestInputKeyRemapDoesNotCaptureNestedRepositoryOwner(t *testing.T) {
	from, to := "catalog//repo/", "catalog/source/"
	for key, want := range map[string]string{"catalog//repo/name": "catalog/source/name", "catalog//repo/child/name": "catalog//repo/child/name", "catalog//repo/": "catalog//repo/", "catalog//other/name": "catalog//other/name"} {
		if got := RemapInputKey(key, from, to); got != want {
			t.Fatal(key, got, want)
		}
	}
}

func TestReferenceSelectionChangesSectionAndTargetTogether(t *testing.T) {
	before := State{Open: true, Section: "executions", ProfileSelected: "execution/original", Query: "raw filter", Selected: "previous"}
	plan, err := Prepare(before, Intent{ID: "catalog.select", Repository: "source", Mode: "repositories"})
	if err != nil || !plan.Changed || plan.After.Section != "repositories" || plan.After.Selected != "source" || plan.After.Query != before.Query || plan.After.ProfileSelected != before.ProfileSelected {
		t.Fatal("reference selection lost actual state", plan, err)
	}
	if _, err = Prepare(before, Intent{ID: "catalog.select", Repository: "source", Mode: "invalid"}); err == nil {
		t.Fatal("invalid section changed selection")
	}
}
