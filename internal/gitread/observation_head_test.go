package gitread

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestObservedHeadFraming(t *testing.T) {
	for _, width := range []int{40, 64} {
		id := strings.Repeat("a", width)
		for _, target := range []string{"HEAD", "refs/heads/主线", "refs/remotes/origin/main"} {
			geometry := "true\n/path with spaces\nand newlines/.git\n"
			h, b, s, ok := splitObservedHead([]byte(id + "\n" + target + "\n" + geometry))
			want := target + "\n"
			if target == "HEAD" {
				want = ""
			}
			if !ok || string(h) != id+"\n" || string(b) != want || string(s) != geometry {
				t.Fatal(width, target, string(h), string(b), string(s))
			}
		}
		for _, bad := range []string{
			"", id + "\n", "bad\nHEAD\ntrue\n/x\n", id + "\nfalse\n/x\n", id + "\nunknown\ntrue\n/x\n", id + "\nrefs/heads/a\nmaybe\n/x\n", id + "\nHEAD\nfalse\n", id + "\nHEAD\nfalse\n/x",
		} {
			if _, _, _, ok := splitObservedHead([]byte(bad)); ok {
				t.Fatal("accepted ambiguous output", bad)
			}
		}
	}
}

func TestObservationHeadMatchesSeparateCommands(t *testing.T) {
	dir, git := fixture(t)
	ctx := t.Context()
	repo, e := Open(ctx, dir)
	if e != nil {
		t.Fatal(e)
	}
	// Keep the old descriptor throughout each external update. A repository
	// can move in and out of unborn or detached HEAD without being reopened.
	initiallyEmpty, err := repo.Observe(ctx, false, "")
	if err != nil {
		t.Fatal(err)
	}
	git("commit", "--allow-empty", "-qm", "first")
	repo, e = Open(ctx, dir)
	if e != nil {
		t.Fatal(e)
	}
	check := func() RepositoryObservation {
		t.Helper()
		separate := *repo
		separate.Head = ""
		want, e := separate.Observe(ctx, false, "")
		if e != nil {
			t.Fatal(e)
		}
		got, e := repo.Observe(ctx, false, "")
		if e != nil || got != want {
			t.Fatalf("reference fingerprint differs %v %v %v", got, want, e)
		}
		return got
	}
	if check() == initiallyEmpty {
		t.Fatal("first commit had no effect")
	}
	git("branch", "also-here")
	main := check()
	git("switch", "-q", "also-here")
	other := check()
	if other == main {
		t.Fatal("same-commit branch switch missed")
	}
	git("switch", "-q", "--detach", "main")
	if check() == other {
		t.Fatal("detachment missed")
	}
	git("symbolic-ref", "refs/heads/alias", "refs/heads/main")
	git("symbolic-ref", "HEAD", "refs/heads/alias")
	check()
	git("symbolic-ref", "HEAD", "refs/heads/unborn")
	check()
	git("symbolic-ref", "HEAD", "refs/heads/main")
	git("update-ref", "refs/heads/HEAD", repo.Head)
	check()
}

func TestObservationHeadDoesNotRetryTransportErrors(t *testing.T) {
	b := NewBinding(Executor{})
	ctx := WithBinding(t.Context(), b)
	repo := &Repo{Head: strings.Repeat("b", 40)}
	for _, failure := range []error{context.Canceled, context.DeadlineExceeded, ErrSSH, errors.New("broken pipe")} {
		calls := 0
		b.runner = fakeGitRunner{run: func(context.Context, gitQuery) gitResult { calls++; return gitResult{Err: failure} }}
		if _, _, _, e := repo.observationHead(ctx); !errors.Is(e, failure) || calls != 1 {
			t.Fatal("retried invalid head query", calls, e)
		}
	}
}
