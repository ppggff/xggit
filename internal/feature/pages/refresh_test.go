package pages

import (
	"strings"
	"testing"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func TestRefreshChecksLocalAndPendingBeforeRepositoryDiscovery(t *testing.T) {
	p := NewState("", "", pagekind.History)
	if p.RefreshStep(false) != RefreshRepository || p.RefreshStep(true) != DeferRefresh || p.WithKind(pagekind.Todo).RefreshStep(true) != RefreshLocal {
		t.Fatal("first step")
	}
	if RepositoryRefresh(true, nil) != ReopenRepository || RepositoryRefresh(false, func() bool { return true }) != ResumeSnapshot || RepositoryRefresh(false, func() bool { return false }) != RefreshRepository {
		t.Fatal("source")
	}
	before := feature.LifecycleSummary{Phase: "reading", PageID: "p"}
	if after := DeferredRefresh(before); after.Phase != "refresh-deferred" || after.PageID != "p" || before.Phase != "reading" {
		t.Fatal(after)
	}
	repo := historyread.Repository{Refs: make([]gitread.Ref, 2), Worktrees: make([]gitread.Worktree, 3), Stashes: make([]gitread.Ref, 4)}
	if v := Refreshed(before, repo); v.References != 2 || v.Worktrees != 3 || v.Stashes != 4 || v.PageID != "p" {
		t.Fatal(v)
	}
}
func TestDetailRefreshKeepsOriginalFileAndIncompleteRestoreFallback(t *testing.T) {
	p := NewState("", "", pagekind.Compare).WithComparison(gitread.Comparison{New: "WORKTREE"}).WithPath("fallback")
	if v := p.RefreshDetail(false); !v.Single || v.File.Path != "fallback" || p.File().Path != "" {
		t.Fatal(v)
	}
	if v := p.WithFile(gitread.File{Path: "actual", OldPath: "old"}).RefreshDetail(false); !v.Single || v.File.Path != "actual" || v.File.OldPath != "old" {
		t.Fatal(v)
	}
	if v := p.WithScope("all").RefreshDetail(false); v.Single || v.Reopen != "fallback" {
		t.Fatal(v)
	}
	if v := p.WithKind(pagekind.File).RefreshDetail(false); v.Single || v.Reopen != "fallback" {
		t.Fatal(v)
	}
	if v := p.WithKind(pagekind.File).RefreshDetail(true); !v.Single {
		t.Fatal("module")
	}
}
func TestOpeningPlansKeepTheAddressedFileAndInitialDraft(t *testing.T) {
	if _, ok := OpenFile("abc", "a", pagekind.File); ok {
		t.Fatal("abbreviation")
	}
	rev := strings.Repeat("a", 40)
	base := gitread.Query{Tips: []string{"prior"}, Kind: "kind"}
	for _, k := range []pagekind.Kind{pagekind.File, pagekind.Blame} {
		open, ok := OpenFile(rev, "dir/f", k)
		q := open.Query(base)
		if !ok || open.History != (k == pagekind.File) || open.Title != string(k)+" · f" || open.Recent.Label != string(k)+" · dir/f" || open.Recent.Target != rev || open.Recent.Path != "dir/f" || len(q.Tips) != 1 || q.Tips[0] != rev || base.Tips[0] != "prior" || q.Kind != "kind" {
			t.Fatal(open, q)
		}
		if k == pagekind.File && q.Path != "dir/f" || k == pagekind.Blame && q.Path != "" {
			t.Fatal(q)
		}
	}
	if v := OpenSearch("rev", "needle", true); v.Title != "搜索 · needle" || v.Revision != "rev" || v.Draft.Text() != "needle" || !v.Draft.Regexp() || v.Draft.Kind() != historyread.NewDraft().Kind() {
		t.Fatal(v)
	}
	parts := []gitread.Comparison{{Old: "first"}, {Old: "second"}}
	if v := OpenStash(rev, parts, func(s string) string { return s[:2] }); v.Title != "Stash · aa" || v.Initial != parts[0] {
		t.Fatal(v)
	}
}
