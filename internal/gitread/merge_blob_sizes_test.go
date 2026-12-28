package gitread

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOneShotMergeBlobSizesIsBoundedAndRepositoryScoped(t *testing.T) {
	dir, git := fixture(t)
	name := "old\tand\nnew"
	write(t, dir, name, "old\n")
	git("add", ".")
	git("commit", "-qm", "old")
	old := git("rev-parse", "HEAD")
	write(t, dir, name, "new text\n")
	git("add", ".")
	git("commit", "-qm", "new")
	owner, stop := context.WithCancel(t.Context())
	defer stop()
	ctx := WithBinding(owner, NewBinding(Executor{}))
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	c := Comparison{Old: old, New: r.Head}
	cfg := BindingFromContext(ctx).Info().ConfigurationID
	slot := startMergeBlobSizes(ctx, owner, r, c, cfg, name)
	defer slot.read.stop()
	var cache MergeChanges
	cache.blobs = slot
	f := File{Status: "M", Path: name, OldPath: name}
	hint := cache.BlobHint(r, c, f)
	if _, _, ok := hint.Sizes(ctx, r, c, f, c.New); ok {
		t.Fatal("live replacement-aware read consumed original-object hint")
	}
	pinned := r.WithOriginalObjects(ctx)
	if !slices.Contains(command(pinned, r.Path, "rev-parse", "HEAD").Args, "--no-replace-objects") || slices.Contains(command(pinned, filepath.Join(r.Path, "submodule"), "rev-parse", "HEAD").Args, "--no-replace-objects") {
		t.Fatal("wrong repository pinned")
	}
	expect, other, supported := r.DiffBlobSizes(ctx, c.Old, name, c.New, name)
	got, n, ok := hint.Sizes(pinned, r, c, f, c.Old)
	if ok != supported || ok && (got != expect || n != other || n != 9 || got.Size != 4) {
		t.Fatal("unexpected literal path or side", got, n, ok)
	}
	if _, _, ok = hint.Sizes(pinned, r, c, f, c.New); ok {
		t.Fatal("one shot used twice")
	}
	idle := startMergeBlobSizes(ctx, owner, r, c, cfg, name)
	stop()
	select {
	case <-idle.read.done:
	case <-time.After(3 * time.Second):
		t.Fatal("idle metadata reader survived cancellation")
	}
}

func TestWholePrefetchedParentDoesNotAlsoScheduleChildren(t *testing.T) {
	var files []File
	for i := 0; i < 1400; i++ {
		root := "hot"
		if i >= 650 {
			root = []string{"a", "b", "c"}[i%3]
		}
		p := fmt.Sprintf("src/%s/tree/part%d/f%04d", root, i%3, i)
		files = append(files, File{Path: p, OldPath: p, Status: "M"})
	}
	early := earlyStatPrefix(files)
	if early != "src/hot/tree" {
		t.Fatal(early)
	}
	files = append(files, File{Path: "moved", OldPath: early + "/old", Status: "R100"})
	shards, ren := planStatShards(files, 4, early)
	if !ren[early+"/old"] || len(shards) < 3 || !slices.Equal(shards[0].paths, []string{early}) || !shards[1].renames {
		t.Fatal("missing early or rename group")
	}
	for _, f := range files {
		n := 0
		for _, s := range shards {
			if s.renames {
				continue
			}
			for _, p := range s.paths {
				if f.Path == p || strings.HasPrefix(f.Path, p+"/") {
					n++
				}
			}
		}
		if n != 1 {
			t.Fatal("ordinary path coverage", f.Path, n)
		}
	}
}

// If cancellation or early exit truncates the batch, one valid side is
// never enough to serve a hint. Do not depend on process pipe timing here.
func TestMergeBlobHintRejectsIncompletePairs(t *testing.T) {
	repo := &Repo{Path: "/test/merge"}
	c := Comparison{Old: strings.Repeat("a", 40), New: strings.Repeat("b", 40)}
	row := "100644 blob 4 " + c.Old + "\x00"
	for _, input := range []gitResult{
		{Output: []byte(row + row)},
		{Output: []byte(row + row + "missing\x00")},
		{Output: []byte(row + row + row), Err: context.Canceled},
	} {
		b := NewBinding(Executor{})
		b.runner = fakeGitRunner{run: func(context.Context, gitQuery) gitResult { return input }}
		ctx := WithBinding(t.Context(), b)
		slot := startMergeBlobSizes(ctx, ctx, repo, c, b.Info().ConfigurationID, "first")
		got, err := slot.read.wait(ctx)
		slot.read.stop()
		if got != nil || err != input.Err {
			t.Fatalf("incomplete result returned %+v, %v", got, err)
		}
	}
}
