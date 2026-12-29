package catalog

import (
	"iter"
	"slices"
	"testing"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func TestRepositoryKeyPriorityAndCatalogFallback(t *testing.T) {
	h := newHost(t)
	store := h.engine.Store()
	repo := &gitread.Repo{Common: "/alpha", Path: "/alpha-2"}
	v := Repository{Repo: repo, OfflineSource: "b-main"}
	primary := repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}
	offline := repocatalog.Reference{EntryID: "beta", SourceID: "b-main"}
	if _, ok := v.Reference(nil); ok {
		t.Fatal("missing store")
	}
	if got, ok := v.Reference(store); !ok || got != offline || !v.Matches(store, "/beta") || v.Matches(nil, "other") || !v.Matches(nil, "/alpha") {
		t.Fatal(got, ok)
	}
	v.OfflineSource = "retired"
	if got, ok := v.Reference(store); !ok || got != primary || !v.Matches(store, "a-main") || v.Matches(store, "/alpha-2") {
		t.Fatal(got, ok)
	}
	if !ReadingMatches(store, repo, "/alpha-2", "a-main") || ReadingMatches(store, repo, "/alpha", "a-main") || ReadingMatches(store, repo, "/alpha-2", "a-other") || !ReadingMatches(nil, repo, "/alpha-2", "") {
		t.Fatal("saved identity")
	}
	if SessionKey(primary) != "alpha/a-main" {
		t.Fatal("key format")
	}
	repos := []Repository{{Repo: repo}, {OfflineSource: "unknown"}, {OfflineSource: "b-main"}}
	got := OpenSources(slices.All(repos), func(r Repository) (repocatalog.Reference, bool) { return r.Reference(store) })
	if !slices.Equal(got, []repocatalog.Reference{primary, offline}) {
		t.Fatal(got)
	}
	lookup := func(path string) (repocatalog.Reference, bool) {
		return Lookup(store, path, slices.All([]*gitread.Repo{repo}), Locations[*gitread.Repo, *gitread.Repo]{
			Repository:    func(r *gitread.Repo) *gitread.Repo { return r },
			WorktreeCount: func(*gitread.Repo) int { return 1 },
			WorktreePath:  func(*gitread.Repo, int) string { return "/tree" },
			Pages: func(*gitread.Repo) iter.Seq2[int, *gitread.Repo] {
				return slices.All([]*gitread.Repo{{Path: "/other"}})
			},
			PageRepository: func(r *gitread.Repo) *gitread.Repo { return r },
		})
	}
	for _, path := range []string{"/tree", "/other", "/alpha"} {
		if got, ok := lookup(path); !ok || got != primary {
			t.Fatal(path, got, ok)
		}
	}
	if _, ok := lookup("/missing"); ok {
		t.Fatal("wrong fallback")
	}
	if _, ok := Lookup(nil, "", nil, Locations[int, int]{}); ok {
		t.Fatal("nil")
	}
	if _, ok := ConfiguredExecutor(store, "/missing", lookup, nil); ok {
		t.Fatal("missing")
	}
	if ex, ok := ConfiguredExecutor(store, "/tree", lookup, func() gitread.Executor { return gitread.Executor{Executable: "custom"} }); !ok || ex.Executable != "custom" {
		t.Fatal(ex, ok)
	}
	c := store.Snapshot()
	e := c.Entries["alpha"]
	e.Managed = true
	c.Entries[e.ID] = e
	if ManagedName(c, "a-main") != "Alpha" || ManagedName(c, "missing") != "" {
		t.Fatal("display name")
	}
}

func TestCatalogUpdatesUseRecordedSourceOnly(t *testing.T) {
	if err := Update(nil, nil); err == nil {
		t.Fatal("nil store")
	}
	store := newHost(t).engine.Store()
	if err := Update(store, Touch("/alpha", func() time.Time { return time.UnixMilli(45) })); err != nil || store.Snapshot().Entries["alpha"].LastOpened != 45 {
		t.Fatal(err)
	}
	if err := Update(store, Touch("/gone", nil)); err != nil {
		t.Fatal(err)
	}
	if err := Update(store, RecordSSH(&gitread.Repo{Path: "/missing"})); err == nil {
		t.Fatal("unknown source")
	}
}

func TestRecentRepositoriesMoveOnlyTheChosenLocation(t *testing.T) {
	prior := []string{"a", "b", "c", "b", "a"}
	if got := RecentRepositories(prior, "b"); !slices.Equal(got, []string{"b", "a", "c", "a"}) || prior[0] != "a" {
		t.Fatal(prior, got)
	}
	if got := RecentRepositories(make([]string, 30), "new"); len(got) != 20 || got[0] != "new" {
		t.Fatal(got)
	}
}

func TestLookupStopsAtTheFirstMatchingSource(t *testing.T) {
	store := newHost(t).engine.Store()
	want := repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}
	v := Locations[int, int]{}
	sessions := slices.All([]int{0, 1})
	if got, ok := Lookup(store, "/alpha", nil, v); !ok || got != want {
		t.Fatal(got, ok)
	}
	v.Repository = func(i int) *gitread.Repo {
		if i != 0 {
			t.Fatal("visited a later session")
		}
		return &gitread.Repo{Common: "/alpha", Path: "/alpha-2"}
	}
	v.WorktreeCount = func(int) int { return 2 }
	v.WorktreePath = func(_, i int) string {
		if i != 0 {
			t.Fatal("visited a later worktree")
		}
		return "/first"
	}
	if got, ok := Lookup(store, "/first", sessions, v); !ok || got != want {
		t.Fatal(got, ok)
	}
	v.WorktreeCount = func(int) int { return 0 }
	v.Pages = func(int) iter.Seq2[int, int] { return slices.All([]int{0, 1}) }
	v.PageRepository = func(i int) *gitread.Repo {
		if i != 0 {
			t.Fatal("visited a later page")
		}
		return &gitread.Repo{Path: "/first"}
	}
	if got, ok := Lookup(store, "/first", sessions, v); !ok || got != want {
		t.Fatal(got, ok)
	}
}
