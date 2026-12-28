package cli

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestWorkspaceOrderAndTokenOnlyDoNotMixDisplayValues(t *testing.T) {
	type repo struct{ id string }
	type page struct{ key string }
	var calls []string
	note := func(v string) { calls = append(calls, v) }
	entries := WorkspaceEntries[repo, page, string]{
		Repository: []Entry[repo]{{"identity", func(r *repo) { note("repo " + r.id) }}},
		Page:       []Entry[page]{{"keys", func(p *page) { note("page " + p.key) }}},
		After:      []Entry[repo]{{"sidebar", func(r *repo) { note("after " + r.id) }}},
		Display:    []Entry[page]{{"reading", func(p *page) { note("display " + p.key) }}},
	}
	tables := RegisterWorkspace(entries)
	entries.Display[0].Fill = nil
	var owner string
	h := WorkspaceSource[repo, page, string]{
		Repositories: 4, PageCount: func(i int) int { return []int{1, -1, 0, 2}[i] },
		Repository: func(i, n int) *repo { owner = strconv.Itoa(i); return &repo{owner} },
		Identity:   func(r *repo) (string, bool) { return r.id, r.id == "3" },
		Page:       func(i int) *page { return &page{owner + "." + strconv.Itoa(i)} },
		Result: func(p *page) (string, bool, Collections, string) {
			return p.key, strings.HasSuffix(p.key, ".0"), Collections{Query: p.key}, p.key
		},
	}
	want := []string{"repo 0", "page 0.0", "after 0", "repo 2", "after 2", "repo 3", "page 3.0", "page 3.1", "after 3"}
	compact := tables.Collect(TokenOnly, h)
	if !slices.Equal(calls, want) || compact.targets != nil || compact.Page != "3.0" || compact.Repository != "3" {
		t.Fatal(calls, compact)
	}
	tables.Display(compact, nil)
	for _, mode := range []Mode{ForPanel, PublicState} {
		calls = nil
		full := tables.Collect(mode, h)
		if !slices.Equal(calls, want) || !slices.Equal(compact.Collections, full.Collections) {
			t.Fatal(calls, full)
		}
		tables.Display(full, func(key string) *page { return &page{key} })
		if !slices.Equal(calls[len(want):], []string{"display 0.0", "display 3.0", "display 3.1"}) {
			t.Fatal(calls)
		}
	}
	h.Repositories = 0
	if empty := tables.Collect(PublicState, h); empty.Collections != nil || empty.targets != nil {
		t.Fatal(empty)
	}
}
