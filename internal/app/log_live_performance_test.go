package app

import (
	"testing"
	"time"

	"xggit/internal/diagnostic"
)

func BenchmarkDiagnosticChangedLiveMerge(b *testing.B) {
	archive := performanceLogEntries(300000)
	memory := performanceLogEntries(500)
	for _, name := range []string{"reference", "cached-base"} {
		b.Run(name, func(b *testing.B) {
			cache := mergeLiveDiagnostics(diagnosticLiveCache{}, archive, memory, nil, "fixture")
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; b.Loop(); i++ {
				current := append([]diagnostic.Entry(nil), memory...)
				current[0].Duration = time.Duration(i+1) * time.Millisecond
				if name == "reference" {
					diagnostic.MergeEntries(archive, current, "fixture")
				} else {
					cache = mergeLiveDiagnostics(cache, archive, current, cache.entries, "fixture")
				}
			}
		})
	}
}

func BenchmarkDiagnosticTaskLiveFilter(b *testing.B) {
	archive := performanceLogEntries(300000)
	run := diagnostic.Default.Run()
	for i := range archive {
		archive[i].Run = run
	}
	memory := append([]diagnostic.Entry(nil), archive[:500]...)
	first := mergeLiveDiagnostics(diagnosticLiveCache{}, archive, memory, nil, run)
	memory = append([]diagnostic.Entry(nil), memory...)
	memory[0].Duration = time.Second
	second := mergeLiveDiagnostics(first, archive, memory, first.entries, run)
	for _, mode := range []string{"operation", "task"} {
		b.Run(mode, func(b *testing.B) {
			a := &App{prefs: defaults()}
			a.diagnostic.archived = archive
			a.diagnostic.source = "全部运行"
			if mode == "operation" {
				a.diagnostic.operation = "load-history"
			} else {
				a.diagnostic.taskRun, a.diagnostic.taskID = run, 1001
			}
			a.diagnostic.liveCache, a.diagnostic.entries = first, first.entries
			a.filteredDiagnostics()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; b.Loop(); i++ {
				c := first
				if i%2 == 0 {
					c = second
				}
				a.diagnostic.liveCache, a.diagnostic.entries = c, c.entries
				a.filteredDiagnostics()
			}
		})
	}
}
