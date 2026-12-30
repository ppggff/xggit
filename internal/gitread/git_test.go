package gitread

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/historyorder"
)

func fixture(t *testing.T) (string, func(...string) string) {
	t.Helper()
	d := t.TempDir()
	git := func(a ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", d, "-c", "commit.gpgsign=false"}, a...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatalf("%v: %v %s", a, e, b)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-b", "main")
	return d, git
}
func write(t *testing.T, d, p, s string) {
	t.Helper()
	if e := os.WriteFile(filepath.Join(d, p), []byte(s), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestReadFlow(t *testing.T) {
	d, g := fixture(t)
	p := "空 格\tfile.txt"
	write(t, d, p, "one\ntwo\n")
	g("add", "--", p)
	g("commit", "-m", "root")
	root := g("rev-parse", "HEAD")
	g("mv", "--", p, "renamed.txt")
	g("commit", "-m", "rename")
	ren := g("rev-parse", "HEAD")
	ctx := context.Background()
	r, e := Open(ctx, d)
	if e != nil {
		t.Fatal(e)
	}
	cs, e := r.History(ctx, Query{Tips: []string{r.Head}})
	if e != nil || len(cs) != 2 || cs[1].OID != root {
		t.Fatalf("history: %+v %v", cs, e)
	}
	fs, e := r.Changes(ctx, Comparison{Old: root, New: ren})
	if e != nil || len(fs) != 1 || fs[0].OldPath != p || fs[0].Path != "renamed.txt" {
		t.Fatalf("rename: %+v %v", fs, e)
	}
	b, e := r.Blob(ctx, root, p, 1024)
	if e != nil || string(b) != "one\ntwo\n" {
		t.Fatalf("blob: %q %v", b, e)
	}
	bl, e := r.Blame(ctx, ren, "renamed.txt")
	if e != nil || len(bl) != 2 || bl[0].OID != root {
		t.Fatalf("blame: %+v %v", bl, e)
	}
	matches, e := r.Grep(ctx, root, "two")
	if e != nil || len(matches) != 1 || matches[0].Path != p || matches[0].Line != 2 {
		t.Fatalf("grep: %+v %v", matches, e)
	}
	write(t, d, "renamed.txt", "one\nstaged\n")
	g("add", "renamed.txt")
	write(t, d, "renamed.txt", "one\nworking\n")
	write(t, d, "new.txt", "new\n")
	indexBefore, _ := os.ReadFile(filepath.Join(d, ".git/index"))
	cfgBefore, _ := os.ReadFile(filepath.Join(d, ".git/config"))
	for _, scope := range []string{"staged", "unstaged", "all"} {
		files, e := r.Changes(ctx, Comparison{Scope: scope})
		if e != nil || len(files) != 1 {
			t.Fatalf("%s: %+v %v", scope, files, e)
		}
		patch, e := r.Patch(ctx, Comparison{Scope: scope}, files[0])
		if e != nil || len(patch) == 0 {
			t.Fatalf("patch: %s %v", patch, e)
		}
	}
	un, e := r.Untracked(ctx)
	if e != nil || len(un) != 1 {
		t.Fatalf("untracked %+v %v", un, e)
	}
	after, _ := os.ReadFile(filepath.Join(d, ".git/index"))
	cfgAfter, _ := os.ReadFile(filepath.Join(d, ".git/config"))
	if string(indexBefore) != string(after) || string(cfgBefore) != string(cfgAfter) {
		t.Fatal("read operation changed index/config")
	}
	if g("rev-parse", "HEAD") != ren {
		t.Fatal("HEAD changed")
	}
}
func TestRootEmptyAndSafePaths(t *testing.T) {
	d, g := fixture(t)
	ctx := context.Background()
	r, e := Open(ctx, d)
	if e != nil || r.Head != "" {
		t.Fatalf("empty %v %v", r, e)
	}
	write(t, d, "a", "hello")
	g("add", "a")
	fs, e := r.Changes(ctx, Comparison{Scope: "staged"})
	if e != nil || len(fs) != 1 {
		t.Fatalf("unborn staged: %+v %v", fs, e)
	}
	g("commit", "-m", "first")
	r, e = Open(ctx, d)
	if e != nil {
		t.Fatal(e)
	}
	fs, e = r.Changes(ctx, Comparison{Old: r.EmptyTree, New: r.Head})
	if e != nil || len(fs) != 1 {
		t.Fatalf("root diff %+v %v", fs, e)
	}
	if _, e = r.WorkingFile("../outside", 100); e == nil {
		t.Fatal("path escaped")
	}
	outside := t.TempDir()
	write(t, outside, "secret", "private")
	if e = os.Symlink(outside, filepath.Join(d, "link")); e != nil {
		t.Fatal(e)
	}
	if _, e = r.WorkingFile("link/secret", 100); e == nil {
		t.Fatal("symlink directory escaped")
	}
	b, e := r.WorkingFile("link", 4096)
	if e != nil || string(b) != outside {
		t.Fatalf("symlink should display link %q %v", b, e)
	}
	if _, e = r.Blob(ctx, r.Head, "a", 2); e == nil {
		t.Fatal("blob limit ignored")
	}
}
func TestMergeAndExternalHelpersDisabled(t *testing.T) {
	d, g := fixture(t)
	ctx := context.Background()
	write(t, d, "a", "a\n")
	g("add", "a")
	g("commit", "-m", "root")
	g("switch", "-c", "side")
	write(t, d, "b", "b\n")
	g("add", "b")
	g("commit", "-m", "side")
	g("switch", "main")
	write(t, d, "c", "c\n")
	g("add", "c")
	g("commit", "-m", "main")
	g("merge", "--no-ff", "side", "-m", "merge")
	r, e := Open(ctx, d)
	if e != nil {
		t.Fatal(e)
	}
	c, e := r.Commit(ctx, "HEAD")
	if e != nil || len(c.Parents) != 2 {
		t.Fatalf("merge %+v %v", c, e)
	}
	marker := filepath.Join(d, "HELPER-RAN")
	helper := filepath.Join(d, "helper.sh")
	write(t, d, "helper.sh", "#!/bin/sh\ntouch '"+marker+"'\n")
	os.Chmod(helper, 0700)
	g("config", "diff.external", helper)
	g("config", "core.fsmonitor", helper)
	fs, e := r.Changes(ctx, Comparison{Old: c.Parents[0], New: c.OID})
	if e != nil || len(fs) != 1 || fs[0].Path != "b" {
		t.Fatalf("merge changes %+v %v", fs, e)
	}
	_, e = r.Patch(ctx, Comparison{Old: c.Parents[0], New: c.OID}, fs[0])
	if e != nil {
		t.Fatal(e)
	}
	_, _ = r.Untracked(ctx)
	if _, e = os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("external helper executed")
	}
}
func TestFollowPath(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "old.txt", "text\n")
	g("add", "old.txt")
	g("commit", "-m", "old")
	old := g("rev-parse", "HEAD")
	g("mv", "old.txt", "new.txt")
	g("commit", "-m", "rename")
	r, e := Open(context.Background(), d)
	if e != nil {
		t.Fatal(e)
	}
	path, e := r.PathAt(context.Background(), r.Head, old, "new.txt")
	if e != nil || path != "old.txt" {
		t.Fatalf("path %q %v", path, e)
	}
}

func TestStagedUsesCapturedHead(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "file.txt", "old\n")
	g("add", ".")
	g("commit", "-m", "old")
	r, e := Open(context.Background(), d)
	if e != nil {
		t.Fatal(e)
	}
	write(t, d, "file.txt", "new\n")
	g("add", ".")
	g("commit", "-m", "external commit")
	files, e := r.Changes(context.Background(), Comparison{Scope: "staged"})
	if e != nil || len(files) != 1 {
		t.Fatalf("captured HEAD comparison: %+v %v", files, e)
	}
	patch, e := r.Patch(context.Background(), Comparison{Scope: "staged"}, files[0])
	if e != nil || !strings.Contains(string(patch), "-old") || !strings.Contains(string(patch), "+new") {
		t.Fatalf("patch: %s %v", patch, e)
	}
}

func TestStashSnapshots(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "tracked", "base\n")
	g("add", ".")
	g("commit", "-m", "base")
	write(t, d, "tracked", "index\n")
	g("add", ".")
	write(t, d, "tracked", "work\n")
	write(t, d, "new", "untracked\n")
	g("stash", "push", "-u", "-m", "fixture")
	r, e := Open(context.Background(), d)
	if e != nil {
		t.Fatal(e)
	}
	_, pairs, e := r.StashComparisons(context.Background(), "refs/stash")
	if e != nil || len(pairs) != 4 {
		t.Fatalf("stash: %+v %v", pairs, e)
	}
	for i, want := range []string{"work\n", "index\n", "work\n", "untracked\n"} {
		path := "tracked"
		if i == 3 {
			path = "new"
		}
		b, e := r.Blob(context.Background(), pairs[i].New, path, 1024)
		if e != nil || string(b) != want {
			t.Fatalf("part %d: %q %v", i, b, e)
		}
	}
	if pairs[2].Old != pairs[1].New {
		t.Fatal("unstaged baseline must be saved index")
	}
}

// Interleaved branch dates must still keep every child before its parents,
// including when history is loaded in separate pages.
func TestHistoryOrderingAndPaging(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "file", "root")
	g("add", "file")
	tree := g("write-tree")
	commit := func(date, msg string, parents ...string) string {
		t.Setenv("GIT_AUTHOR_DATE", date)
		t.Setenv("GIT_COMMITTER_DATE", date)
		args := []string{"commit-tree", tree, "-m", msg}
		for _, p := range parents {
			args = append(args, "-p", p)
		}
		return g(args...)
	}
	root := commit("2020-01-01T00:00:00Z", "root")
	a := commit("2020-01-02T00:00:00Z", "a", root)
	b := commit("2020-01-03T00:00:00Z", "b", root)
	a2 := commit("2020-01-04T00:00:00Z", "a2", a)
	b2 := commit("2020-01-05T00:00:00Z", "b2", b)
	merge := commit("2020-01-06T00:00:00Z", "merge", a2, b2)
	g("update-ref", "refs/heads/main", merge)
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	for _, order := range append([]string{""}, historyorder.Values()...) {
		q := Query{Tips: []string{merge}, Order: order, Limit: 100}
		all, err := r.History(context.Background(), q)
		if err != nil || len(all) != 6 {
			t.Fatalf("%s: %v %v", order, all, err)
		}
		positions := map[string]int{}
		for i, c := range all {
			positions[c.OID] = i
		}
		for i, c := range all {
			for _, p := range c.Parents {
				if positions[p] <= i {
					t.Fatalf("%s: parent before child", order)
				}
			}
		}
		if order != "topo" && (all[1].OID != b2 || all[2].OID != a2) {
			t.Fatal("date order did not interleave branches")
		}
		for skip := 0; skip < len(all); skip += 2 {
			q.Limit, q.Skip = 2, skip
			page, err := r.History(context.Background(), q)
			if err != nil || len(page) != 2 {
				t.Fatalf("page: %v %v", page, err)
			}
			for i := range page {
				if page[i].OID != all[skip+i].OID {
					t.Fatal("paging changed order")
				}
			}
		}
	}
	if _, err := r.History(context.Background(), Query{Tips: []string{merge}, Order: "unknown"}); err == nil {
		t.Fatal("invalid order accepted")
	}
}

func TestHistoryPositionBeyondFirstPage(t *testing.T) {
	d, g := fixture(t)
	tree := g("mktree")
	root := g("commit-tree", tree, "-m", "old branch tip")
	tip := root
	for i := 0; i < 224; i++ {
		tip = g("commit-tree", tree, "-p", tip, "-m", "newer commit")
	}
	g("update-ref", "refs/heads/main", tip)
	r, e := Open(context.Background(), d)
	if e != nil {
		t.Fatal(e)
	}
	q := Query{Tips: []string{tip}, Limit: 200}
	first, e := r.History(context.Background(), q)
	if e != nil || len(first) != 200 {
		t.Fatalf("initial page %d %v", len(first), e)
	}
	pos, e := r.HistoryPosition(context.Background(), q, root)
	if e != nil || pos != 224 {
		t.Fatalf("unloaded target position %d %v", pos, e)
	}
	q.Skip = pos - 30
	page, e := r.History(context.Background(), q)
	if e != nil || page[30].OID != root {
		t.Fatalf("target window: %v", e)
	}
	q.Text = "newer commit"
	pos, e = r.HistoryPosition(context.Background(), q, root)
	if e != nil || pos != -1 {
		t.Fatalf("filtered target must be excluded: %d %v", pos, e)
	}
	q.Text = "old branch tip"
	pos, e = r.HistoryPosition(context.Background(), q, root)
	if e != nil || pos != 0 {
		t.Fatalf("matching traversal position: %d %v", pos, e)
	}
}

func TestAuthorAndCommitterIdentityInHistoryAndBlame(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "identity.txt", "one\ntwo\n")
	g("add", "identity.txt")
	g("commit", "--author=Alice Example <alice@example.test>", "-m", "Identity\n\nBody")
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	co, err := r.Commit(context.Background(), r.Head)
	if err != nil || co.Identity().Email != "alice@example.test" || co.Identity().CommitterEmail != "test@example.test" || co.Identity().Committer != "Test" || co.Message != "Identity\n\nBody" {
		t.Fatalf("%+v %v", co, err)
	}
	lines, err := r.Blame(context.Background(), r.Head, "identity.txt")
	if err != nil || len(lines) != 2 {
		t.Fatal(lines, err)
	}
	for _, l := range lines {
		if l.Email != co.Identity().Email || l.CommitterEmail != co.Identity().CommitterEmail || l.Committer != co.Identity().Committer || l.Time != co.Time || l.CommitTime != co.Identity().CommitTime {
			t.Fatalf("%+v vs %+v", l, co)
		}
	}
}

func TestHistoryReferencesUsesFullFilteredRange(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "a.txt", "root\n")
	g("add", ".")
	g("commit", "-m", "ROOT unique")
	g("branch", "old")
	g("tag", "-a", "root-tag", "-m", "annotated")
	root := g("rev-parse", "HEAD")
	g("checkout", "-b", "outside")
	write(t, d, "a.txt", "side\n")
	g("commit", "-am", "SIDE only")
	g("checkout", "main")
	write(t, d, "a.txt", "main\n")
	g("commit", "-am", "MAIN tip")
	ctx := context.Background()
	r, err := Open(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := r.Refs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	q := Query{Tips: []string{r.Head}, Skip: 999, Limit: 1}
	got, err := r.HistoryReferences(ctx, q, refs)
	if err != nil || len(got) != 3 || !got["refs/heads/old"] || !got["refs/tags/root-tag"] || !got["refs/heads/main"] || got["refs/heads/outside"] {
		t.Fatal(got, err)
	}
	q.Text = "ROOT unique"
	q.Kind = "提交信息"
	got, err = r.HistoryReferences(ctx, q, refs)
	if err != nil || len(got) != 2 || got["refs/heads/main"] {
		t.Fatal("query filters ignored", got, err)
	}
	q = Query{Tips: []string{root}}
	got, err = r.HistoryReferences(ctx, q, refs)
	if err != nil || len(got) != 2 {
		t.Fatal("revision query root ignored", got, err)
	}
}

func TestNumstatNULPathsRenameAndBinary(t *testing.T) {
	got, err := parseLineStats([]byte("12\t5\tspace\tname\n.txt\x000\t0\t\x00old name\x00new name\x00-\t-\timage.png\x00"))
	if err != nil || len(got) != 3 || got["space\tname\n.txt"].Added != 12 || got["new name"].Deleted != 0 || !got["image.png"].Binary {
		t.Fatal(got, err)
	}
	for _, raw := range []string{"1\t2", "1\t2\t\x00old\x00", "-1\t0\tx\x00", "-\t1\tx\x00"} {
		if _, err := parseLineStats([]byte(raw)); err == nil {
			t.Fatal("accepted malformed numstat", raw)
		}
	}
}
func TestChangesIncludeBatchLineStats(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "old name.txt", "one\ntwo\n")
	g("add", ".")
	g("commit", "-m", "root")
	old := g("rev-parse", "HEAD")
	g("mv", "old name.txt", "new name.txt")
	g("commit", "-m", "rename")
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	fs, err := r.Changes(context.Background(), Comparison{Old: old, New: r.Head})
	if err != nil || len(fs) != 1 || fs[0].Stats == nil || fs[0].Stats.Added != 0 || fs[0].Stats.Deleted != 0 {
		t.Fatal(fs, err)
	}
	write(t, d, "new name.txt", "one\nchanged\nextra\n")
	fs, err = r.Changes(context.Background(), Comparison{Scope: "unstaged"})
	if err != nil || len(fs) != 1 || fs[0].Stats.Added != 2 || fs[0].Stats.Deleted != 1 {
		t.Fatal(fs, err)
	}
}

func TestRefsReadConfiguredUpstreamWithoutChangingRepository(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "a", "root")
	g("add", "a")
	g("commit", "-m", "root")
	g("remote", "add", "origin", "/nonexistent/local-test-remote")
	g("update-ref", "refs/remotes/origin/different-name", "HEAD")
	g("branch", "--set-upstream-to=origin/different-name", "main")
	g("tag", "-a", "release", "-m", "annotated")
	index, _ := os.ReadFile(filepath.Join(d, ".git/index"))
	config, _ := os.ReadFile(filepath.Join(d, ".git/config"))
	head, _ := os.ReadFile(filepath.Join(d, ".git/HEAD"))
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := r.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]Ref{}
	for _, ref := range refs {
		seen[ref.Name] = ref
	}
	if seen["refs/heads/main"].Upstream != "refs/remotes/origin/different-name" {
		t.Fatal(refs)
	}
	if seen["refs/tags/release"].OID != r.Head || seen["refs/remotes/origin/different-name"].Upstream != "" {
		t.Fatal(refs)
	}
	for path, want := range map[string][]byte{"index": index, "config": config, "HEAD": head} {
		got, _ := os.ReadFile(filepath.Join(d, ".git", path))
		if string(got) != string(want) {
			t.Fatal("read changed", path)
		}
	}
}

// Full context must cover the tail beyond the old 100000-line approximation.
func TestFullPatchContextCoversEntireFileAndKeepsGitIgnoreSpace(t *testing.T) {
	d, g := fixture(t)
	var lines strings.Builder
	for i := 0; i < 100020; i++ {
		lines.WriteString("same\t line\n")
	}
	old := lines.String()
	write(t, d, "large.txt", old)
	g("add", ".")
	g("commit", "-m", "base")
	changed := strings.Replace(old, "same\t line\n", "changed line\nsame  line\n", 1)
	write(t, d, "large.txt", changed)
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	patch, err := r.PatchContext(context.Background(), Comparison{Scope: "unstaged", IgnoreSpace: true}, File{Path: "large.txt"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(patch), "@@ -1,100020 +1,100021 @@") {
		t.Fatalf("not complete context: %.200s", patch)
	}
	if strings.Contains(string(patch), "+same  line") {
		t.Fatal("ignore-space change reintroduced")
	}
}

func TestOpenPreservesGitDirectoryWhitespace(t *testing.T) {
	for _, name := range []string{"repo ", "line\nbreak", "repo\t"} {
		t.Run(name, func(t *testing.T) {
			base, g := fixture(t)
			// A trimmed path could silently select this other repository.
			g("init", "-b", "neighbor", filepath.Join(base, "repo"))
			root := filepath.Join(base, name)
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			g("-C", root, "init", "-b", "expected")
			g("-C", root, "commit", "--allow-empty", "-m", "selected repository")
			wantHead := g("-C", root, "rev-parse", "HEAD")
			actual, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}
			r, err := Open(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			if r.Path != actual || r.Common != filepath.Join(actual, ".git") || r.Branch != "expected" || r.Head != wantHead {
				t.Fatalf("unexpected repository path=%q common=%q branch=%q head=%q", r.Path, r.Common, r.Branch, r.Head)
			}
		})
	}
}

func TestCombinedLocalChangesPreserveRenameAndLiteralPaths(t *testing.T) {
	dir, g := fixture(t)
	write(t, dir, "old\tname", "one\ntwo\n")
	write(t, dir, ":image", "a\x00b")
	g("add", ".")
	g("commit", "-m", "base")
	old := g("rev-parse", "HEAD")
	g("mv", "old\tname", "new\nname")
	write(t, dir, ":image", "c\x00d")
	write(t, dir, "0\t0\t:name", "add\n")
	g("add", ".")
	g("commit", "-m", "changes")
	ctx := context.Background()
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	c := Comparison{Old: old, New: r.Head}
	want, err := r.ChangedPaths(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := r.ChangeLineStats(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	for i := range want {
		want[i].Stats = stats[want[i].Path]
	}
	got, err := r.Changes(ctx, c)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("combined diff disagrees with separate reads: %+v %+v %v", got, want, err)
	}
}
