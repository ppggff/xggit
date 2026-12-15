package gitread

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBatchAndRangeAcrossBindings(t *testing.T) {
	d, g := fixture(t)
	const name = "one #$' [1].txt"
	write(t, d, name, "first\n\n")
	write(t, d, "empty", "")
	write(t, d, "binary", "\x00\xff\x01\x02hello")
	write(t, d, "large", strings.Repeat("z", 3<<20)+"tail")
	if err := os.Symlink(name, filepath.Join(d, "link")); err != nil {
		t.Fatal(err)
	}
	g("add", ".")
	g("commit", "-m", "input")
	write(t, d, name, "index")
	g("add", name)
	write(t, d, name, "worktree")
	for _, backend := range []string{"local", "ssh-helper"} {
		t.Run(backend, func(t *testing.T) {
			ctx, loc := t.Context(), d
			if backend == "ssh-helper" {
				cfg := fakeSSH(t, "file-fixture")
				ctx, loc = WithSSH(ctx, cfg), cfg.Location(d)
			}
			r, err := Open(ctx, loc)
			if err != nil {
				t.Fatal(err)
			}
			paths := []string{"empty", "binary", "none", name, "large", "link", name}
			blobs, err := r.TreeBlobs(ctx, r.Head, paths, 1024, 4096)
			if err != nil || len(blobs) != len(paths) {
				t.Fatal(err, len(blobs))
			}
			for i, b := range blobs {
				if b.File.Path != paths[i] {
					t.Fatal("order", i, b.File)
				}
			}
			if blobs[0].Err != nil || len(blobs[0].Data) != 0 || string(blobs[1].Data) != "\x00\xff\x01\x02hello" || !errors.Is(blobs[2].Err, os.ErrNotExist) || string(blobs[3].Data) != "first\n\n" || !errors.Is(blobs[4].Err, ErrLimit) || !errors.Is(blobs[5].Err, ErrUnsupported) || string(blobs[6].Data) != "first\n\n" {
				t.Fatal(blobs)
			}
			for _, tc := range []struct {
				rev, path string
				offset    int64
				length    int
				want      string
				size      int64
			}{
				{r.Head, "binary", 0, 3, "\x00\xff\x01", 9},
				{r.Head, "binary", 7, 100, "lo", 9},
				{r.Head, "empty", 0, 3, "", 0},
				{r.Head, "large", 0, 8, "zzzzzzzz", 3<<20 + 4},
				{r.Head, "large", 3 << 20, 4, "tail", 3<<20 + 4},
				{"INDEX", name, 2, 4, "dex", 5},
				{"WORKTREE", name, 2, 3, "rkt", 8},
			} {
				got, e := r.BlobRange(ctx, tc.rev, tc.path, tc.offset, tc.length)
				if e != nil || string(got.Data) != tc.want || got.Size != tc.size {
					t.Fatal(tc, e, got)
				}
			}
			if _, e := r.BlobRange(ctx, r.Head, "empty", 1, 1); !errors.Is(e, ErrOffset) {
				t.Fatal(e)
			}
			if _, e := r.BlobRange(ctx, r.Head, "link", 0, 3); !errors.Is(e, ErrUnsupported) {
				t.Fatal(e)
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if _, e := r.BlobRange(canceled, r.Head, name, 0, 2); e == nil {
				t.Fatal("ignored cancellation")
			}
		})
	}
}
