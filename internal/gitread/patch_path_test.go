package gitread

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPatchFileDirectoryTransitions(t *testing.T) {
	dir, git := fixture(t)
	put := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0700); err != nil {
			t.Fatal(err)
		}
		write(t, dir, name, text+"\n")
	}
	const special = ":(glob)*[ab] space"
	put("node", "removed")
	put("dir/inner.txt", strings.Repeat("old child", 500))
	put(special, "literal")
	put("rename", "moved inside")
	put("from/old", "moved outside")
	put("swap", "swap source")
	put("target/sub", "other rename")
	git("add", ".")
	git("commit", "-m", "before")
	base := git("rev-parse", "HEAD")
	git("rm", "-r", ".")
	put("node/new.txt", strings.Repeat("new child", 500))
	put("dir", "added")
	put(special+"/child", "literal child")
	put("rename/deep/file", "moved inside")
	put("rename/sibling", "different")
	put("from", "moved outside")
	put("target", "swap source")
	put("swap/sub", "other rename")
	git("add", ".")
	git("commit", "-m", "after")
	head := git("rev-parse", "HEAD")
	git("read-tree", base)
	ctx := t.Context()
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Comparison{{Old: base, New: head}, {Old: head, New: base}, {Scope: "staged"}, {Scope: "unstaged"}} {
		files, err := r.Changes(ctx, c)
		want := 11
		if c.Scope == "unstaged" {
			// New children are untracked when the index holds the old tree.
			want = 7
		}
		if err != nil || len(files) != want {
			t.Fatalf("%+v: %+v %v", c, files, err)
		}
		for _, f := range files {
			for _, full := range []bool{false, true} {
				limit := MaxOutput
				if f.Path == "dir" || f.Path == "node" || f.Path == special {
					limit = 1024 // unrelated descendant patches exceed this
				}
				patch, err := r.PatchContextWithin(ctx, c, f, full, limit)
				if err != nil || bytes.Count(patch, []byte("diff --git ")) != 1 {
					t.Fatalf("%+v %+v full=%v err=%v patch=%.300s", c, f, full, err, patch)
				}
				if !bytes.HasPrefix(patch, []byte("diff --git a/"+f.OldPath+" b/"+f.Path+"\n")) {
					t.Fatalf("wrong patch for %+v: %.200s", f, patch)
				}
			}
		}
	}
}

func TestSingleFilePatchRetainsGitlinks(t *testing.T) {
	dir, git := fixture(t)
	write(t, dir, "text", "first\n")
	git("add", ".")
	git("commit", "-m", "base")
	old := git("rev-parse", "HEAD")
	write(t, dir, "text", "second\n")
	git("commit", "-am", "second")
	next := git("rev-parse", "HEAD")
	const name = "deps/lib*[1]?"
	link := func(path, id string) { git("update-index", "--add", "--cacheinfo", "160000,"+id+","+path) }
	link(name, old)
	link("from-module", old)
	link("removed", old)
	write(t, dir, "to-module", "before\n")
	git("add", "to-module")
	git("commit", "-m", "before")
	base := git("rev-parse", "HEAD")
	link(name, next)
	link("to-module", next)
	link("added", next)
	git("update-index", "--force-remove", "removed")
	write(t, dir, "from-module", "after\n")
	git("add", "from-module")
	git("commit", "-m", "after")
	head := git("rev-parse", "HEAD")
	git("read-tree", base)
	ctx := t.Context()
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Comparison{{Old: base, New: head}, {Old: head, New: base}, {Scope: "staged"}} {
		files, err := r.Changes(ctx, c)
		if err != nil || len(files) != 5 {
			t.Fatalf("%+v %v", files, err)
		}
		for _, f := range files {
			for _, full := range []bool{false, true} {
				got, err := r.PatchContext(ctx, c, f, full)
				from, to := c.Old, c.New
				if c.Scope == "staged" {
					from, to = head, base
				}
				want := git("--literal-pathspecs", "diff", "--no-color", "--ignore-submodules=none", from, to, "--", f.Path)
				if err != nil || !strings.Contains(want, "Subproject commit ") || strings.TrimSpace(string(got)) != want {
					t.Errorf("%s %s full=%v: %q, want %q: %v", f.Status, f.Path, full, got, want, err)
				}
			}
		}
	}
}
