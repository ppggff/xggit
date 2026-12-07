package gitread

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRepositoryObservationRealFetchAndFileChanges(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "file.txt", "one\n")
	g("add", ".")
	g("commit", "-m", "one")
	clone := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.Command("git", "clone", d, clone).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	r, err := Open(t.Context(), clone)
	if err != nil {
		t.Fatal(err)
	}
	observe := func() RepositoryObservation {
		t.Helper()
		v, e := r.Observe(t.Context(), true, "file.txt")
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	before := observe()
	write(t, d, "file.txt", "two\n")
	g("commit", "-am", "two")
	g("branch", "new-remote")
	if out, err := exec.Command("git", "-C", clone, "fetch", "origin").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	after := observe()
	if before.References == after.References || before.Worktree != after.Worktree {
		t.Fatal("fetch fingerprint", before, after)
	}
	for _, contents := range []string{"edit one\n", "edit two, still dirty\n"} {
		write(t, clone, "file.txt", contents)
		next := observe()
		if next.Worktree == after.Worktree {
			t.Fatal("missed repeated edit")
		}
		after = next
	}
	write(t, clone, "new.txt", "new")
	next := observe()
	if next.Worktree == after.Worktree {
		t.Fatal("missed untracked")
	}
	after = next
	if e := os.Remove(filepath.Join(clone, "file.txt")); e != nil {
		t.Fatal(e)
	}
	next = observe()
	if next.Worktree == after.Worktree {
		t.Fatal("missed deletion")
	}
	after = next
	if out, err := exec.Command("git", "-C", clone, "add", "-A").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if next = observe(); next.Worktree == after.Worktree {
		t.Fatal("missed index change")
	}
	g("pack-refs", "--all")
	original, e := Open(t.Context(), d)
	if e != nil {
		t.Fatal(e)
	}
	first, e := original.Observe(t.Context(), false, "")
	if e != nil {
		t.Fatal(e)
	}
	g("branch", "-D", "new-remote")
	second, e := original.Observe(t.Context(), false, "")
	if e != nil || first.References == second.References {
		t.Fatal("packed ref deletion", e)
	}
	linked := filepath.Join(t.TempDir(), "linked")
	g("worktree", "add", "-b", "linked", linked)
	lr, e := Open(t.Context(), linked)
	if e != nil {
		t.Fatal(e)
	}
	l1, e := lr.Observe(t.Context(), true, "file.txt")
	if e != nil {
		t.Fatal(e)
	}
	g("branch", "shared-ref")
	l2, e := lr.Observe(t.Context(), true, "file.txt")
	if e != nil || l1.References == l2.References {
		t.Fatal("linked shared refs", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = lr.Observe(ctx, true, ""); e == nil {
		t.Fatal("cancellation ignored")
	}
}
func TestRepositoryObservationDetectsDeepeningWithoutRefMove(t *testing.T) {
	d, g := fixture(t)
	for _, body := range []string{"one", "two", "three"} {
		write(t, d, "file", body)
		g("add", "file")
		g("commit", "-m", body)
	}
	clone := filepath.Join(t.TempDir(), "shallow")
	if out, e := exec.Command("git", "clone", "--depth=1", "file://"+d, clone).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	r, e := Open(t.Context(), clone)
	if e != nil {
		t.Fatal(e)
	}
	before, e := r.Observe(t.Context(), false, "")
	if e != nil {
		t.Fatal(e)
	}
	if out, e := exec.Command("git", "-C", clone, "fetch", "--deepen=1").CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	after, e := r.Observe(t.Context(), false, "")
	if e != nil || after.References == before.References {
		t.Fatal("missed shallow boundary movement", e)
	}
}
