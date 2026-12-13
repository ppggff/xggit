package historyread

import (
	"context"
	"os/exec"
	"slices"
	"sync"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

func TestPagedScopeCompactsOnlyItsInactiveBranch(t *testing.T) {
	ctx := t.Context()
	repo := localBranchHistoryFixture(t, LargeBranchCommits+25)
	q := gitread.Query{Tips: []string{repo.Head}, Limit: 200}
	all := WindowRequest{Query: q, AutoLimit: -1, Compact: true, ShareCommits: true}
	full, err := ReadWindow(ctx, repo, all)
	if err != nil || full.More || len(full.Commits) != LargeBranchCommits+25 || !full.Commits[0].SummaryOnly {
		t.Fatal("missing complete traversal", err)
	}
	stamp := repo.MessageHistoryStamp(ctx)
	if stamp == "" {
		t.Fatal("expected a cacheable source")
	}
	// Use the same graph-free representation as a large cached layout without
	// needing a huge Git fixture.
	stored := full
	stored.Graph = graph.Layout{}
	var pool BranchBudget
	memo, peer := pool.NewSession(), pool.NewSession()
	memo.remember(ctx, repo, stamp, stored, true)
	peer.remember(ctx, repo, stamp, stored, true)
	charge := pool.entries[0].bytes
	current := func(owner *BranchWindows) branchWindow {
		t.Helper()
		for _, entry := range pool.entries {
			if entry.owner == owner {
				return entry
			}
		}
		t.Fatal("no entry")
		return branchWindow{}
	}
	memo.compactPrevious(ctx, repo, "changed", full.Commits)
	memo.compactPrevious(ctx, repo, stamp, slices.Clone(full.Commits))
	if current(memo).packed != nil {
		t.Fatal("unrelated window compacted")
	}
	paged := all
	paged.AutoLimit = LargeBranchCommits
	paged.Previous = PreviousWindow{Commits: full.Commits, Positions: full.Graph.PublishedCommitIndex(full.Commits)}
	prefix, pending, err := memo.First(ctx, repo, paged, "")
	if err != nil || pending != nil || !prefix.More || len(prefix.Commits) != 200 || !gitread.EqualCommitWindows(prefix.Commits, full.Commits[:200]) {
		t.Fatal("paging changed the prefix", err)
	}
	cold := current(memo)
	if cold.packed == nil || cold.result.Commits != nil || cold.bytes != charge || current(peer).packed != nil || pool.entries[0].owner != memo {
		t.Fatal("wrong owner, retained records or changed budget")
	}
	if _, ok := memo.lookup(ctx, repo, stamp, paged); ok {
		t.Fatal("full hit used for different limit")
	}
	if out, e := exec.Command("git", "-C", repo.Path, "branch", "changed").CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	if _, ok := memo.lookup(ctx, repo, repo.MessageHistoryStamp(ctx), all); ok {
		t.Fatal("accepted changed source")
	}
	if out, e := exec.Command("git", "-C", repo.Path, "branch", "-D", "changed").CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	if repo.MessageHistoryStamp(ctx) != stamp {
		t.Fatal("source did not return")
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, ok := memo.lookup(cancelCtx, repo, stamp, all); ok || current(memo).packed == nil {
		t.Fatal("cancellation published a hit")
	}
	private := all
	private.ShareCommits = false
	copy, err := memo.Read(ctx, repo, private)
	if err != nil || !gitread.EqualCommitWindows(copy.Commits, full.Commits) || current(memo).packed == nil {
		t.Fatal("invalid writable hit", err)
	}
	copy.Commits[0].Message = "changed"
	copy.Commits[0].Parents[0] = "changed"
	binding := gitread.NewBinding(gitread.Executor{})
	nextCtx := gitread.WithBinding(ctx, binding)
	first, waiting, err := memo.First(nextCtx, repo, all, full.Commits[1500].OID)
	if err != nil || waiting == nil || first.Start == 0 || first.Index.Binding() != binding || !gitread.EqualCommitWindows(first.Commits, full.Commits[first.Start:first.Start+200]) {
		t.Fatal("lost warm cursor or execution", err)
	}
	hit, err := waiting.Complete(nextCtx, repo, all)
	if err != nil || hit.Index.Binding() != binding || !gitread.EqualCommitWindows(hit.Commits, full.Commits) || len(hit.Graph.Rows) != len(full.Graph.Rows) {
		t.Fatal("bad cache expansion", err)
	}
	if e := current(memo); e.packed != nil || &e.result.Commits[0] != &hit.Commits[0] || e.bytes != charge {
		t.Fatal("cache duplicated a newly published result")
	}
}
func TestConcurrentPackedBranchRetirement(t *testing.T) {
	ctx := t.Context()
	repo := localBranchHistoryFixture(t, LargeBranchCommits+1)
	all := WindowRequest{Query: gitread.Query{Tips: []string{repo.Head}}, All: true, Compact: true, ShareCommits: true}
	initial, err := ReadWindow(ctx, repo, all)
	if err != nil {
		t.Fatal(err)
	}
	initial.Graph = graph.Layout{}
	stamp := repo.MessageHistoryStamp(ctx)
	var budget BranchBudget
	h, peer := budget.NewSession(), budget.NewSession()
	h.remember(ctx, repo, stamp, initial, true)
	peer.remember(ctx, repo, stamp, initial, true)
	h.compactPrevious(ctx, repo, stamp, initial.Commits)
	if len(budget.entries) != 2 || budget.entries[0].packed == nil {
		t.Fatal("missing compact entry")
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 12 {
				hit, ok := h.lookup(ctx, repo, stamp, all)
				if !ok {
					return
				}
				if !gitread.EqualCommitWindows(hit.Commits, initial.Commits) {
					t.Error("stale or partial records")
					return
				}
				h.compactPrevious(ctx, repo, stamp, hit.Commits)
			}
		})
	}
	wg.Go(func() { h.Close() })
	wg.Wait()
	if len(budget.entries) != 1 || budget.entries[0].owner != peer || budget.entries[0].packed != nil {
		t.Fatal("closed entry revived or other cache modified")
	}
}
