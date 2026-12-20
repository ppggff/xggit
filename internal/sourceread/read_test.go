package sourceread

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Source QA", "GIT_AUTHOR_EMAIL=qa@example.test", "GIT_COMMITTER_NAME=Source QA", "GIT_COMMITTER_EMAIL=qa@example.test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

func write(t *testing.T, path, value string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestVerifiedReadingRejectsChangedOppositeSide(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	name := "file.txt"
	file := filepath.Join(dir, name)
	write(t, file, "old\n")
	git(t, dir, "add", name)
	git(t, dir, "commit", "-qm", "base")
	write(t, file, "first index\n")
	git(t, dir, "add", name)

	binding := gitread.NewBinding(gitread.Executor{})
	ctx := gitread.WithBinding(t.Context(), binding)
	repo, err := gitread.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	target := Target{GitRequest: automation.GitRequest{Scope: "staged", Path: name, Side: "old", Start: 1, End: 1}}
	src := Read(ctx, binding, repo.Location(), repo.Identity(), target, 0)
	if src.Status != "current" || src.Reading == nil || src.Reading.SourceOnly || len(src.Lines) != 1 || src.Lines[0].Text != "old" {
		t.Fatalf("wrong old-side destination: %+v", src)
	}
	if err = src.ValidateReading(ctx, repo); err != nil {
		t.Fatal(err)
	}
	write(t, file, "different index\n")
	git(t, dir, "add", name)
	if got := Failure(src.ValidateReading(ctx, repo)).Status; got != "source_changed" {
		t.Fatalf("opposite side changed with the old source intact: %s", got)
	}
}

func TestRealGitSourceVersions(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	path := "old.txt"
	write(t, filepath.Join(dir, path), "first\nHEAD\nthird\nfourth\nfifth\n")
	write(t, filepath.Join(dir, ".gitignore"), "ignored.txt\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "root")
	root := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "branch", "side")
	git(t, dir, "mv", path, "new.txt")
	git(t, dir, "commit", "-qm", "rename")
	rename := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "checkout", "-q", "side")
	write(t, filepath.Join(dir, "side.txt"), "side branch\n")
	git(t, dir, "add", "side.txt")
	git(t, dir, "commit", "-qm", "side")
	sideCommit := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "checkout", "-q", "main")
	git(t, dir, "merge", "--no-ff", "-qm", "merge", "side")
	merge := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD"))
	write(t, filepath.Join(dir, "new.txt"), "first\nINDEX\nthird\nfourth\nfifth\n")
	git(t, dir, "add", "new.txt")
	write(t, filepath.Join(dir, "new.txt"), "first\nWORKTREE\nthird\nfourth\nfifth\n")
	write(t, filepath.Join(dir, "untracked.txt"), "untracked\n")
	write(t, filepath.Join(dir, "ignored.txt"), "private ignored\n")
	write(t, filepath.Join(dir, "1:plain"), "first\nSTAGE ZERO\n")
	git(t, dir, "add", "--", "1:plain")
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, dir, "worktree", "add", "-q", "--detach", linked, rename)
	write(t, filepath.Join(linked, "new.txt"), "first\nLINKED\nthird\nfourth\nfifth\n")

	ctx := context.Background()
	binding := gitread.NewBinding(gitread.Executor{})
	repo, err := gitread.Open(gitread.WithBinding(ctx, binding), dir)
	if err != nil {
		t.Fatal(err)
	}
	read := func(q automation.GitRequest) Result {
		return Read(ctx, binding, repo.Location(), repo.Identity(), Target{GitRequest: q}, 0)
	}
	follow := func(ref *Reference, side string) Result {
		t.Helper()
		if ref == nil {
			t.Fatal("missing file reference")
		}
		target := ref.Target
		target.Side = side
		return Read(ctx, binding, repo.Location(), repo.Identity(), target, 0)
	}
	wantLine := func(r Result, expected string) {
		t.Helper()
		if r.Status != "current" || !reflect.DeepEqual(r.Lines, []Line{{2, expected}}) {
			t.Fatalf("source %+v, want line 2 %q", r, expected)
		}
	}
	result := read(automation.GitRequest{Commit: root})
	if result.Status != "current" || result.Old != repo.EmptyTree || len(result.Files) != 2 || result.RootRef == nil {
		t.Fatalf("root: %+v", result)
	}
	if old := follow(result.Files[0].Location, "old"); old.Status != "path_unavailable" || len(old.Lines) != 0 {
		t.Fatalf("a root addition incorrectly had an old side: %+v", old)
	}
	if r := read(automation.GitRequest{Commit: merge}); r.Status != "parent_required" {
		t.Fatalf("ambiguous merge: %+v", r)
	}
	for n, want := range []string{rename, sideCommit} {
		r := read(automation.GitRequest{Commit: merge, Parent: n + 1})
		if r.Status != "current" || r.Old != want || len(r.Files) != 1 || r.RootRef == nil {
			t.Fatalf("merge parent %d: %+v", n+1, r)
		}
	}
	r := read(automation.GitRequest{Old: root, New: rename})
	if r.Status != "current" || len(r.Files) != 1 || r.Files[0].Path != "new.txt" || r.Files[0].OldPath != "old.txt" {
		t.Fatalf("rename: %+v", r)
	}
	if old := follow(r.Files[0].Location, "old"); old.Path != "old.txt" || old.Version != root || old.Lines[1].Text != "HEAD" {
		t.Fatalf("old side: %+v", old)
	}
	if newer := follow(r.Files[0].Location, "new"); newer.Path != "new.txt" || newer.Version != rename || newer.Lines[1].Text != "HEAD" {
		t.Fatalf("new side: %+v", newer)
	}
	patch := r.Files[0].Location.Target
	patch.Patch = true
	if got := Read(ctx, binding, repo.Location(), repo.Identity(), patch, 0); got.Status != "current" ||
		got.Patch != git(t, dir, "diff", "--no-color", "--find-renames", root, rename, "--", "old.txt", "new.txt") {
		t.Fatalf("rename patch differs from Git: %+v", got)
	}
	for _, version := range []string{"head", "index", "worktree"} {
		content := git(t, dir, "show", "HEAD:new.txt")
		if version == "index" {
			content = git(t, dir, "show", ":new.txt")
		}
		if version == "worktree" {
			raw, _ := os.ReadFile(filepath.Join(dir, "new.txt"))
			content = string(raw)
		}
		expected := strings.Split(content, "\n")[1]
		v := read(automation.GitRequest{Version: version, Path: "new.txt", Start: 2, End: 2})
		wantLine(v, expected)
		wantLine(follow(v.FileRef, ""), expected)
	}
	wantLine(read(automation.GitRequest{Version: "worktree", Worktree: linked, Path: "new.txt", Start: 2, End: 2}), "LINKED")
	wantLine(read(automation.GitRequest{Version: "index", Path: "1:plain", Start: 2, End: 2}), "STAGE ZERO")
	staged := read(automation.GitRequest{Scope: "staged", Path: "new.txt", Start: 2, End: 2})
	wantLine(staged, "INDEX")
	if staged.Old != merge || staged.New != "INDEX" {
		t.Fatalf("incorrect staged scope: %+v", staged)
	}
	scoped := read(automation.GitRequest{Scope: "unstaged"})
	if scoped.Status != "current" || len(scoped.Files) != 1 || scoped.Files[0].Location == nil {
		t.Fatalf("unstaged: %+v", scoped)
	}
	scopedPath := scoped.Files[0].Location.Target
	scopedPath.Start, scopedPath.End = 2, 2
	before := Read(ctx, binding, repo.Location(), repo.Identity(), scopedPath, 0)
	wantLine(before, "WORKTREE")
	anchor := collaboration.Anchor{Kind: "line", OID: merge, Worktree: repo.Location(), Source: "unstaged", Path: "new.txt",
		Side: "new", Line: 2, EndLine: 2, Context: collaboration.Hash("WORKTREE\n")}
	anchorTarget := Target{GitRequest: automation.GitRequest{Scope: anchor.Source, Worktree: anchor.Worktree, Path: anchor.Path, Side: anchor.Side}, Anchor: anchor}
	located := Read(ctx, binding, repo.Location(), repo.Identity(), anchorTarget, 1)
	if located.Status != "current" || len(located.Lines) != 3 || located.Lines[1].Text != "WORKTREE" {
		t.Fatalf("working anchor %+v", located)
	}
	write(t, filepath.Join(dir, "new.txt"), "first\nDRIFT\nthird\nfourth\nfifth\n")
	if stale := Read(ctx, binding, repo.Location(), repo.Identity(), scopedPath, 0); stale.Status != "source_changed" || len(stale.Lines) != 0 {
		t.Fatalf("stale reference: %+v", stale)
	}
	if stale := Read(ctx, binding, repo.Location(), repo.Identity(), anchorTarget, 1); stale.Status != "source_changed" || len(stale.Lines) != 0 {
		t.Fatalf("stale anchor: %+v", stale)
	}
	for _, path := range []string{".git/config", "ignored.txt"} {
		if r := read(automation.GitRequest{Version: "worktree", Path: path}); r.Status != "path_unavailable" {
			t.Fatalf("private path %s: %+v", path, r)
		}
	}
	untracked := read(automation.GitRequest{Scope: "all"})
	if untracked.Status != "current" || len(untracked.Files) != 3 || follow(untracked.Files[2].Location, "").Lines[0].Text != "untracked" {
		t.Fatalf("untracked: %+v", untracked)
	}
}

func TestSourceLimitsAndBinary(t *testing.T) {
	data := strings.Repeat("line\n", 210)
	lines, err := textLines([]byte(data))
	var result Result
	if err != nil || projectLines(&result, lines, 0, 0, 0) != nil || len(result.Lines) != 200 ||
		result.Lines[0].Number != 1 || !result.Truncated {
		t.Fatal("unexpected default page")
	}
	if _, err := textLines([]byte("binary\x00data")); Failure(err).Status != "binary_or_non_utf8" {
		t.Fatal(err)
	}
}

func TestWorkingLinePendingAfterTextIsStaged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires executable mode changes")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	git(t, dir, "config", "core.filemode", "true")
	path := filepath.Join(dir, "file")
	write(t, path, "old\n")
	git(t, dir, "add", "file")
	git(t, dir, "commit", "-qm", "base")
	write(t, path, "new\n")

	ctx := context.Background()
	binding := gitread.NewBinding(gitread.Executor{})
	repo, err := gitread.Open(gitread.WithBinding(ctx, binding), dir)
	if err != nil {
		t.Fatal(err)
	}
	target := Target{GitRequest: automation.GitRequest{Scope: "unstaged", Worktree: repo.Location(), Path: "file", Side: "new"},
		Anchor: collaboration.Anchor{Kind: "line", OID: repo.Head, Worktree: repo.Location(), Source: "unstaged", Path: "file", Side: "new", Line: 1, EndLine: 1, Context: collaboration.Hash("new\n")}}
	read := func() Result { return Read(ctx, binding, repo.Location(), repo.Identity(), target, 0) }
	if before := read(); before.Status != "current" || len(before.Lines) != 1 {
		t.Fatalf("original anchor: %+v", before)
	}
	git(t, dir, "add", "file")
	if err := os.Chmod(path, 0755); err != nil {
		t.Fatal(err)
	}
	if after := read(); after.Status != "source_unavailable" || !strings.Contains(after.Reason, "无法核对原文行") || len(after.Lines) != 0 {
		t.Fatalf("mode-only diff: %+v", after)
	}
}

func TestWorkingListReferenceContinuesAndDetectsChanges(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	git(t, dir, "commit", "--allow-empty", "-qm", "base")
	for n := 0; n <= filePageSize; n++ {
		write(t, filepath.Join(dir, fmt.Sprintf("file-%02d", n)), "text\n")
	}
	ctx := context.Background()
	binding := gitread.NewBinding(gitread.Executor{})
	repo, err := gitread.Open(gitread.WithBinding(ctx, binding), dir)
	if err != nil {
		t.Fatal(err)
	}
	read := func(target Target) Result { return Read(ctx, binding, repo.Location(), repo.Identity(), target, 0) }
	first := read(Target{GitRequest: automation.GitRequest{Scope: "untracked"}})
	if first.RootRef == nil || first.NextCursor == "" || len(first.Files) != filePageSize {
		t.Fatalf("first page: %+v", first)
	}
	resume := first.RootRef.Target
	resume.Cursor = first.NextCursor
	if page := read(resume); page.Status != "current" || len(page.Files) != 1 || page.Files[0].Path != fmt.Sprintf("file-%02d", filePageSize) || page.NextCursor != "" {
		t.Fatalf("continued page: %+v", page)
	}
	write(t, filepath.Join(dir, "another-file"), "text\n")
	if page := read(resume); page.Status != "cursor_expired" || len(page.Files) != 0 {
		t.Fatalf("list changed: %+v", page)
	}
}

func TestDiffFileReferenceExcludesDescendants(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	write(t, filepath.Join(dir, "node"), "removed file\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "before")
	git(t, dir, "rm", "node")
	if err := os.Mkdir(filepath.Join(dir, "node"), 0700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "node", "child"), "added child\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "after")
	ctx := t.Context()
	binding := gitread.NewBinding(gitread.Executor{})
	repo, err := gitread.Open(gitread.WithBinding(ctx, binding), dir)
	if err != nil {
		t.Fatal(err)
	}
	read := func(target Target) Result { return Read(ctx, binding, repo.Location(), repo.Identity(), target, 0) }
	list := read(Target{GitRequest: automation.GitRequest{Commit: repo.Head}})
	if list.Status != "current" || len(list.Files) != 2 {
		t.Fatal(list)
	}
	for _, file := range list.Files {
		if file.Location == nil {
			t.Fatal(file)
		}
		target := file.Location.Target
		target.Patch, target.PagePatch = true, true
		got := read(target)
		patch := string(got.PatchData)
		if got.Status != "current" || got.Path != file.Path || strings.Count(patch, "diff --git ") != 1 || !strings.HasPrefix(patch, "diff --git a/"+file.Path+" b/"+file.Path+"\n") {
			t.Fatalf("file %s: %s %q", file.Path, got.Status, patch)
		}
	}
}

func TestDiffReferenceShowsSubmoduleUpdate(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "commit", "--allow-empty", "-qm", "one")
	old := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "commit", "--allow-empty", "-qm", "two")
	next := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD"))
	for _, oid := range []string{old, next} {
		git(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+oid+",deps/lib")
		git(t, dir, "commit", "-qm", "update")
	}
	ctx := t.Context()
	binding := gitread.NewBinding(gitread.Executor{})
	repo, err := gitread.Open(gitread.WithBinding(ctx, binding), dir)
	if err != nil {
		t.Fatal(err)
	}
	read := func(target Target) Result { return Read(ctx, binding, repo.Location(), repo.Identity(), target, 0) }
	files := read(Target{GitRequest: automation.GitRequest{Commit: repo.Head}})
	if files.Status != "current" || len(files.Files) != 1 || files.Files[0].Location == nil {
		t.Fatal(files)
	}
	target := files.Files[0].Location.Target
	target.Patch, target.PagePatch = true, true
	got := read(target)
	if got.Status != "current" || got.Path != "deps/lib" || !strings.Contains(string(got.PatchData), "-Subproject commit "+old+"\n+Subproject commit "+next+"\n") {
		t.Fatalf("missing gitlink diff %s %s", got.Status, got.PatchData)
	}
}
