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
			if entry.owner == owner && !entry.result.More {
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
	if hit, ok := memo.lookup(ctx, repo, stamp, paged); !ok || !hit.Index.HasPackedIDs() || !hit.More || !gitread.EqualCommitWindows(hit.Commits, full.Commits[:200]) {
		t.Fatal("wrong first page hit")
	}
	different := paged
	different.Query.Limit = 199
	if _, ok := memo.lookup(ctx, repo, stamp, different); ok {
		t.Fatal("count mismatch returned a hit")
	}
	explicit := paged
	explicit.Compact = false
	if _, ok := memo.lookup(ctx, repo, stamp, explicit); ok {
		t.Fatal("summary used for an explicit full-text page")
	}
	if len(pool.entries) != 3 || pool.entries[1].owner != peer || pool.entries[0].packed == nil || !pool.entries[2].result.More {
		t.Fatal("cache did not keep only the latest two local windows")
	}
	if out, e := exec.Command("git", "-C", repo.Path, "branch", "changed").CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	if _, ok := memo.lookup(ctx, repo, repo.MessageHistoryStamp(ctx), paged); ok {
		t.Fatal("accepted changed source for cached page")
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
	if _, ok := memo.lookup(cancelCtx, repo, stamp, paged); ok {
		t.Fatal("canceled partial hit")
	}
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
	// A hit on the partial scope must also compact the full branch that
	// is leaving the screen. It must not insert a duplicate or displace a peer.
	paged.Previous.Commits = hit.Commits
	again, more, err := memo.First(nextCtx, repo, paged, "")
	if err != nil || more != nil || !again.More || again.Index.Binding() != binding || &again.Commits[0] != &prefix.Commits[0] || current(memo).packed == nil || len(pool.entries) != 3 || pool.entries[0].owner != peer {
		t.Fatal("cached return lost binding, layout or cache isolation", err)
	}
	if !again.Index.HasPackedIDs() || again.Index.Position(full.Commits[1634].OID) != 1634 {
		t.Fatal("lost deep traversal")
	}
	paged.Index = again.Index
	paged.Previous = PreviousWindow{}
	paged.Anchors = []string{full.Commits[1634].OID}
	extended, err := ReadWindow(nextCtx, repo, paged)
	if err != nil || !extended.More || extended.Start != 0 || !gitread.EqualCommitWindows(extended.Commits, full.Commits[:1635]) {
		t.Fatal("lost restored position", err)
	}
	paged.Anchors = nil
	paged.Query.Skip = 200
	paged.Prefix = again.Commits
	extra, err := ReadWindow(nextCtx, repo, paged)
	if err != nil || !extra.More || extra.Index != again.Index || !gitread.EqualCommitWindows(extra.Commits, full.Commits[:400]) {
		t.Fatal("incorrect next page", err)
	}
	paged.All = true
	paged.Query.Skip = 400
	paged.Prefix = extra.Commits
	rest, err := ReadWindow(nextCtx, repo, paged)
	if err != nil || rest.More || !gitread.EqualCommitWindows(rest.Commits, full.Commits) {
		t.Fatal("incorrect complete traversal", err)
	}
	memo.Close()
	if len(pool.entries) != 1 || pool.entries[0].owner != peer {
		t.Fatal("closed window retained")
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
