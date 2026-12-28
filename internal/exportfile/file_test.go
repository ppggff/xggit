package exportfile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func replace(ctx context.Context, path string, produce func(context.Context, io.Writer) error) error {
	p, err := Prepare(ctx, path, produce)
	if err != nil {
		return err
	}
	defer p.Discard()
	return p.Install(false)
}

func TestFileIsReplacedWholeOrNotAtAll(t *testing.T) {
	for _, mode := range []string{"success", "shorter", "producer-error", "cancel", "cancel-before", "directory"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "out.bin")
			old := []byte("keep existing")
			if err := os.WriteFile(path, old, 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancel-before" {
				cancel()
			}
			if mode == "directory" {
				path = dir
			}
			sentinel := errors.New("fixture write failure")
			called := false
			data := bytes.Repeat([]byte{0, 255, 'x', '\n'}, 50000)
			if mode == "shorter" {
				data = []byte("short")
			}
			err := replace(ctx, path, func(ctx context.Context, w io.Writer) error {
				called = true
				if _, err := w.Write(data); err != nil {
					return err
				}
				if mode == "producer-error" {
					return sentinel
				}
				if mode == "cancel" {
					cancel()
				}
				return nil
			})
			if mode == "success" || mode == "shorter" {
				if err != nil {
					t.Fatal(err)
				}
				got, _ := os.ReadFile(path)
				if !bytes.Equal(got, data) {
					t.Fatal("bytes changed")
				}
			} else {
				if err == nil {
					t.Fatal("failure succeeded")
				}
				got, _ := os.ReadFile(filepath.Join(dir, "out.bin"))
				if !bytes.Equal(got, old) {
					t.Fatal("failed export overwrote destination")
				}
			}
			if mode == "cancel-before" && called {
				t.Fatal("canceled producer ran")
			}
			leftovers, _ := filepath.Glob(filepath.Join(dir, ".xggit-export-*"))
			if len(leftovers) != 0 {
				t.Fatal("temporary files leaked", leftovers)
			}
		})
	}
}

func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, ".xggit-export-*"))
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func write(text string) func(context.Context, io.Writer) error {
	return func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, text)
		return err
	}
}

func TestFileKnowsWhatItHolds(t *testing.T) {
	path, text := filepath.Join(t.TempDir(), "out"), strings.Repeat("binary\x00\xff", 20000)
	p, err := Prepare(t.Context(), path, write(text))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Discard()
	if p.Destination != path || p.Bytes != int64(len(text)) || p.Key != fmt.Sprintf("%x", sha256.Sum256([]byte(text))) {
		t.Error(p)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the file is in place before it is installed", err)
	}
}

func TestWriterTakesNothingAfterGivingUp(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	var after error
	if _, err := Prepare(ctx, filepath.Join(t.TempDir(), "out"), func(_ context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, "before"); err != nil {
			t.Error(err)
		}
		cancel()
		_, after = io.WriteString(w, "after")
		return nil
	}); err != context.Canceled || after != context.Canceled {
		t.Error(err, after)
	}
}

func TestExclusiveFileReplacesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out")
	for i, want := range []bool{true, false} {
		p, err := Prepare(t.Context(), path, write(fmt.Sprint(i)))
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Install(true); (err == nil) != want {
			t.Error(i, err)
		}
		p.Discard()
	}
	if data, err := os.ReadFile(path); string(data) != "0" || err != nil || len(leftovers(t, dir)) != 0 {
		t.Error(string(data), err, leftovers(t, dir))
	}
}

func TestLongWriteStopsBetweenItsPieces(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	var got bytes.Buffer
	n, err := contextWriter{ctx, writerFunc(func(p []byte) (int, error) {
		cancel()
		return got.Write(p)
	})}.Write(make([]byte, 200<<10))
	if err != context.Canceled || n != 64<<10 || got.Len() != n {
		t.Error(n, err, got.Len())
	}
	if n, err := (contextWriter{t.Context(), writerFunc(func(p []byte) (int, error) { return len(p) - 1, nil })}).Write(make([]byte, 10)); err != io.ErrShortWrite || n != 9 {
		t.Error(n, err)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestHandoffLeavesNoFile(t *testing.T) {
	dir := t.TempDir()
	file := func() *File {
		p, err := Prepare(t.Context(), filepath.Join(dir, "out"), write("x"))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	var taken Handoff
	p := file()
	if err := taken.Put(p); err != nil || taken.Take() != p || taken.Take() != nil {
		t.Error("a file is not handed over once", err)
	}
	taken.Discard()
	if len(leftovers(t, dir)) != 1 {
		t.Error("a file that was taken has been removed")
	}
	p.Discard()

	var late Handoff
	late.Discard()
	if err := late.Put(file()); err != context.Canceled || late.Take() != nil || len(leftovers(t, dir)) != 0 {
		t.Error("a file came after giving up", err, leftovers(t, dir))
	}
	for range 30 {
		var h Handoff
		p := file()
		var wg sync.WaitGroup
		wg.Go(func() { _ = h.Put(p) })
		wg.Go(h.Discard)
		wg.Wait()
		if names := leftovers(t, dir); len(names) != 0 {
			t.Fatal(names)
		}
	}
}

func TestUnused(t *testing.T) {
	dir := t.TempDir()
	for path, reason := range map[string]string{
		"": "", filepath.Join(dir, "new"): "", "theme.json": "导出路径须为绝对路径", dir: "导出文件已存在，请使用保存对话框确认替换",
	} {
		if err := Unused(path); reason == "" && err != nil || reason != "" && (err == nil || err.Error() != reason) {
			t.Error(path, err)
		}
	}
	if err := Unused(filepath.Join(dir, strings.Repeat("n", 5000))); err == nil {
		t.Error("a path that cannot be looked at was accepted")
	}
}

// Simulate a caller canceling at the final check, after the write and
// explicit close. No dependency on the local disk's sync latency.
type cancelBeforeReturn struct {
	context.Context
	cancel context.CancelFunc
	checks int
}

func (c *cancelBeforeReturn) Err() error {
	c.checks++
	if c.checks == 3 {
		c.cancel()
	}
	return c.Context.Err()
}
func TestCanceledAfterFlushIsNotHandedToCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	f, err := Prepare(&cancelBeforeReturn{Context: ctx, cancel: cancel}, filepath.Join(dir, "out"), func(context.Context, io.Writer) error { return nil })
	if f != nil || !errors.Is(err, context.Canceled) || len(leftovers(t, dir)) != 0 {
		t.Fatal("late cancellation handed off or left a file", f, err)
	}
}
