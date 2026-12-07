//go:build darwin || linux

package gitread

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRepositorySpecialFilesAndReplacementRace(t *testing.T) {
	dir, _ := fixture(t)
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	fileBackends(t, dir, func(t *testing.T, r *Repo, ctx context.Context) {
		if _, err := r.WorkingFileContext(ctx, "pipe", 4096); err == nil {
			t.Fatal("FIFO opened")
		}
		if _, err := r.BlobSize(ctx, "WORKTREE", "pipe"); err == nil {
			t.Fatal("FIFO treated as ordinary file")
		}
	})
	for _, replacement := range []string{"fifo", "symlink", "file"} {
		t.Run(replacement, func(t *testing.T) {
			write(t, dir, "victim", "expected")
			write(t, dir, "other", "must not be returned")
			b := NewBinding(Executor{})
			b.files = localFiles{openFile: func(root *os.Root, name string) (*os.File, error) {
				// Force replacement exactly after Lstat and before OpenFile.
				if err := os.Remove(filepath.Join(dir, "victim")); err != nil {
					t.Fatal(err)
				}
				switch replacement {
				case "fifo":
					if err := syscall.Mkfifo(filepath.Join(dir, "victim"), 0600); err != nil {
						t.Fatal(err)
					}
				case "symlink":
					if err := os.Symlink("other", filepath.Join(dir, "victim")); err != nil {
						t.Fatal(err)
					}
				case "file":
					if err := os.Rename(filepath.Join(dir, "other"), filepath.Join(dir, "victim")); err != nil {
						t.Fatal(err)
					}
				}
				return root.OpenFile(name, os.O_RDONLY|nonblockingReadFlag, 0)
			}}
			r := &Repo{Path: dir}
			ctx := WithBinding(context.Background(), b)
			start := time.Now()
			data, err := r.WorkingFileContext(ctx, "victim", 4096)
			if err == nil || len(data) != 0 || time.Since(start) > time.Second {
				t.Fatal("replacement was read or blocked", replacement, err, string(data))
			}
			if err := os.Remove(filepath.Join(dir, "victim")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
