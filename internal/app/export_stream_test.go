package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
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

func TestDiagnosticStreamFormatsKeepBytes(t *testing.T) {
	a := diagnosticCommandFixture(t)
	a.diagnostic.detail = a.diagnostic.entries[2]
	a.diagnostic.detailSection = "stderr"
	a.diagnostic.detailOpen, a.diagnostic.detailLoaded = true, true
	fileSelectionQueue(a)
	for _, scope := range []string{"record", "section", "filtered"} {
		v, err := a.resolveDiagnosticExport(cmdexec.Args{Scope: scope})
		if err != nil {
			t.Fatal(err)
		}
		write := v.stream
		var out bytes.Buffer
		if err := write(context.Background(), &out); err != nil {
			t.Fatal(err)
		}
		switch scope {
		case "record":
			if out.Len() == 0 || out.Bytes()[out.Len()-1] == '\n' {
				t.Fatal("record JSON format changed")
			}
		case "section":
			if !bytes.Equal(out.Bytes(), diagnosticSectionBytes(a.diagnostic.detail, "stderr")) {
				t.Fatal("raw bytes changed")
			}
		case "filtered":
			if out.String() != a.diagnosticReport() {
				t.Fatal("filtered format changed")
			}
		}
	}
}

type failExportWriter struct{ remaining int }

func (w *failExportWriter) Write(p []byte) (int, error) {
	if w.remaining <= 0 {
		return 0, io.ErrClosedPipe
	}
	n := min(len(p), w.remaining)
	w.remaining -= n
	if n < len(p) {
		return n, io.ErrClosedPipe
	}
	return n, nil
}
func TestDiagnosticStreamWriterPropagatesErrorsAndCancel(t *testing.T) {
	a := diagnosticCommandFixture(t)
	a.diagnostic.detail = a.diagnostic.entries[2]
	a.diagnostic.detailSection = "stderr"
	a.diagnostic.detailOpen, a.diagnostic.detailLoaded = true, true
	fileSelectionQueue(a)
	for _, scope := range []string{"record", "section", "filtered"} {
		v, err := a.resolveDiagnosticExport(cmdexec.Args{Scope: scope})
		if err != nil {
			t.Fatal(err)
		}
		write := v.stream
		if err := write(context.Background(), &failExportWriter{remaining: 1}); err == nil {
			t.Fatal("writer error ignored", scope)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := write(ctx, contextExportWriter{ctx, io.Discard}); !errors.Is(err, context.Canceled) {
			t.Fatal("canceled export succeeded", scope, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := diagnostic.Default.CaptureExport(a.diagnosticCapabilities(), time.Now()).WriteBundle(ctx, io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
