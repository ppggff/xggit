package gitread

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkingFileReadSizeLimitsAndPaths(t *testing.T) {
	for _, mode := range []string{"local", "helper", "sftp", "tools"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			ctx := context.Background()
			r := &Repo{Path: dir, Common: filepath.Join(dir, ".git")}
			if mode != "local" {
				cfg := fakeSSH(t, "bounded-read")
				cfg.Adapter = "ssh-helper"
				if mode != "helper" {
					cfg = nativeFixtureConfig(t, mode)
				}
				b := NewBinding(Executor{SSH: cfg})
				ctx = WithBinding(ctx, b)
				r.Endpoint = cfg
				r.binding = b
			}
			body := bytes.Repeat([]byte("abcd\x00\xff\n"), 40000)
			name := "中文 '\n.bin"
			if e := os.WriteFile(filepath.Join(dir, name), body, 0600); e != nil {
				t.Fatal(e)
			}
			data, n, e := r.WorkingFileWithSize(ctx, name, len(body))
			if e != nil || n != int64(len(body)) || !bytes.Equal(data, body) {
				t.Fatal(len(data), n, e)
			}
			data, n, e = r.WorkingFileWithSize(ctx, name, 100)
			if !errors.Is(e, ErrLimit) || n != int64(len(body)) || len(data) != 0 {
				t.Fatal("oversize preflight lost", n, e)
			}
			if e := os.Symlink("target\n\n", filepath.Join(dir, "link")); e != nil {
				t.Fatal(e)
			}
			data, n, e = r.WorkingFileWithSize(ctx, "link", 100)
			if e != nil || n != int64(len("target\n\n")) || string(data) != "target\n\n" {
				t.Fatal(n, e)
			}
			data, n, e = r.WorkingFileWithSize(ctx, "link", 1)
			if !errors.Is(e, ErrLimit) || n != int64(len("target\n\n")) || len(data) != 0 {
				t.Fatal(n, e)
			}
			for _, name := range []string{"../outside", "/absolute"} {
				if _, _, e := r.WorkingFileWithSize(ctx, name, 100); e == nil {
					t.Fatal("unsafe path accepted", name)
				}
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if _, _, e := r.WorkingFileWithSize(canceled, name, 100); !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
		})
	}
}

func TestFileEntrySizeFromFreshGitMetadata(t *testing.T) {
	dir, git := fixture(t)
	if e := os.WriteFile(filepath.Join(dir, "sized.txt"), []byte("12345\n"), 0600); e != nil {
		t.Fatal(e)
	}
	git("add", ".")
	git("commit", "-qm", "size")
	r, e := Open(context.Background(), dir)
	if e != nil {
		t.Fatal(e)
	}
	f, known, e := r.FileEntrySize(context.Background(), r.Head, "sized.txt")
	if e != nil || !known || f.Size != 6 || f.Mode != "100644" {
		t.Fatal(f, known, e)
	}
	_, known, e = r.FileEntrySize(context.Background(), "INDEX", "sized.txt")
	if e != nil || known {
		t.Fatal("index size treated immutable", known, e)
	}
}

func TestFileEntryMissingBlobKeepsIdentity(t *testing.T) {
	dir, git := fixture(t)
	if e := os.WriteFile(filepath.Join(dir, "missing.txt"), []byte("unavailable body\n"), 0600); e != nil {
		t.Fatal(e)
	}
	git("add", ".")
	git("commit", "-qm", "missing content")
	oid := git("rev-parse", "HEAD:missing.txt")
	if e := os.Remove(filepath.Join(dir, ".git", "objects", oid[:2], oid[2:])); e != nil {
		t.Fatal(e)
	}
	r, e := Open(context.Background(), dir)
	if e != nil {
		t.Fatal(e)
	}
	f, known, e := r.FileEntrySize(context.Background(), r.Head, "missing.txt")
	if e != nil || known || f.Mode != "100644" || f.OID != oid || f.Path != "missing.txt" {
		t.Fatal("lost missing-object entry", f, known, e)
	}
	if _, e := r.Blob(context.Background(), r.Head, "missing.txt", MaxBlob); !errors.Is(e, ErrObjectUnavailable) {
		t.Fatal(e)
	}
}

func TestNativeReadWithSizeStderrLimitDoesNotRetry(t *testing.T) {
	cfg := nativeFixtureConfig(t, "stderr")
	marker := filepath.Join(t.TempDir(), "channels")
	data, e := os.ReadFile(cfg.client)
	if e != nil {
		t.Fatal(e)
	}
	script := strings.Replace(string(data), "if [ \"$last\" = sftp ]; then\n", "if [ \"$last\" = sftp ]; then\nprintf x >> "+shellQuote(marker)+"\n", 1)
	if e := os.WriteFile(cfg.client, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	b := NewBinding(Executor{SSH: cfg})
	ctx := WithBinding(context.Background(), b)
	r := &Repo{Path: t.TempDir(), Endpoint: cfg, binding: b}
	start := time.Now()
	_, size, e := r.WorkingFileWithSize(ctx, "file", 100)
	if !errors.Is(e, ErrLimit) || size != -1 || time.Since(start) > 2*time.Second {
		t.Fatal(size, e, time.Since(start))
	}
	calls, e := os.ReadFile(marker)
	if e != nil || string(calls) != "x" {
		t.Fatal("SFTP budget error retried", string(calls), e)
	}
}
