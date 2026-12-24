package logs

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"
	"xggit/internal/diagnostic"
)

func BenchmarkChangedLiveMerge(b *testing.B) {
	archive := manyEntries(300000)
	memory := manyEntries(500)
	for _, name := range []string{"reference", "cached-base"} {
		b.Run(name, func(b *testing.B) {
			cache := merge(liveCache{}, archive, memory, nil, "fixture")
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; b.Loop(); i++ {
				current := append([]diagnostic.Entry(nil), memory...)
				current[0].Duration = time.Duration(i+1) * time.Millisecond
				if name == "reference" {
					diagnostic.MergeEntries(archive, current, "fixture")
				} else {
					cache = merge(cache, archive, current, cache.entries, "fixture")
				}
			}
		})
	}
}

func BenchmarkTaskLiveFilter(b *testing.B) {
	archive := manyEntries(300000)
	run := diagnostic.Default.Run()
	for i := range archive {
		archive[i].Run = run
	}
	memory := append([]diagnostic.Entry(nil), archive[:500]...)
	first := merge(liveCache{}, archive, memory, nil, run)
	memory = append([]diagnostic.Entry(nil), memory...)
	memory[0].Duration = time.Second
	second := merge(first, archive, memory, first.entries, run)
	for _, mode := range []string{"operation", "task"} {
		b.Run(mode, func(b *testing.B) {
			l := &Engine{}
			l.content.run = diagnostic.Default.Run()
			l.content.archive = archive
			l.State.console.Source = "all"
			if mode == "operation" {
				l.State.console.Operation = "load-history"
			} else {
				l.State.console.Task = joinKey(run, 1001)
			}
			l.content.live, l.content.entries = first, first.entries
			l.shown()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; b.Loop(); i++ {
				c := first
				if i%2 == 0 {
					c = second
				}
				l.content.live, l.content.entries = c, c.entries
				l.shown()
			}
		})
	}
}
func manyEntries(n int) []diagnostic.Entry {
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

func BenchmarkFilterRefresh(b *testing.B) {
	l := &Engine{}
	l.content.run = diagnostic.Default.Run()
	l.content.entries = manyEntries(10000)
	b.ReportAllocs()
	for b.Loop() {
		// Alternate queries so this includes invalidation and full filtering.
		if l.State.console.Query == "repo" {
			l.State.console.Query = "log"
		} else {
			l.State.console.Query = "repo"
		}
		l.rows()
	}
}

func BenchmarkIdlePoll(b *testing.B) {
	archive := manyEntries(300000)
	memory := manyEntries(500)
	for _, mode := range []string{"full-merge", "reuse"} {
		b.Run(mode, func(b *testing.B) {
			cache := merge(liveCache{}, archive, memory, nil, "fixture")
			// Store.Snapshot publishes a distinct slice, even without changes.
			// Do not benchmark reflect's identical-slice pointer fast path.
			pollMemory := append([]diagnostic.Entry(nil), memory...)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if mode == "full-merge" {
					diagnostic.MergeEntries(archive, memory, "fixture")
				} else {
					cache = merge(cache, archive, pollMemory, cache.entries, "fixture")
				}
			}
		})
	}
}

func BenchmarkExport(b *testing.B) {
	entries := manyEntries(2000)
	for i := 0; i < 8; i++ {
		entries[i].Detail = &diagnostic.Detail{Executable: "git", Stdout: bytes.Repeat([]byte("x"), 1<<20)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		diagnostic.ExportText(entries, time.Now())
	}
}

func BenchmarkRareLiveFilter(b *testing.B) {
	archive := manyEntries(300000)
	run := diagnostic.Default.Run()
	for i := range archive {
		archive[i].Run = run
	}
	archive[1000].Operation = "rare-old-fixture"
	memory := manyEntries(500)
	for i := range memory {
		memory[i].Run = run
	}
	first := merge(liveCache{}, archive, memory, nil, run)
	memory = append([]diagnostic.Entry(nil), memory...)
	memory = append(memory, diagnostic.Entry{ID: 300001, Run: run, Started: time.Unix(300001, 0), Operation: "new", Result: "ok"})
	second := merge(first, archive, memory, first.entries, run)
	for _, query := range []string{"no-such-fixture", "rare-old-fixture"} {
		b.Run(query, func(b *testing.B) {
			l := &Engine{}
			l.content.run = diagnostic.Default.Run()
			l.content.archive = archive
			l.State.console.Source = "all"
			l.State.console.Query = query
			l.content.live = first
			l.content.entries = first.entries
			l.shown()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; b.Loop(); i++ {
				if i%2 == 0 {
					l.content.live = second
				} else {
					l.content.live = first
				}
				l.content.entries = l.content.live.entries
				l.shown()
			}
		})
	}
}

func BenchmarkStreamExport(b *testing.B) {
	entries := manyEntries(2000)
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

func BenchmarkColdRareFilter(b *testing.B) {
	l := &Engine{}
	l.content.run = diagnostic.Default.Run()
	l.content.entries = manyEntries(300000)
	for i := range l.content.entries {
		l.content.entries[i].Run = diagnostic.Default.Run()
	}
	l.State.console.Source = "all"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		if i%2 == 0 {
			l.State.console.Query = "no-such-fixture"
		} else {
			l.State.console.Query = "no-such-fixture-other"
		}
		l.shown()
	}
}
