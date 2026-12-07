package gitread

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBlobSizeHintNeverAuthorizesExtraBytes(t *testing.T) {
	dir, git := fixture(t)
	body := []byte("INDEX changed after size probe\n")
	if err := os.WriteFile(filepath.Join(dir, "hint.txt"), body, 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "hint.txt")
	r, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, hint := range []int64{-1, 0, 1, int64(len(body))} {
		if b, err := r.BlobWithSizeHint(context.Background(), "INDEX", "hint.txt", 4, hint); !errors.Is(err, ErrLimit) || len(b) != 0 {
			t.Fatal("stale hint bypassed cap", hint, len(b), err)
		}
		if b, err := r.BlobWithSizeHint(context.Background(), "WORKTREE", "hint.txt", 4, hint); !errors.Is(err, ErrLimit) || len(b) != 0 {
			t.Fatal("hint bypassed file adapter", hint, len(b), err)
		}
	}
	if b, err := r.BlobWithSizeHint(context.Background(), "INDEX", "hint.txt", len(body), 1); err != nil || string(b) != string(body) {
		t.Fatal("hint changed content", string(b), err)
	}
	if _, err := r.BlobWithSizeHint(context.Background(), "INDEX", "absent.txt", 100, 0); err == nil {
		t.Fatal("hint fabricated missing content")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.BlobWithSizeHint(canceled, "INDEX", "hint.txt", 100, 0); !errors.Is(err, context.Canceled) {
		t.Fatal("hint bypassed cancellation", err)
	}
}
