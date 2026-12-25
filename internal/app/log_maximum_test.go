package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"xggit/internal/diagnostic"
	"xggit/internal/exportfile"
	"xggit/internal/feature/logs"
)

// Opt-in maximum-retention measurement, never the daily store. The two cases
// stress record cardinality and captured-body size separately.
func TestDiagnosticMaximumArchiveMeasurement(t *testing.T) {
	if os.Getenv("XGGIT_LOG_MAXIMUM") != "1" {
		t.Skip("opt-in 64 MiB archive measurement")
	}
	for _, detailed := range []bool{false, true} {
		t.Run(fmt.Sprintf("detailed=%t", detailed), func(t *testing.T) {
			dir := t.TempDir()
			cfg := diagnostic.Defaults()
			cfg.FileMiB, cfg.Files, cfg.Days, cfg.OutputKiB = 8, 8, 0, 1024
			var expected int
			var diskBytes int64
			body := bytes.Repeat([]byte("x"), 1<<20)
			now := time.Now().Add(-time.Hour).Truncate(time.Second).Add(123 * time.Nanosecond)
			for file := 0; file < 8; file++ {
				name := fmt.Sprintf("read-%d.jsonl", 7-file)
				if file == 7 {
					name = "read-current.jsonl"
				}
				f, err := os.Create(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				w := bufio.NewWriter(f)
				size := 0
				for record := 0; ; record++ {
					e := diagnostic.Entry{ID: uint64(expected + 1), Run: "0123456789abcdef01234567", Started: now.Add(time.Duration(expected) * time.Millisecond), Kind: "git", Operation: "log", Repository: "repo-1", Result: "ok"}
					if detailed && record < 5 {
						e.Detail = &diagnostic.Detail{Executable: "git", Stdout: body, OutputBytes: int64(len(body))}
					}
					line, err := json.Marshal(e)
					if err != nil {
						t.Fatal(err)
					}
					if size+len(line)+1 > cfg.FileBytes() {
						break
					}
					w.Write(line)
					w.WriteByte('\n')
					size += len(line) + 1
					expected++
				}
				if err := w.Flush(); err != nil {
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
				diskBytes += int64(size)
			}
			if diskBytes < 63<<20 {
				t.Fatal("fixture did not approach capacity", diskBytes)
			}
			s := diagnostic.New()
			s.Configure(cfg)
			prior := diagnostic.Default
			diagnostic.Default = s
			defer func() {
				diagnostic.Default = prior
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if !s.Close(ctx) {
					t.Error("close timed out")
				}
			}()
			measure := func(name string, fn func()) {
				runtime.GC()
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				var peak atomic.Uint64
				peak.Store(before.HeapAlloc)
				stop := make(chan struct{})
				done := make(chan struct{})
				go func() {
					defer close(done)
					tick := time.NewTicker(5 * time.Millisecond)
					defer tick.Stop()
					for {
						select {
						case <-stop:
							return
						case <-tick.C:
							var m runtime.MemStats
							runtime.ReadMemStats(&m)
							if m.HeapAlloc > peak.Load() {
								peak.Store(m.HeapAlloc)
							}
						}
					}
				}()
				began := time.Now()
				fn()
				elapsed := time.Since(began)
				close(stop)
				<-done
				runtime.ReadMemStats(&after)
				runtime.GC()
				var live runtime.MemStats
				runtime.ReadMemStats(&live)
				t.Logf("phase=%s elapsed=%s alloc=%d peak_heap_sampled=%d heap_live=%d records=%d disk=%d", name, elapsed, after.TotalAlloc-before.TotalAlloc, max(peak.Load(), after.HeapAlloc), live.HeapAlloc, expected, diskBytes)
			}
			a := &App{prefs: defaults()}
			setLogs(a, func(v *logs.Saved) { v.DiagnosticSource = "全部运行" })
			var shown []diagnostic.Entry
			measure("open-and-archive", func() {
				s.StartDisk(dir)
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				entries, err := s.Archive(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if len(entries) != expected {
					t.Fatal(len(entries), expected)
				}
				a.logs.Adopt(logs.NewSnapshot(s.Run(), entries, nil))
				shown = diagnostic.MergeEntries(entries, nil, s.Run())
			})
			var legacyRows []diagnostic.Entry
			measure("legacy-default-filter", func() {
				for _, e := range shown {
					legacyRows = append(legacyRows, e)
				}
				if len(legacyRows) > diagnostic.ArchiveCapacity {
					legacyRows = legacyRows[len(legacyRows)-diagnostic.ArchiveCapacity:]
				}
				if len(legacyRows) != 2000 {
					t.Fatal("reference display cap")
				}
			})
			runtime.KeepAlive(legacyRows)
			legacyRows = nil
			measure("default-filter", func() {
				if logState(a).Visible != 2000 {
					t.Fatal("display cap")
				}
			})
			measure("rare-query", func() {
				setLogs(a, func(v *logs.Saved) { v.Logs.Query = "no-such-fixture" })
				if logState(a).Visible != 0 {
					t.Fatal("unexpected result")
				}
			})
			// Reference the old materialize/format/copy pipeline with the same
			// retained UI so peak comparisons do not rely on different liveness.
			measure("legacy-bundle-export", func() {
				entries, err := s.Archive(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				entries = diagnostic.MergeEntries(entries, s.Snapshot(), s.Run())
				var out strings.Builder
				for i := len(entries) - 1; i >= 0; i-- {
					e := entries[i]
					out.WriteString(diagnostic.Lines([]diagnostic.Entry{e}, time.Now()))
					if e.Detail != nil {
						data, _ := json.Marshal(e.Detail)
						out.WriteString("Git detail JSON (byte streams are base64):\n")
						out.Write(data)
						out.WriteByte('\n')
					}
				}
				data := []byte(fmt.Sprintf("reference legacy report\n%s", out.String()))
				if err := exportMeasured(filepath.Join(dir, "legacy-export.txt"), func(_ context.Context, out io.Writer) error { _, err := out.Write(data); return err }); err != nil {
					t.Fatal(err)
				}
				t.Logf("legacy_export_bytes=%d", len(data))
			})
			measure("bundle-export", func() {
				var bundle bytes.Buffer
				err := diagnostic.Default.CaptureExport("maximum synthetic fixture", time.Now()).WriteBundle(context.Background(), &bundle)
				data := bundle.Bytes()
				if err != nil {
					t.Fatal(err)
				}
				if err := exportMeasured(filepath.Join(dir, "export.txt"), func(_ context.Context, out io.Writer) error { _, err := out.Write(data); return err }); err != nil {
					t.Fatal(err)
				}
				t.Logf("export_bytes=%d", len(data))
			})
			measure("stream-bundle-export", func() {
				path := filepath.Join(dir, "stream-export.txt")
				if err := exportMeasured(path, func(ctx context.Context, out io.Writer) error {
					return diagnostic.Default.CaptureExport("maximum synthetic fixture", time.Now()).WriteBundle(ctx, out)
				}); err != nil {
					t.Fatal(err)
				}
				st, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("stream_export_bytes=%d", st.Size())
			})
			runtime.KeepAlive(a)
		})
	}
}

func exportMeasured(path string, write func(context.Context, io.Writer) error) error {
	p, err := exportfile.Prepare(context.Background(), path, write)
	if err != nil {
		return err
	}
	defer p.Discard()
	return p.Install(false)
}
