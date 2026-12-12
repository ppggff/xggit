package historyread

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"xggit/internal/gitread"
)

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
	var memo BranchWindows
	first, err := memo.Read(ctx, repo, req)
	if err != nil || len(first.Commits) != 1 {
		t.Fatal(err)
	}
	stamp := repo.MessageHistoryStamp(ctx)
	newBinding := gitread.NewBinding(gitread.Executor{})
	next := gitread.WithBinding(ctx, newBinding)
	second, ok := memo.lookup(next, repo, stamp, req)
	if !ok || second.Index.Binding() != newBinding || first.Index.Binding() == newBinding || !reflect.DeepEqual(first.Graph, second.Graph) {
		t.Fatal("binding or graph reuse failed")
	}
	hit, err := memo.Read(next, repo, req)
	if err != nil {
		t.Fatal(err)
	}
	hit.Commits[0].Message = "changed hit"
	first.Commits[0].Parents[0] = "changed original"
	if len(hit.Graph.Rows) > 0 {
		hit.Graph.Rows[0].ColorKey = "changed graph"
	}
	again, err := memo.Read(ctx, repo, req)
	if err != nil || again.Commits[0].Message == "changed hit" || again.Commits[0].Parents[0] == "changed original" || again.Graph.Rows[0].ColorKey == "changed graph" {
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
