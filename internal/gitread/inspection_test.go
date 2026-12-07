package gitread

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTagObjectsAndNonCommitReferences(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "file", "payload\n")
	g("add", ".")
	g("commit", "-m", "initial")
	commit := g("rev-parse", "HEAD")
	blob := g("rev-parse", "HEAD:file")
	tree := g("rev-parse", "HEAD^{tree}")
	g("tag", "light")
	g("tag", "-a", "annotated", "-m", "Tag body\n\nMore detail")
	g("tag", "blob", blob)
	g("tag", "-a", "tree", "-m", "Tree tag", tree)
	g("tag", "-a", "nested", "-m", "Outer", "refs/tags/annotated")
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := r.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]Ref{}
	for _, ref := range refs {
		found[ref.Name] = ref
	}
	for _, name := range []string{"light", "annotated", "blob", "tree", "nested"} {
		if _, ok := found["refs/tags/"+name]; !ok {
			t.Fatal("missing tag", name)
		}
	}
	if found["refs/tags/blob"].IsCommit() || found["refs/tags/tree"].IsCommit() || !found["refs/tags/nested"].IsCommit() {
		t.Fatal("tag target classification", refs)
	}
	for _, tc := range []struct {
		name, typ, oid string
		annotated      bool
	}{{"light", "commit", commit, false}, {"annotated", "commit", commit, true}, {"blob", "blob", blob, false}, {"tree", "tree", tree, true}, {"nested", "commit", commit, true}} {
		info, err := r.TagInfo(context.Background(), "refs/tags/"+tc.name)
		if err != nil || info.Target != tc.oid || info.TargetType != tc.typ || info.Annotated != tc.annotated {
			t.Fatal(tc, info, err)
		}
	}
	info, _ := r.TagInfo(context.Background(), "refs/tags/annotated")
	if !strings.Contains(info.Message, "More detail") || !strings.Contains(info.Tagger, "test@example.test") {
		t.Fatal("lost annotation", info)
	}
	// A details page can stay bound to its original object when the ref moves.
	old := info.OID
	g("tag", "-f", "annotated", blob)
	info, err = r.TagInfo(context.Background(), old)
	if err != nil || info.Target != commit {
		t.Fatal("tag object identity changed", info, err)
	}
}
func TestSubmoduleVersionLocalStateAndReadOnly(t *testing.T) {
	d, g := fixture(t)
	child, cg := fixture(t)
	write(t, child, "file", "one\n")
	cg("add", ".")
	cg("commit", "-m", "one")
	one := cg("rev-parse", "HEAD")
	write(t, child, "file", "two\n")
	cg("add", ".")
	cg("commit", "-m", "two")
	two := cg("rev-parse", "HEAD")
	if err := os.MkdirAll(filepath.Join(d, "modules"), 0700); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(d, "modules/demo")
	g("clone", "--no-hardlinks", child, local)
	g("-C", local, "checkout", one)
	g("update-index", "--add", "--cacheinfo", "160000,"+two+",modules/demo")
	g("update-index", "--add", "--cacheinfo", "160000,"+two+",modules/uninitialized")
	g("commit", "-m", "modules")
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(d, ".git/index"))
	childBefore, _ := os.ReadFile(filepath.Join(local, ".git/index"))
	entry, err := r.FileEntry(context.Background(), r.Head, "modules/demo")
	if err != nil || entry.Mode != "160000" || entry.OID != two {
		t.Fatal("gitlink entry missing", entry, err)
	}
	info, err := r.Submodule(context.Background(), r.Head, "modules/demo")
	if err != nil || !info.Initialized || info.Recorded != two || info.LocalHead != one || !info.HasRecorded || info.Dirty {
		t.Fatal(info, err)
	}
	write(t, local, "file", "dirty\n")
	info, err = r.Submodule(context.Background(), "INDEX", "modules/demo")
	if err != nil || !info.Dirty || info.Recorded != two {
		t.Fatal(info, err)
	}
	info, err = r.Submodule(context.Background(), r.Head, "modules/uninitialized")
	if err != nil || info.Initialized || info.Recorded != two {
		t.Fatal(info, err)
	}
	after, _ := os.ReadFile(filepath.Join(d, ".git/index"))

	childAfter, _ := os.ReadFile(filepath.Join(local, ".git/index"))
	if sha256.Sum256(childBefore) != sha256.Sum256(childAfter) {
		t.Fatal("inspection wrote child index")
	}
	if sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("submodule inspection wrote parent index")
	}
	if err := os.Symlink(child, filepath.Join(d, "modules/uninitialized")); err != nil {
		t.Fatal(err)
	}
	info, err = r.Submodule(context.Background(), r.Head, "modules/uninitialized")
	if err != nil || info.Initialized || info.LocalError == "" {
		t.Fatal("escaped child inspected", info, err)
	}
}

func TestCommandOutputCapCannotBeBypassedByCopy(t *testing.T) {
	out := &capped{limit: 8}
	// Hide the source WriterTo to exercise io.Copy's destination fast path.
	_, err := io.Copy(out, struct{ io.Reader }{strings.NewReader(strings.Repeat("x", 32))})
	if !errors.Is(err, ErrLimit) || len(out.Bytes()) > 8 {
		t.Fatal("copy bypassed cap", err, len(out.Bytes()))
	}
	d, g := fixture(t)
	g("commit", "--allow-empty", "-m", "root")
	_, err = run(context.Background(), d, 8, "rev-parse", "HEAD")
	if !errors.Is(err, ErrLimit) {
		t.Fatal("subprocess bypassed cap", err)
	}
}

func TestAbsorbedSubmoduleWorktreeUsesCheckoutPath(t *testing.T) {
	parent, g := fixture(t)
	child, cg := fixture(t)
	cg("commit", "--allow-empty", "-m", "child")
	g("-c", "protocol.file.allow=always", "submodule", "add", child, "modules/demo")
	g("commit", "-am", "add submodule")
	local := filepath.Join(parent, "modules/demo")
	repo, err := Open(context.Background(), local)
	if err != nil {
		t.Fatal(err)
	}
	// Also check from a linked checkout: main must never become that caller's path.
	linked := filepath.Join(t.TempDir(), "linked")
	g("-C", local, "worktree", "add", "--detach", linked)
	canonicalLocal, _ := filepath.EvalSymlinks(local)
	canonicalLinked, _ := filepath.EvalSymlinks(linked)
	for _, path := range []string{local, linked} {
		r, err := Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		index := filepath.Join(repo.Common, "index")
		before, err := os.ReadFile(index)
		if err != nil {
			t.Fatal(err)
		}
		trees, err := r.Worktrees(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(trees) != 2 || trees[0].Path != canonicalLocal || trees[1].Path != canonicalLinked {
			t.Fatalf("from %s: %+v", path, trees)
		}
		after, err := os.ReadFile(index)
		if err != nil {
			t.Fatal(err)
		}
		if sha256.Sum256(before) != sha256.Sum256(after) {
			t.Fatal("worktree query changed index")
		}
	}
}

func TestFixedDiffBlobSizesPreservesLiteralSides(t *testing.T) {
	dir, git := fixture(t)
	oldName, newName := "old\tname", "new\nname"
	write(t, dir, oldName, "before")
	git("add", "--", oldName)
	git("commit", "-qm", "old")
	old := git("rev-parse", "HEAD")
	git("mv", "--", oldName, newName)
	write(t, dir, newName, "after contents")
	if err := os.Chmod(filepath.Join(dir, newName), 0755); err != nil {
		t.Fatal(err)
	}
	git("add", "--", newName)
	git("commit", "-qm", "new")
	ctx := context.Background()
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	probe := exec.Command("git", "-C", dir, "cat-file", "-Z", diffBlobInfoFormat)
	probe.Stdin = strings.NewReader(r.Head + ":" + newName + "\x00")
	if b, e := probe.Output(); e != nil || !strings.HasPrefix(string(b), "100755 blob ") {
		t.Skip("Git lacks batch tree mode output or executable bit")
	}
	info, other, ok := r.DiffBlobSizes(ctx, r.Head, newName, old, oldName)
	if !ok || info.Mode != "100755" || info.Size != 14 || other != 6 || info.OID != git("rev-parse", r.Head+":"+newName) {
		t.Fatal("renamed literal paths", info, other, ok)
	}
	info, other, ok = r.DiffBlobSizes(ctx, old, oldName, r.Head, newName)
	if !ok || info.Mode != "100644" || info.Size != 6 || other != 14 || info.OID != git("rev-parse", old+":"+oldName) {
		t.Fatal("old side", info, other, ok)
	}
	_, other, ok = r.DiffBlobSizes(ctx, r.Head, newName, old, newName)
	if !ok || other != 0 {
		t.Fatal("missing opposite side", other, ok)
	}
	if _, _, ok = r.DiffBlobSizes(ctx, r.Head, oldName, old, newName); ok {
		t.Fatal("missing selected side must use normal inspection")
	}
}
