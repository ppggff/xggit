package pages

import (
	"slices"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestRequestFactsRespectCatalogOrderAndLifetime(t *testing.T) {
	state := &feature.LifecycleSummary{Phase: "started"}
	presentation := &feature.PresentationSummary{}
	owner := cmdkernel.Owner{PageID: "owner"}
	facts := RequestFacts{Artifact: "artifact"}
	got := facts.Target(owner, state, presentation)
	if got.Owner != owner || got.Revision != "artifact" || feature.PresentationFact.In(got) != presentation || feature.LifecycleFact.In(got) != state {
		t.Fatal(got)
	}
	panel := &feature.PanelSummary{}
	facts.Message = &cmdkernel.Target{Revision: "message", Facts: cmdkernel.Facts{feature.PanelFact.Of(panel)}}
	got = facts.Target(owner, state, presentation)
	if got.Revision != "message" || feature.PanelFact.In(got) != panel {
		t.Fatal(got)
	}
	facts.Source = &cmdkernel.Target{Revision: "source"}
	if facts.Target(owner, state, presentation).Revision != "source" {
		t.Fatal("source not preferred")
	}
	facts.Write = &cmdkernel.Target{Revision: "write"}
	got = facts.Target(owner, state, presentation)
	if got.Revision != "write" || feature.PanelFact.In(got) != nil || feature.LifecycleFact.In(got) != state || feature.PresentationFact.In(got) != nil || len(facts.Write.Facts) != 0 {
		t.Fatal(got)
	}
}
func TestLifecycleReadingsAndActivationAreFenced(t *testing.T) {
	for n := range 8 {
		if MayPublish(n&1 != 0, n&2 != 0, n&4 != 0) != (n != 0) {
			t.Fatal(n)
		}
	}
	r := Reading{ID: "p", Related: "related", Included: 5, ComparisonRevision: "base", QueryPath: "fallback", Kind: pagekind.History}
	if got := r.Describe(feature.LifecycleSummary{Phase: "created", References: 12}); got.Revision != "related" || got.References != 5 || got.Path != "fallback" || got.PageID != "p" {
		t.Fatal(got)
	}
	if got := r.Describe(feature.LifecycleSummary{References: 12}); got.Revision != "base" || got.References != 12 {
		t.Fatal(got)
	}
	r.Kind, r.Path, r.Revision = pagekind.Working, "actual", "oid"
	if got := r.Describe(feature.LifecycleSummary{}); got.Revision != "WORKTREE" || got.Path != "actual" {
		t.Fatal(got)
	}
	f := SelectionFence{Revision: 2}
	if !f.Matches(2, nil) || f.Matches(1, nil) {
		t.Fatal("revision")
	}
	f.Result = "before"
	if f.Matches(3, nil) || f.Matches(2, func() string { return "after" }) || !f.Matches(2, func() string { return "before" }) {
		t.Fatal("result token")
	}
	jobs := FocusJobs{1, 2, 3}
	yes := func() bool { return true }
	if jobs.MayActivate(false, nil, nil) || jobs.MayActivate(true, func() bool { return false }, nil) || !jobs.MayActivate(true, yes, func() FocusJobs { return jobs }) {
		t.Fatal("focus")
	}
	for _, v := range []FocusJobs{{4, 2, 3}, {1, 3, 3}, {1, 2, 4}} {
		if jobs.MayActivate(true, yes, func() FocusJobs { return v }) {
			t.Fatal(v)
		}
	}
}
func TestReadJobRequiresTheOriginalSourceAndQuery(t *testing.T) {
	root := cmdkernel.Guard{Owner: cmdkernel.Owner{SourceID: "s", RepoIdentity: "r", Worktree: "w", PageID: "p"}, SourceEpoch: 7, PageIncarnation: 8}
	job := ReadJob{Name: "history", Operation: "load-history", Generation: 4}
	page := JobPage{Kind: pagekind.History, Revision: "abc", QueryPath: "filter", Path: "file"}
	got, ok := job.Guard(root, &root, &page)
	if !ok || got.Owner != root.Owner || got.PageIncarnation != 8 || got.SourceEpoch != 7 || !slices.Equal(got.Requests, []cmdkernel.RequestFence{{Lane: "lifecycle-job", Generation: 4}, {Lane: "history-target:history:filter"}}) {
		t.Fatal(got)
	}
	page.Revision = "detail-arrived"
	if now, _ := job.Guard(root, &root, &page); !got.Matches(now) {
		t.Fatal("completed detail invalidated staged history")
	}
	page.QueryPath = "changed"
	if now, _ := job.Guard(root, &root, &page); got.Matches(now) {
		t.Fatal("query was replaced")
	}
	if s, ok := job.Guard(root, &root, nil); !ok || s.Owner.PageID != "" || s.PageIncarnation != 0 || len(s.Requests) != 1 {
		t.Fatal(s)
	}
	for _, change := range []func(*cmdkernel.Guard){
		func(g *cmdkernel.Guard) { g.SourceEpoch = 0 }, func(g *cmdkernel.Guard) { g.SourceEpoch++ },
		func(g *cmdkernel.Guard) { g.Owner.SourceID = "other" }, func(g *cmdkernel.Guard) { g.Owner.RepoIdentity = "other" }, func(g *cmdkernel.Guard) { g.Owner.Worktree = "other" },
	} {
		live := root
		change(&live)
		if guard, valid := job.Guard(root, &live, &page); valid || guard.Owner.PageID != "unavailable" {
			t.Fatal(guard, live)
		}
	}
	job.Application = true
	if g, ok := job.Guard(cmdkernel.Guard{}, nil, nil); !ok || len(g.Requests) != 1 {
		t.Fatal(g)
	}
	got, ok = job.Guard(cmdkernel.Guard{}, &root, &page)
	if !ok || got.Owner != (cmdkernel.Owner{}) || len(got.Requests) != 4 || got.Requests[1].Lane != "source:srw" || got.Requests[1].Generation != 7 || got.Requests[2].Lane != "page:p" || got.Requests[2].Generation != 8 {
		t.Fatal(got)
	}
	if original, ok := job.Origin(false, false, nil); !ok || original {
		t.Fatal("application job")
	}
	job.Application = false
	if original, ok := job.Origin(false, false, nil); !ok || !original {
		t.Fatal("known owner")
	}
	job.Name = "recent-page"
	if original, ok := job.Origin(true, true, func() bool { return false }); ok || original {
		t.Fatal("moved focus")
	}
	if original, ok := job.Origin(true, true, func() bool { return true }); !ok || !original {
		t.Fatal("recent origin")
	}
}
func TestReadJobBindsTheDisplayedContentForFileReads(t *testing.T) {
	root := cmdkernel.Guard{SourceEpoch: 1, PageIncarnation: 2}
	page := JobPage{Kind: pagekind.History, Revision: "abc", Path: "file", Comparison: gitread.Comparison{New: "abc"}, Side: 1}
	job := ReadJob{Name: "file", Generation: 1}
	read := func(p JobPage) cmdkernel.Guard {
		g, ok := job.Guard(root, &root, &p)
		if !ok {
			t.Fatal(p)
		}
		return g
	}
	guard := read(page)
	if len(guard.Requests) != 3 || guard.Requests[1].Lane != "page-target:history:abc" {
		t.Fatal(guard)
	}
	for _, change := range []func(*JobPage){
		func(p *JobPage) { p.Revision = "new" }, func(p *JobPage) { p.Path = "moved" }, func(p *JobPage) { p.Comparison.Old = "old" },
		func(p *JobPage) { p.Mode++ }, func(p *JobPage) { p.Side++ }, func(p *JobPage) { p.Parent++ },
	} {
		next := page
		change(&next)
		if guard.Matches(read(next)) {
			t.Fatalf("stale content: %+v", next)
		}
	}
}

func TestRepositoryJobRemovesOnlyThePageIdentity(t *testing.T) {
	g := cmdkernel.Guard{SourceEpoch: 42, PageIncarnation: 7, Owner: cmdkernel.Owner{PageID: "page"}, Requests: []cmdkernel.RequestFence{{Lane: "job", Generation: 9}}}
	v := RepositoryGuard(g, "common", "work", "source")
	if v.Owner != (cmdkernel.Owner{RepoIdentity: "common", Worktree: "work", SourceID: "source"}) || v.PageIncarnation != 0 || v.SourceEpoch != 42 || len(v.Requests) != 1 || v.Requests[0].Generation != 9 || g.PageIncarnation != 7 || g.Owner.PageID != "page" {
		t.Fatal(v)
	}
}

func TestOpeningActionPriorityAndControl(t *testing.T) {
	for _, tc := range []struct {
		v       Opening
		action  string
		control bool
	}{
		{Opening{}, "history", false}, {Opening{Side: true}, "side", false}, {Opening{File: true}, "history", true}, {Opening{Catalog: true}, "history", true}, {Opening{Side: true, Message: true}, "open-message", true},
	} {
		looked := false
		name, control := tc.v.Invocation("history", func() string { looked = true; return "side" })
		if name != tc.action || control != tc.control || looked != tc.v.Side {
			t.Fatal(tc, name, control)
		}
	}
}
