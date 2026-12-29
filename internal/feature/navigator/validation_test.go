package navigator

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestNavigatorValidationRechecksOwnerPageAndReference(t *testing.T) {
	repo := &gitread.Repo{Common: "repo", Path: "tree"}
	owner := OwnerView[int]{Repository: repo, Pages: slices.All([]int{7}), Refs: []gitread.Ref{{Kind: "tag", Name: "target"}}, Worktrees: []gitread.Worktree{{Path: "tree"}}}
	live := LiveTargets[int, int]{Sessions: slices.All([]int{1, 2}), Current: func() int { return 1 }, Read: func(int) OwnerView[int] { return owner },
		Source: func(string) (string, bool) { return "origin", true }, Identity: func(int) PageIdentity { return PageIdentity{Key: "oid", Path: "path"} },
		Recent: func(o int, id string) error {
			if o == 2 && id == "valid" {
				return nil
			}
			return errors.New("stale")
		}, Text: original}
	for _, v := range []item{{}, {Kind: "repo", Owner: 2}, {Kind: "commit", Owner: 1}, {Kind: "worktree", Owner: 1, Target: "tree"}, {Kind: "tag", Owner: 1, Target: "target"},
		{Kind: "page", Owner: 2, Page: 7, Common: repo.Identity(), Worktree: "tree", SourceID: "origin", Target: "oid", Path: "path"},
		{Kind: "page", Owner: 2, RecentID: "valid"}} {
		if err := v.Validate(live); err != nil {
			t.Fatal(v, err)
		}
	}
	for _, v := range []item{{Disabled: "disabled"}, {Kind: "repo", Owner: 3}, {Kind: "commit", Owner: 2}, {Kind: "commit", Owner: 1, Common: "other"},
		{Kind: "page", Owner: 2, Page: 8}, {Kind: "page", Owner: 2, RecentID: "gone"}, {Kind: "page", Owner: 2, Page: 7, SourceID: "changed"},
		{Kind: "page", Owner: 2, Page: 7, Common: "other"}, {Kind: "page", Owner: 2, Page: 7, Target: "oid", Path: "other"},
		{Kind: "branch", Owner: 1, Target: "target"}, {Kind: "worktree", Owner: 1, Target: "moved"}} {
		if v.Validate(live) == nil {
			t.Fatal("stale candidate accepted", v)
		}
	}
	owner.Unavailable = true
	if (item{Kind: "commit", Owner: 1}).Validate(live) == nil || (item{Kind: "page", Owner: 2, Page: 7}).Validate(live) != nil {
		t.Fatal("unavailable owner")
	}
	if ContextFor[int](0, nil).present() {
		t.Fatal("zero context")
	}
	if c := ContextFor(1, func(int) (*gitread.Repo, bool) { return repo, true }); c.Owner != 1 || c.Common != repo.Identity() || !c.Unavailable || c.Worktree != "tree" {
		t.Fatal(c)
	}
}

func TestNavigatorVisitOnlyFollowsConfirmedReading(t *testing.T) {
	oid := strings.Repeat("a", 40)
	repo := &gitread.Repo{Path: "path"}
	for _, v := range []LoadedReading{{PrimaryBusy: true}, {DetailError: "error"}, {Kind: pagekind.Tag}, {Kind: pagekind.Blame}, {Kind: pagekind.Revision}, {Kind: pagekind.History, Commit: "HEAD"}} {
		if _, ok := LoadedCandidate(v, 1, 2); ok {
			t.Fatal("incomplete reading", v)
		}
	}
	co, ok := LoadedCandidate(LoadedReading{Kind: pagekind.History, Commit: oid, Rows: 1, Subject: "title", Repository: repo}, 1, 2)
	if !ok || co.Page != 0 || co.Kind != "commit" || co.Target != oid || co.Recordable(true) {
		t.Fatal(co)
	}
	p := WaitingFor(co)
	unchanged, _, ok := p.Consume(1, "commit", "another", "path")
	if ok || unchanged != p {
		t.Fatal("unrelated arrival")
	}
	next, done, ok := p.Consume(1, "commit", oid, "path")
	if _, waiting := next.Current(); waiting || !ok || done != co {
		t.Fatal("delivery lost", next, done, ok)
	}
	source := func(at string) (string, bool) { return "source/" + at, true }
	if rec, ok := co.Visit(nil, func(int) string { return "location" }, source); !ok || rec.SourceID != "source/location" || rec.Target != oid {
		t.Fatal(rec)
	}
	page, ok := LoadedCandidate(LoadedReading{Kind: pagekind.Blame, BlameShown: true, Repository: repo}, 1, 2)
	if !ok || page.Page != 2 {
		t.Fatal(page)
	}
	if _, ok = page.Visit(func(int) VisitedPage { return VisitedPage{} }, nil, source); ok {
		t.Fatal("missing identity")
	}
	if _, ok = (item{Kind: "command"}).Visit(nil, nil, nil); ok {
		t.Fatal("command became recent")
	}
	rec, ok := page.Visit(func(int) VisitedPage {
		return VisitedPage{Kind: pagekind.Blame, Identity: PageIdentity{Key: oid, Path: "main.go"}, Location: "resolved", Worktree: "tree"}
	}, nil, source)
	if !ok || rec.PageKind != pagekind.Blame || rec.Target != oid || rec.SourceID != "source/resolved" || rec.Worktree != "tree" || rec.Path != "main.go" {
		t.Fatal(rec)
	}
}
