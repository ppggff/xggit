package historyread

import (
	"context"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/gitread"
)

func TestMessagePrefixTotalContinuationAndDeepCursor(t *testing.T) {
	dir := t.TempDir()
	git := func(input string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %v %s", args, err, out)
		}
	}
	git("", "init", "-qb", "main")
	var b strings.Builder
	for i := 1; i <= 32; i++ {
		msg := fmt.Sprintf("commit %d\n\nFiX abcabc", i)
		if i%6 == 0 {
			msg = "other"
		}
		fmt.Fprintf(&b, "commit refs/heads/main\nmark :%d\ncommitter QA <qa@example.invalid> %d +0000\ndata %d\n%s\n\n", i, 1700000000+i, len(msg), msg)
	}
	git(b.String(), "fast-import", "--quiet")
	ctx := context.Background()
	repo, err := gitread.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	// A tip can disappear between an initial page and its full traversal.
	// Do not install a new window or return the partial index on Git failure.
	missing := WindowRequest{All: true, Query: gitread.Query{Tips: []string{strings.Repeat("e", len(repo.Head))}, Kind: "提交信息", Text: "fix"}}
	if w, err := (&PendingWindow{}).fullMessage(ctx, repo, missing); err == nil || w.Commits != nil || w.Index != nil {
		t.Fatal("missing search tip published a window", err)
	}
	for _, pattern := range []struct {
		text  string
		regex bool
	}{{"fix", false}, {"f[iI]x", true}, {"(abc)\\1", true}} {
		q := gitread.Query{Tips: []string{repo.Head}, Kind: "提交信息", Text: pattern.text, Regexp: pattern.regex, Limit: 4, Order: "topo"}
		req := WindowRequest{Query: q, AutoLimit: 2000}
		baseline, err := ReadWindow(ctx, repo, req)
		if err != nil {
			t.Fatal(err)
		}
		var cache BranchWindows
		first, next, err := cache.First(ctx, repo, req, "")
		if len(baseline.Commits) <= 4 {
			if err != nil || next != nil || !first.Index.TotalKnown() || !reflect.DeepEqual(baseline.Commits, first.Commits) {
				t.Fatal("short/empty Git regex parity", pattern, err)
			}
			continue
		}
		if err != nil || next == nil || len(first.Commits) != 4 || first.Index.TotalKnown() || !first.More {
			t.Fatalf("prefix %q %d %v", pattern.text, len(first.Commits), err)
		}
		resolved, err := first.Index.Resolve(ctx, repo, q)
		if err != nil || !resolved.TotalKnown() || resolved.Len() != baseline.Index.Len() {
			t.Fatal("prefix resolution", err)
		}
		full, err := next.Complete(ctx, repo, req)
		if err != nil || !reflect.DeepEqual(baseline.Commits, full.Commits) || !reflect.DeepEqual(baseline.Graph, full.Graph) {
			t.Fatal("Git search parity", err)
		}
		hit, pending, err := cache.First(ctx, repo, req, "")
		if err != nil || pending != nil || !reflect.DeepEqual(hit.Commits, baseline.Commits) {
			t.Fatal("small complete hit", err)
		}
		var fresh BranchWindows
		deep, pending, err := fresh.First(ctx, repo, req, full.Commits[19].OID)
		if err != nil || pending != nil || len(deep.Commits) != len(full.Commits) {
			t.Fatal("deep cursor lost", err)
		}
		limited, fullIndex, err := repo.MessageHistory(ctx, q, "", 6)
		if err != nil || len(limited) != 4 || fullIndex.Len() != len(full.Commits) {
			t.Fatal("original auto-limit ignored", err)
		}
		changed, waiting, err := fresh.First(ctx, repo, WindowRequest{Query: gitread.Query{Tips: q.Tips, Text: "commit", Kind: q.Kind, Limit: 4}, AutoLimit: 2000}, "")
		if err != nil || waiting == nil || changed.Index.TotalKnown() {
			t.Fatal("missing new-query prefix", err)
		}
		git("", "config", "test.search-generation", pattern.text)
		if _, err := waiting.Complete(ctx, repo, WindowRequest{Query: gitread.Query{Tips: q.Tips, Text: "commit", Kind: q.Kind, Limit: 4}, AutoLimit: 2000}); err == nil {
			t.Fatal("stale search published across config change")
		}
		wrong := req
		wrong.Query.Text = "different"
		if _, err = next.Complete(ctx, repo, wrong); err == nil {
			t.Fatal("cross-query continuation accepted")
		}
	}
}
