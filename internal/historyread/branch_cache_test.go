package historyread

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"xggit/internal/gitread"
)

func TestBranchBudgetBoundsAllSessionsAndRetiresOwners(t *testing.T) {
	var budget BranchBudget
	a, b, c := budget.NewSession(), budget.NewSession(), budget.NewSession()
	const quarter = branchWindowBytes / 4
	check := func(want ...string) {
		t.Helper()
		var got []string
		total := 0
		for _, entry := range budget.entries {
			got = append(got, entry.stamp)
			total += entry.bytes
		}
		if !reflect.DeepEqual(got, want) || total > branchWindowBytes {
			t.Fatalf("entries %v (%d bytes), want %v", got, total, want)
		}
	}
	b.store(branchWindow{stamp: "b", bytes: quarter})
	a.store(branchWindow{stamp: "a1", bytes: quarter})
	a.store(branchWindow{stamp: "a2", bytes: quarter})
	a.store(branchWindow{stamp: "a3", bytes: quarter})
	check("b", "a2", "a3")
	c.store(branchWindow{stamp: "c", bytes: quarter * 3})
	check("a3", "c")
	a.store(branchWindow{stamp: "too large", bytes: branchWindowBytes + 1})
	check("a3", "c")
	c.Close()
	c.store(branchWindow{stamp: "late", bytes: quarter})
	c.Close()
	check("a3")
	a.Close()
	check()
}

func TestBranchBudgetConcurrentCloseRejectsLateResults(t *testing.T) {
	var budget BranchBudget
	s := budget.NewSession()
	peer := budget.NewSession()
	peer.store(branchWindow{stamp: "peer", bytes: 1})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				s.store(branchWindow{stamp: "old", bytes: 1})
				s.lookup(t.Context(), nil, "other", WindowRequest{})
			}
		})
	}
	s.Close()
	wg.Wait()
	if len(budget.entries) != 1 || budget.entries[0].owner != peer {
		t.Fatal("late write resurrected a closed session or removed its peer")
	}
}

func TestBranchWindowsValidateSourceAndKeepNewExecutionBinding(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		g := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=QA", "-c", "user.email=qa@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := g.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("init", "-q", "-b", "main")
	git("commit", "--allow-empty", "-qm", "first")
	git("commit", "--allow-empty", "-qm", "second")
	ctx := context.Background()
	repo, err := gitread.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	req := WindowRequest{Query: gitread.Query{Tips: []string{repo.Head}, Limit: 1}}
	var budget BranchBudget
	memo := budget.NewSession()
	first, err := memo.Read(ctx, repo, req)
	if err != nil || len(first.Commits) != 1 {
		t.Fatal(err)
	}
	stamp := repo.MessageHistoryStamp(ctx)
	other := budget.NewSession()
	if _, ok := other.lookup(ctx, repo, stamp, req); ok {
		t.Fatal("a different session borrowed a cached traversal")
	}
	other.store(branchWindow{stamp: "older", bytes: 1})
	newBinding := gitread.NewBinding(gitread.Executor{})
	next := gitread.WithBinding(ctx, newBinding)
	second, ok := memo.lookup(next, repo, stamp, req)
	if !ok || second.Index.Binding() != newBinding || first.Index.Binding() == newBinding || !reflect.DeepEqual(first.Graph, second.Graph) {
		t.Fatal("binding or graph reuse failed")
	}
	if budget.entries[len(budget.entries)-1].owner != memo {
		t.Fatal("validated hit did not update global recency")
	}
	hit, err := memo.Read(next, repo, req)
	if err != nil {
		t.Fatal(err)
	}
	hit.Commits[0].Message = "changed hit"
	first.Commits[0].Parents[0] = "changed original"
	if len(hit.Graph.Rows) > 0 {
		if hit.Graph.Rows[0].Commit != &hit.Commits[0] || hit.Graph.Rows[0].Commit == second.Graph.Rows[0].Commit {
			t.Fatal("cached row still refers to an earlier window")
		}
		hit.Graph.Rows[0].SetColorKey("changed graph")
	}
	again, err := memo.Read(ctx, repo, req)
	if err != nil || again.Commits[0].Message == "changed hit" || again.Commits[0].Parents[0] == "changed original" || again.Graph.Rows[0].ColorKey() == "changed graph" {
		t.Fatal("cached history aliases a caller", err)
	}
	req.All = true
	if _, ok := memo.lookup(ctx, repo, stamp, req); ok {
		t.Fatal("partial page reused for all")
	}
	full, err := memo.Read(next, repo, req)
	if err != nil || len(full.Commits) != 2 || full.More {
		t.Fatal("wrong full traversal", err)
	}
	// Sharing is opt-in on both the write and read sides. A hit must
	// preserve the current execution binding, never a previous caller's.
	shared := budget.NewSession()
	immutable := req
	immutable.ShareCommits = true
	published, err := shared.Read(ctx, repo, immutable)
	if err != nil || len(published.Graph.Rows) != 2 {
		t.Fatal("missing published window", err)
	}
	published.Foldable["local"] = true
	againShared, err := shared.Read(next, repo, immutable)
	if err != nil || againShared.Index.Binding() != newBinding || &againShared.Commits[0] != &published.Commits[0] ||
		&againShared.Graph.Rows[0] != &published.Graph.Rows[0] || againShared.Foldable["local"] {
		t.Fatal("shared window lost binding, duplicated records or shared mutable choices", err)
	}
	writable, err := shared.Read(ctx, repo, req)
	if err != nil || len(writable.Graph.Rows) != 2 {
		t.Fatal(err)
	}
	writable.Graph.Rows[0].Commit.Message = "write"
	writable.Commits[0].Parents[0] = "parent"
	shared.Close()
	if againShared.Commits[0].Subject() != "second" || againShared.Commits[0].Parents[0] == "parent" {
		t.Fatal("a writable hit or cache retirement changed a published page")
	}
	if _, ok := shared.lookup(ctx, repo, stamp, immutable); ok {
		t.Fatal("closed handle still hits")
	}
	git("config", "i18n.logOutputEncoding", "ISO-8859-1")
	if _, ok := memo.lookup(ctx, repo, repo.MessageHistoryStamp(ctx), req); ok {
		t.Fatal("changed Git encoding retained cached window")
	}
	git("config", "--unset", "i18n.logOutputEncoding")
	git("branch", "new-ref", "HEAD~1")
	if _, ok := memo.lookup(ctx, repo, repo.MessageHistoryStamp(ctx), req); ok {
		t.Fatal("changed refs retained cached window")
	}
	if err := os.WriteFile(filepath.Join(repo.Common, "info", "grafts"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if repo.MessageHistoryStamp(ctx) != "" {
		t.Fatal("legacy grafts should bypass the cache")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := memo.Read(canceled, repo, req); err == nil {
		t.Fatal("cancellation lost")
	}
}

func TestFullBranchTraversalMatchesIndexedMergeOrder(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=QA", "-c", "user.email=qa@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("init", "-q", "-b", "main")
	git("commit", "--allow-empty", "-qm", "base")
	git("switch", "-qc", "topic")
	git("commit", "--allow-empty", "-qm", "side")
	git("switch", "-q", "main")
	git("commit", "--allow-empty", "-qm", "line")
	git("merge", "-q", "--no-ff", "-m", "merge", "topic")
	ctx := context.Background()
	r, err := gitread.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("CachedPositions", func(t *testing.T) {
		req := WindowRequest{Query: gitread.Query{Tips: []string{r.Head}}, Compact: true, All: true, ShareCommits: true}
		var cache BranchWindows
		first, err := cache.Read(ctx, r, req)
		if err != nil || len(first.Graph.Rows) != 4 {
			t.Fatal("missing initial rows", err)
		}
		next, err := cache.Read(ctx, r, req)
		if err != nil || len(next.Graph.Rows) != 4 || &first.Graph.Rows[0] != &next.Graph.Rows[0] {
			t.Fatal("expected immutable cache hit", err)
		}
		before := first.Graph.RowIndex()
		req.ShareCommits = false
		writable, err := cache.Read(ctx, r, req)
		if err != nil || len(writable.Graph.Rows) != 4 || &writable.Graph.Rows[0] == &first.Graph.Rows[0] {
			t.Fatal("expected detached cache hit", err)
		}
		writable.Commits[0].OID = "changed"
		if i, ok := writable.Graph.RowIndex().Lookup("changed"); !ok || i != 0 {
			t.Fatal("copy retained the original position table")
		}
		if i, ok := next.Graph.RowIndex().Lookup(r.Head); !ok || i != 0 {
			t.Fatal("writable cache hit changed published positions")
		}
		cache.Close()
		if i, ok := before.Lookup(r.Head); !ok || i != 0 {
			t.Fatal("retiring the cache invalidated an outstanding publication")
		}
	})
	t.Run("PublishedSummaryScopes", func(t *testing.T) {
		req := WindowRequest{Query: gitread.Query{Tips: []string{r.Head}}, Compact: true, All: true, ShareCommits: true}
		first, err := ReadWindow(ctx, r, req)
		if err != nil || len(first.Commits) != 4 || len(first.Commits[0].Parents) != 2 {
			t.Fatal("missing merge", err)
		}
		req.Previous = PreviousWindow{Commits: first.Commits, Positions: first.Graph.PublishedCommitIndex(first.Commits)}
		base := first.Commits[3].OID
		req.Query.Tips = []string{r.Head, base}
		binding := gitread.NewBinding(gitread.Executor{})
		second, err := ReadWindow(gitread.WithBinding(ctx, binding), r, req)
		if err != nil || len(second.Commits) != 4 || &second.Commits[0] != &first.Commits[0] ||
			second.Index.Binding() != binding || !second.Index.Matches(r, req.Query) || first.Index.Matches(r, req.Query) {
			t.Fatal("matching scopes must share records and retain separate traversal bindings", err)
		}
		req.ShareCommits = false
		writable, err := ReadWindow(ctx, r, req)
		if err != nil || len(writable.Commits) != 4 {
			t.Fatal(err)
		}
		writable.Commits[0].Parents[0] = "changed"
		writable.Commits[0].Message = "changed"
		if first.Commits[0].Parents[0] == "changed" || first.Commits[0].Message != "merge" {
			t.Fatal("writable window changed a published commit")
		}
	})
	for _, order := range []string{"date", "topo"} {
		q := gitread.Query{Order: order, Tips: []string{r.Head}, Limit: 1}
		ix, err := r.HistoryIndex(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		want, _, err := ix.Read(ctx, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		got, full, err := r.FullBranchHistory(ctx, q)
		if err != nil || !reflect.DeepEqual(got, want) || !full.Matches(r, q) || full.Len() != len(want) {
			t.Fatal("ordered commit/parents mismatch", order, err)
		}
		w, err := ReadWindow(ctx, r, WindowRequest{Query: q, WithinAutoLimit: true, AutoLimit: 1})
		if err != nil || !w.More || len(w.Commits) != 1 || w.Index.Len() != len(want) {
			t.Fatal("auto limit changed window", w.More, err)
		}
	}
}
