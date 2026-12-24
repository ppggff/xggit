package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func installPreparedStreamFixture(ctx context.Context, path string, produce func(context.Context, io.Writer) error) error {
	p, err := prepareExport(ctx, path, produce)
	if err != nil {
		return err
	}
	defer p.discard()
	return p.install(false)
}

func TestStreamExportAtomicFailureCancellationAndBytes(t *testing.T) {
	for _, mode := range []string{"success", "producer-error", "cancel", "cancel-before", "directory"} {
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
			err := installPreparedStreamFixture(ctx, path, func(ctx context.Context, w io.Writer) error {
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
			if mode == "success" {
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
