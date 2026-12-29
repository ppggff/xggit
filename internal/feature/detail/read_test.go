package detail

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

func TestWorkingReadUsesOneHeadFromDispatchThroughPublication(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Tester", "-c", "user.email=detail@example.test"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	for _, text := range []string{"first", "second"} {
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(text+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "a.txt")
		git("commit", "-qm", text)
	}
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("third\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "a.txt")
	reader := filecontent.Reader{Cache: &filecontent.Cache{}, BlockKey: func(text string) string { return text }}
	t.Cleanup(reader.Cache.Close)
	target := readtarget.ReadingTarget{Scope: "staged", Comparison: gitread.Comparison{Old: "prior", New: "INDEX", Scope: "staged"}}
	plan := Read{ReadingTarget: target}.ForList(List{Path: "a.txt"})
	result, pending, err := plan.Load(ctx, repo, reader, gitread.Commit{OID: "prior"}, ctx)
	if err != nil || pending != nil || result.Failure != nil || result.ContentError != nil || result.Content == nil || result.WorkingBase == nil || result.WorkingBase.Commit.OID != repo.Head || result.WorkingBase.Commit.Subject() != "second" || result.Applied.Comparison.Old != repo.Head || result.WorkingCounts["staged"] != 1 || result.SelectedFile.Path != "a.txt" || result.Verified(ctx, repo) != nil {
		t.Fatal(err, result, pending)
	}
	if !plan.Matches(repo, result.Content.Binding, result, true) {
		t.Fatal("current read rejected")
	}
	for _, change := range []func(*WorkingBase){
		func(b *WorkingBase) { b.Target.Comparison.Old = "prior" },
		func(b *WorkingBase) { b.Target.Scope = "all" },
		func(b *WorkingBase) { b.Commit.OID = "stale" },
	} {
		bad, base := result, *result.WorkingBase
		change(&base)
		bad.WorkingBase = &base
		if plan.Matches(repo, result.Content.Binding, bad, true) {
			t.Fatal("wrong working base accepted", base)
		}
	}
	side := Read{Kind: Side, File: result.SelectedFile, ReadingTarget: target}
	if _, _, err := side.Load(ctx, repo, reader, gitread.Commit{}, ctx); !errors.Is(err, gitread.ErrReadHeadChanged) {
		t.Fatal("stale side", err)
	}
	side.ReadingTarget = result.Applied
	loaded, _, err := side.Load(ctx, repo, reader, gitread.Commit{}, ctx)
	if err != nil || loaded.Failure != nil || loaded.ContentError != nil || loaded.Content == nil || loaded.WorkingBase != nil || loaded.WorkingCounts != nil {
		t.Fatal("live side", err, loaded)
	}
	git("commit", "-qm", "third")
	if !errors.Is(result.Verified(ctx, repo), gitread.ErrReadHeadChanged) {
		t.Fatal("moved head accepted")
	}
	if _, _, err := side.Load(ctx, repo, reader, gitread.Commit{}, ctx); !errors.Is(err, gitread.ErrReadHeadChanged) {
		t.Fatal(err)
	}
}

func TestShallowReadAndEmptyHead(t *testing.T) {
	ctx := t.Context()
	repo := &gitread.Repo{EmptyTree: "empty"}
	base, err := ResolveWorkingBase(ctx, repo, readtarget.ReadingTarget{Scope: "all"}, gitread.Commit{OID: "previous"})
	if err != nil || base == nil || base.Target.Comparison.Old != "empty" || base.Target.Comparison.New != "WORKTREE" || base.Commit.OID != "" {
		t.Fatal(base, err)
	}
	plan := Read{ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "parent", New: "child"}}}.ForList(List{Shallow: true})
	result, pending, err := plan.Load(ctx, repo, filecontent.Reader{}, gitread.Commit{}, ctx)
	if err != nil || pending != nil || result.Status() != "ready" || result.WorkingBase != nil || result.Applied != plan.ReadingTarget || result.SelectedFile.Path != "" || result.Content != nil || result.Files != nil || plan.Operation() != "load-commit" {
		t.Fatal(result, pending, err)
	}
	if plan.Matches(repo, nil, Result{SelectedFile: gitread.File{Path: "a"}}, true) {
		t.Fatal("missing content without explanation")
	}
	if !(Read{Kind: Tree}).Matches(repo, nil, Result{Failure: errors.New("failed")}, false) {
		t.Fatal("failure was silently discarded")
	}
}

func TestRefreshKeepsTheReadingOnlyForItsOriginalFileOrScope(t *testing.T) {
	for _, tc := range []struct {
		path, scope string
		keep        bool
	}{
		{"a.txt", "", true}, {"", "all", true}, {"", "staged", true}, {"", "", false},
	} {
		request := Read{ReadingTarget: readtarget.ReadingTarget{SinglePath: tc.path, Scope: tc.scope}}
		if request.KeepsReading("page.refresh") != tc.keep || request.KeepsReading("history.select") || request.KeepsReading("comparison.swap") {
			t.Fatal("borrowed a reading for a different request", tc)
		}
	}
}
