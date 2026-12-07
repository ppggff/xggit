package gitread

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryObservationTransportsSameSizeEdit(t *testing.T) {
	for _, mode := range []string{"local", "helper", "sftp", "tools"} {
		t.Run(mode, func(t *testing.T) {
			d, g := fixture(t)
			name := "file ' 中文.txt"
			write(t, d, name, "base\n")
			g("add", ".")
			g("commit", "-m", "base")
			ctx := context.Background()
			location := d
			if mode != "local" {
				cfg := fakeSSH(t, "observe-fixture")
				var b *Binding
				if mode == "helper" {
					b = NewBinding(Executor{SSH: cfg})
				} else {
					cfg = nativeFixtureConfig(t, mode)
					b = NewBinding(Executor{SSH: cfg})
				}
				ctx = WithBinding(ctx, b)
				location = cfg.Location(d)
			}
			r, err := Open(ctx, location)
			if err != nil {
				t.Fatal(err)
			}
			index := filepath.Join(d, ".git", "index")
			beforeIndex, err := os.ReadFile(index)
			if err != nil {
				t.Fatal(err)
			}
			write(t, d, name, "edit\n")
			st, err := os.Stat(filepath.Join(d, name))
			if err != nil {
				t.Fatal(err)
			}
			first, err := r.Observe(ctx, true, name)
			if err != nil {
				t.Fatal(err)
			}
			write(t, d, name, "next\n")
			if err := os.Chtimes(filepath.Join(d, name), st.ModTime(), st.ModTime()); err != nil {
				t.Fatal(err)
			}
			second, err := r.Observe(ctx, true, name)
			if err != nil {
				t.Fatal(err)
			}
			if first.Worktree == second.Worktree || first.References != second.References {
				t.Fatal("same-size same-mtime visible edit missed")
			}
			afterIndex, _ := os.ReadFile(index)
			if string(beforeIndex) != string(afterIndex) {
				t.Fatal("observation wrote index")
			}
			if err := os.Remove(filepath.Join(d, name)); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(d, name), 0700); err != nil {
				t.Fatal(err)
			}
			write(t, d, name+"/child", "new child\n")
			g("branch", "external-directory-change")
			directory, err := r.Observe(ctx, true, name)
			if err != nil || directory.Worktree == second.Worktree || directory.References == second.References {
				t.Fatal("file-to-directory transition blocked Git observation", err)
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if _, err := r.Observe(canceled, true, name); err == nil {
				t.Fatal("ignored cancellation")
			}
		})
	}
}
