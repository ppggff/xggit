package gitread

import (
	"context"
	"reflect"
	"testing"
)

func TestContainingReferencesLocalNamesAndTagPeeling(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "file", "one\n")
	g("add", "file")
	g("commit", "-m", "root")
	root := g("rev-parse", "HEAD")
	g("branch", "same")
	g("tag", "same")
	g("tag", "-a", "annotated", "-m", "tag", root)
	g("tag", "-a", "nested", "-m", "nested", "annotated")
	g("tag", "blob", "HEAD:file")
	g("update-ref", "refs/remotes/origin/main", root)
	g("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ContainingReferences(context.Background(), root)
	want := []string{"refs/heads/main", "refs/heads/same", "refs/remotes/origin/main", "refs/tags/annotated", "refs/tags/nested", "refs/tags/same"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v %v", got, err)
	}
	orphan := g("commit-tree", g("rev-parse", "HEAD^{tree}"), "-m", "orphan")
	got, err = r.ContainingReferences(context.Background(), orphan)
	if err != nil || len(got) != 0 {
		t.Fatalf("unreferenced commit: %v %v", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = r.ContainingReferences(ctx, root); err == nil {
		t.Fatal("canceled query succeeded")
	}
	if _, err = r.ContainingReferences(context.Background(), "HEAD"); err == nil {
		t.Fatal("accepted mutable target")
	}
}
