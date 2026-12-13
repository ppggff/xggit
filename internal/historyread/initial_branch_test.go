package historyread

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"xggit/internal/gitread"
)

func localBranchHistoryFixture(t *testing.T, total int) *gitread.Repo {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-qb", "main").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	var stream strings.Builder
	for i := range total {
		msg := fmt.Sprintf("title %04d\ncontinued\n\nbody", i)
		fmt.Fprintf(&stream, "commit refs/heads/main\ncommitter QA <qa@example.invalid> %d +0000\ndata %d\n%s\n\n", 1700000000+i, len(msg), msg)
	}
	cmd := exec.Command("git", "-C", dir, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(stream.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	ctx := t.Context()
	repo, err := gitread.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestInitialBranchSizePreservesTraversalAndAnchors(t *testing.T) {
	const total = LargeBranchCommits + 13
	ctx := t.Context()
	repo := localBranchHistoryFixture(t, total)
	q := gitread.Query{Tips: []string{repo.Head}, Limit: 120}
	req := WindowRequest{Query: q, AutoLimit: total, CompactLarge: true}
	var noCache *BranchWindows
	first, next, err := noCache.First(ctx, repo, req, "")
	if err != nil || next == nil || !first.More || len(first.Commits) != 120 || !first.Commits[0].SummaryOnly || first.Index.Len() != total {
		t.Fatal("missing initial summaries", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := next.Complete(canceled, repo, req); !errors.Is(err, context.Canceled) {
		t.Fatal("continued canceled traversal", err)
	}
	other := gitread.WithBinding(ctx, gitread.NewBinding(gitread.Executor{}))
	if _, err := next.Complete(other, repo, req); err == nil {
		t.Fatal("cross-binding continuation accepted")
	}
	all, err := next.Complete(ctx, repo, req)
	if err != nil || all.More || len(all.Commits) != total || all.Index != first.Index {
		t.Fatal("did not extend the first screen in the same traversal", err)
	}
	// The temporary prefix and the validated result have different
	// reuse permissions, but all record fields must agree.
	for i, c := range first.Commits {
		f := &all.Commits[i]
		if !c.SummaryOnly || !f.SummaryOnly || c.OID != f.OID || !slices.Equal(c.Parents, f.Parents) || c.Author != f.Author || c.Time != f.Time || c.Message != f.Message || c.Identity() != f.Identity() || c.Shallow != f.Shallow {
			t.Fatal("prefix did not match the final window", i)
		}
	}
	req.Anchors = []string{all.Commits[1634].OID}
	req.RestoreCount = 309
	req.AutoLimit = LargeBranchCommits
	restored, err := ReadWindow(ctx, repo, req)
	if err != nil || len(restored.Commits) != 1635 || !restored.More || restored.Start != 0 || !gitread.EqualCommitWindows(restored.Commits, all.Commits[:1635]) {
		t.Fatal("lost a deep restore anchor", len(restored.Commits), err)
	}
	req.AutoLimit = -1
	direct, pending, err := noCache.First(ctx, repo, req, "")
	if err != nil || pending != nil || direct.More || direct.Start != 0 || !gitread.EqualCommitWindows(all.Commits, direct.Commits) {
		t.Fatal("unlimited walk did not cover every anchor", err)
	}
	req.CompactLarge = false
	full, err := ReadWindow(ctx, repo, req)
	if err != nil || len(full.Commits) != total || full.Commits[0].SummaryOnly || !strings.Contains(full.Commits[0].Message, "body") {
		t.Fatal("explicit full read lost body", err)
	}
}
