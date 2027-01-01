package navigator

import (
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestNavigatorDeliveryOrdersAndLateReceiptIsolation(t *testing.T) {
	var r Receipts
	if r.Accept("request", cmdkernel.Receipt{Sequence: 1, ExecutionID: "other"}) || r.Accept("request", cmdkernel.Receipt{ExecutionID: "request"}) || !r.Accept("request", cmdkernel.Receipt{ExecutionID: "request", Sequence: 7}) || r.Accept("request", cmdkernel.Receipt{ExecutionID: "request", Sequence: 7}) || r.Through() != 7 {
		t.Fatal("cursor moved for an unrelated publication")
	}
	if !r.FirstDestination() || r.FirstDestination() || !r.FirstVisit(Record{Target: "x"}) || r.FirstVisit(Record{Target: "x"}) || !r.FirstRepository("x") || r.FirstRepository("x") {
		t.Fatal("repeated navigation")
	}
	oid := strings.Repeat("a", 40)
	emit := func(d Delivery, kind, body string, want ...Consequence) {
		t.Helper()
		d.Commit = oid
		f := cmdkernel.Effect{Kind: kind, After: cmdkernel.Target{ObjectIDs: []string{oid}}}
		if body != "" {
			feature.BodyFact.Set(&f.After, &feature.BodySummary{Kind: body})
		}
		var got []Consequence
		d.Project(f, feature.PublishedPage(f), func(id string) bool { return id == "registered" }, func() bool { return false }, func(c Consequence) { got = append(got, c) })
		if !slices.Equal(got, want) {
			t.Fatalf("%s/%s got %v, want %v", kind, body, got, want)
		}
	}
	emit(Delivery{SingleSelection: true, Kind: pagekind.Revision}, "history.selection.applied", "", PushDestination, RememberSelection, RememberPage)
	emit(Delivery{}, "history.selection.applied", "", PushDestination)
	emit(Delivery{Pair: true}, "history.detail.ready", "", ReconcileReading, RememberComparison)
	emit(Delivery{Kind: pagekind.File, FixedFile: true}, "page.rebuilt", "", PushDestination, RememberCommit, RememberReading)
	emit(Delivery{Kind: pagekind.Revision, ScopedRead: true}, "page.created", "", PushDestination, RememberPage)
	emit(Delivery{}, "page.activated", "", PushDestination, RememberReading)
	emit(Delivery{}, "repository.activated", "", PushDestination, RememberRepository)
	emit(Delivery{}, "repository.installed", "", PushDestination)
	emit(Delivery{}, "repository.worktree.applied", "", PushDestination, RememberWorktree)
	emit(Delivery{}, "navigation.applied", "", ReconcileReading)
	emit(Delivery{}, "tag.loaded", "", ReconcileReading, RememberPage)
	emit(Delivery{}, "page.body.ready", "", PushDestination)
	emit(Delivery{Kind: pagekind.File}, "page.body.ready", "history", PushDestination, RememberPage, BookmarkFile, BookmarkCommit)
	emit(Delivery{Command: "comparison.swap"}, "page.body.ready", "detail", PushDestination, RememberComparison)
	emit(Delivery{Kind: pagekind.Search}, "page.body.ready", "search", PushDestination, RememberPage)
	for _, id := range []string{"navigation.back", "navigation.forward", "page.refresh", "registered"} {
		emit(Delivery{Command: id}, "page.body.ready", "history", ReconcileWindow)
	}
	emit(Delivery{PassiveSource: true}, "page.body.ready", "history", ReconcileWindow)
	emit(Delivery{History: true}, "page.restored", "")
	emit(Delivery{}, "page.restored", "", ReconcileReading)
	tgt := cmdkernel.Target{Owner: cmdkernel.Owner{RepoIdentity: "owner", PageID: "page"}, DestinationPageID: "destination"}
	if v := feature.PublishedPage(cmdkernel.Effect{After: tgt}).Address; v.PageID != "destination" || v.RepoIdentity != "owner" {
		t.Fatal(v)
	}
	feature.LifecycleFact.Set(&tgt, &feature.LifecycleSummary{Repository: "repo", PageID: "operation", Location: "installed"})
	if v := feature.PublishedPage(cmdkernel.Effect{After: tgt}).Address; v.PageID != "operation" || v.RepoIdentity != "repo" {
		t.Fatal(v)
	}
	feature.WorkspaceFact.Set(&tgt, &feature.WorkspaceSummary{ActivePage: "active"})
	if v := feature.PublishedPage(cmdkernel.Effect{After: tgt}).Address; v.PageID != "active" || v.Worktree != "" {
		t.Fatal(v)
	}
	if InstalledRepository(cmdkernel.Effect{Kind: "repository.installed", After: tgt}) != "installed" || InstalledRepository(cmdkernel.Effect{Kind: "navigation.applied", After: tgt}) != "" {
		t.Fatal("wrong repository effect")
	}
}

func TestNavigatorEffectNeedsSameSourceAndFocus(t *testing.T) {
	current := func() int { return 3 }
	for _, tc := range []struct {
		v    Visibility[int]
		want bool
	}{
		{Visibility[int]{}, true}, {Visibility[int]{Locate: true, Activate: true, Start: 2}, false},
		{Visibility[int]{Catalog: true, CatalogStart: 3}, true}, {Visibility[int]{Catalog: true, CatalogStart: 3, Canceled: true}, false},
		{Visibility[int]{Command: "worktree.activate", Start: 3}, false}, {Visibility[int]{Command: "repo.open", Start: 3}, true},
		{Visibility[int]{Command: "page.refresh", Start: 3, Activate: true}, true}, {Visibility[int]{Scope: true, Start: 2, Activate: true}, false},
	} {
		if tc.v.Visible(current) != tc.want {
			t.Fatal(tc)
		}
	}
	r := &gitread.Repo{Path: "tree"}
	key := cmdkernel.Owner{RepoIdentity: r.Identity(), Worktree: r.Path, SourceID: "here", PageID: "wanted"}
	run := func(k cmdkernel.Owner) (int, int) {
		return EffectPage(k, 2, func(i int) (int, int) {
			if i == 0 {
				return 1, 0
			}
			return 2, 2
		}, func(o, i int) (int, string, *gitread.Repo) {
			if i == 0 {
				return 1, "other", r
			}
			return 2, "wanted", r
		}, func(string) (string, bool) { return "here", true })
	}
	if s, p := run(key); s != 2 || p != 2 {
		t.Fatal(s, p)
	}
	if s, p := EffectPage(key, 2, func(i int) (int, int) { return i + 1, 1 },
		func(o, i int) (int, string, *gitread.Repo) { return o, "wanted", r },
		func(string) (string, bool) { return "here", true }); s != 0 || p != 0 {
		t.Fatal("ambiguous address followed tab order", s, p)
	}
	key.Worktree = "other"
	if s, p := run(key); s != 0 || p != 0 {
		t.Fatal("wrong worktree")
	}
	key.Worktree = r.Path
	key.SourceID = "gone"
	if s, p := run(key); s != 0 || p != 0 {
		t.Fatal("stale source")
	}
	if s, p := run(cmdkernel.Owner{}); s != 0 || p != 0 {
		t.Fatal("empty address")
	}
	oid := strings.Repeat("a", 40)
	co := gitread.Commit{OID: oid, Message: "line"}
	c, b := CommitVisit[int, int](1, r, co, "branch", "refs/heads/main")
	if c.Title != "main" || b.Kind != "commit" || b.Target != oid || b.Label != "line" {
		t.Fatal(c, b)
	}
	if b := FileBookmark(pagekind.File, "old", "current", "path", 1, func(int) string { return oid }); b.Target != oid || b.Path != "path" {
		t.Fatal(b)
	}
	pair := gitread.Comparison{Old: oid, New: oid}
	if !ExplicitComparison("compare-commits", pair) || ExplicitComparison("other", pair) {
		t.Fatal("comparison")
	}
	if p, ok := ComparisonPage(pagekind.Compare, gitread.Comparison{}, 1, nil); !ok || p != 1 {
		t.Fatal(p, ok)
	}
	if _, ok := ComparisonPage(pagekind.History, gitread.Comparison{}, 1, nil); ok {
		t.Fatal("moving endpoints")
	}
	if p, ok := ComparisonPage(pagekind.History, pair, 1, func(int) int { return 2 }); !ok || p != 2 {
		t.Fatal(p, ok)
	}
}
