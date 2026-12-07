package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/diagnostic"
)

// Measures warmed UI construction/layout, not native paint or input latency.
func BenchmarkDiagnosticDetailFrame(b *testing.B) {
	for _, size := range []int{64 << 10, 1 << 20} {
		for _, binary := range []bool{false, true} {
			b.Run(fmt.Sprintf("bytes=%d/binary=%t", size, binary), func(b *testing.B) {
				body := bytes.Repeat([]byte("0123456789abcdef output line\n"), size/27+1)[:size]
				if binary {
					body[0] = 255
				}
				a := &App{prefs: defaults()}
				seedDiagnosticDetail(a, diagnostic.Entry{ID: 1, Run: "fixture", Result: "ok", Started: time.Now(), Detail: &diagnostic.Detail{Executable: "git", Stdout: body, OutputBytes: int64(size)}})
				a.diagnostic.detailSection = "stdout"
				tt := ui.NewTester(func(c *ui.Context) { a.diagnosticDetailView(c) }, 1100, 800)
				tt.Frame()
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					tt.Frame()
				}
			})
		}
	}
}

func performanceLogEntries(n int) []diagnostic.Entry {
	entries := make([]diagnostic.Entry, n)
	for i := range entries {
		entries[i] = diagnostic.Entry{ID: uint64(i + 1), Run: "fixture", Started: time.Unix(int64(i), 0), Kind: "git", Operation: "log", Repository: "repo-1", Result: "ok"}
		if i%4 == 0 {
			entries[i].Kind, entries[i].Operation = "app", "load-history"
		} else {
			entries[i].Parent = uint64(i - i%4 + 1)
		}
	}
	return entries
}

func BenchmarkDiagnosticListFrame(b *testing.B) {
	for _, n := range []int{2000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			a := &App{prefs: defaults()}
			a.diagnostic.open = true
			a.diagnostic.entries = performanceLogEntries(n)
			a.diagnostic.query = "repo-1"
			tt := ui.NewTester(func(c *ui.Context) { a.diagnosticsView(c) }, 1100, 800)
			tt.Frame()
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				tt.Frame()
			}
		})
	}
}

func BenchmarkDiagnosticFilterRefresh(b *testing.B) {
	a := &App{prefs: defaults()}
	a.diagnostic.entries = performanceLogEntries(10000)
	b.ReportAllocs()
	for b.Loop() {
		// Alternate queries so this includes invalidation and full filtering.
		if a.diagnostic.query == "repo" {
			a.diagnostic.query = "log"
		} else {
			a.diagnostic.query = "repo"
		}
		a.diagnosticRows()
	}
}

func BenchmarkDiagnosticIdlePoll(b *testing.B) {
	archive := performanceLogEntries(300000)
	memory := performanceLogEntries(500)
	for _, mode := range []string{"full-merge", "reuse"} {
		b.Run(mode, func(b *testing.B) {
			cache := mergeLiveDiagnostics(diagnosticLiveCache{}, archive, memory, nil, "fixture")
			// Store.Snapshot publishes a distinct slice, even without changes.
			// Do not benchmark reflect's identical-slice pointer fast path.
			pollMemory := append([]diagnostic.Entry(nil), memory...)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if mode == "full-merge" {
					diagnostic.MergeEntries(archive, memory, "fixture")
				} else {
					cache = mergeLiveDiagnostics(cache, archive, pollMemory, cache.entries, "fixture")
				}
			}
		})
	}
}

func BenchmarkDiagnosticExport(b *testing.B) {
	entries := performanceLogEntries(2000)
	for i := 0; i < 8; i++ {
		entries[i].Detail = &diagnostic.Detail{Executable: "git", Stdout: bytes.Repeat([]byte("x"), 1<<20)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		diagnostic.ExportText(entries, time.Now())
	}
}

func BenchmarkDiagnosticDetailOpen(b *testing.B) {
	for _, size := range []int{64 << 10, 1 << 20} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			body := bytes.Repeat([]byte("0123456789abcdef output line\n"), size/27+1)[:size]
			e := diagnostic.Entry{ID: 1, Run: "fixture", Result: "ok", Detail: &diagnostic.Detail{Executable: "git", Stdout: body}}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				a := &App{prefs: defaults()}
				seedDiagnosticDetail(a, e)
				a.diagnostic.detailSection = "stdout"
				ui.NewTester(func(c *ui.Context) { a.diagnosticDetailView(c) }, 1100, 800)
			}
		})
	}
}

func BenchmarkDiagnosticRareLiveFilter(b *testing.B) {
	archive := performanceLogEntries(300000)
	run := diagnostic.Default.Run()
	for i := range archive {
		archive[i].Run = run
	}
	archive[1000].Operation = "rare-old-fixture"
	memory := performanceLogEntries(500)
	for i := range memory {
		memory[i].Run = run
	}
	first := mergeLiveDiagnostics(diagnosticLiveCache{}, archive, memory, nil, run)
	memory = append([]diagnostic.Entry(nil), memory...)
	memory = append(memory, diagnostic.Entry{ID: 300001, Run: run, Started: time.Unix(300001, 0), Operation: "new", Result: "ok"})
	second := mergeLiveDiagnostics(first, archive, memory, first.entries, run)
	for _, query := range []string{"no-such-fixture", "rare-old-fixture"} {
		b.Run(query, func(b *testing.B) {
			a := &App{prefs: defaults()}
			a.diagnostic.archived = archive
			a.diagnostic.source = "全部运行"
			a.diagnostic.query = query
			a.diagnostic.liveCache = first
			a.diagnostic.entries = first.entries
			a.filteredDiagnostics()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; b.Loop(); i++ {
				if i%2 == 0 {
					a.diagnostic.liveCache = second
				} else {
					a.diagnostic.liveCache = first
				}
				a.diagnostic.entries = a.diagnostic.liveCache.entries
				a.filteredDiagnostics()
			}
		})
	}
}

func BenchmarkDiagnosticStreamExport(b *testing.B) {
	entries := performanceLogEntries(2000)
	for i := 0; i < 8; i++ {
		entries[i].Detail = &diagnostic.Detail{Executable: "git", Stdout: bytes.Repeat([]byte("x"), 1<<20)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := diagnostic.WriteExport(context.Background(), io.Discard, entries, time.Now()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDiagnosticColdRareFilter(b *testing.B) {
	a := &App{prefs: defaults()}
	a.diagnostic.entries = performanceLogEntries(300000)
	for i := range a.diagnostic.entries {
		a.diagnostic.entries[i].Run = diagnostic.Default.Run()
	}
	a.diagnostic.source = "全部运行"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		if i%2 == 0 {
			a.diagnostic.query = "no-such-fixture"
		} else {
			a.diagnostic.query = "no-such-fixture-other"
		}
		a.filteredDiagnostics()
	}
}
