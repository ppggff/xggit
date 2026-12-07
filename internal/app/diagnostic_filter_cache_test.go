package app

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"xggit/internal/diagnostic"
)

func TestDiagnosticTextSearchKeepsJoinedUnicodeSemantics(t *testing.T) {
	for _, e := range []diagnostic.Entry{
		{ID: 123, Run: "Run", Operation: "LOG", Repository: "Repo", Result: "ok"},
		{ID: ^uint64(0), Run: "会话", Operation: "Éclair Σ", Repository: "目录", Result: "exit", ExitCode: 128},
		{ID: 0, Run: "\xffRun", Operation: "Op\xff", Repository: "路径", Result: "running"},
	} {
		hay := strings.ToLower(e.Operation + " " + e.Repository + " " + e.Result + " " + diagnostic.Level(e) + " " + diagnosticKey(e))
		var scratch []byte
		for _, needle := range []string{"log repo", "repo ok info", "éclair σ", "目录 exit", "会话/", "\xff", "run/123", "", "absent"} {
			got, next := diagnosticTextMatches(e, needle, scratch)
			scratch = next
			if got != strings.Contains(hay, needle) {
				t.Fatal("search semantics changed", e, needle)
			}
		}
	}
}

func filterCacheKey(d *diagnosticState) diagnosticFilterKey {
	return diagnosticFilterKey{input: diagnosticSliceIdentity(d.entries), count: len(d.entries), run: diagnostic.Default.Run(), filter: d.filter, source: d.source, repository: d.repository, kind: d.kind, operation: d.operation, query: d.query, level: d.level, action: d.actionID, taskRun: d.taskRun, taskID: d.taskID}
}

func assertDiagnosticFullView(t *testing.T, a *App) {
	t.Helper()
	key := filterCacheKey(&a.diagnostic)
	expected := filterDiagnosticEntries(a.diagnostic.entries, key, diagnostic.ArchiveCapacity, false)
	got := a.filteredDiagnostics()
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("incremental differs: got %d, expected %d, key=%+v", len(got), len(expected), key)
	}
}

func TestDiagnosticIncrementalFilterMatchesFullSnapshot(t *testing.T) {
	run := diagnostic.Default.Run()
	archive := performanceLogEntries(7000)
	for i := range archive {
		e := &archive[i]
		e.Run = run
		e.ActionID = fmt.Sprint(i % 2)
		if i%3 == 0 {
			e.Run = "previous"
		}
		if i%13 == 0 {
			e.Result = "running"
		}
		if i%17 == 0 {
			e.Result = "exit"
			e.ExitCode = 128
		}
	}
	archive[1234].Operation = "rare-old-Éclair"
	for _, scope := range []string{"全部运行", "本次运行", "上次运行"} {
		for _, option := range []string{"none", "rare", "missing", "level", "kind", "abnormal", "repository", "action", "parent", "task"} {
			t.Run(scope+"/"+option, func(t *testing.T) {
				a := &App{prefs: defaults()}
				d := &a.diagnostic
				d.archived = archive
				d.source = scope
				switch option {
				case "rare":
					d.query = "rare-old-éclair"
				case "missing":
					d.query = "absent"
				case "level":
					d.level = "ERROR"
				case "kind":
					d.kind = "Git 调用"
				case "abnormal":
					d.filter = "仅异常"
				case "repository":
					d.repository = diagnosticRepoKey(archive[1234])
				case "action":
					d.actionID = "1"
				case "parent":
					d.operation = "load-history"
				case "task":
					d.taskRun = run
					d.taskID = 2
				}
				memory := slices.Clone(archive[len(archive)-200:])
				for i := range memory {
					memory[i].Run = run
					memory[i].Result = "running"
				}
				for step := 0; step < 7; step++ {
					switch step {
					case 1:
						memory = slices.Clone(memory)
						memory[0].Result = "exit"
						memory[0].ExitCode = 2
						memory[0].Detail = &diagnostic.Detail{Stdout: []byte("changed")}
					case 2:
						memory = slices.Clone(memory[50:]) // restore archived fallback rows / unobserved spans
					case 3:
						memory = append(slices.Clone(memory), diagnostic.Entry{ID: 9000, Run: run, Started: time.Unix(9000, 0), Operation: "rare-old-Éclair", Result: "ok"})
					case 4:
						memory = nil
					case 5:
						d.archived = slices.Clone(archive)
						d.archived[1234].Operation = "replaced"
					case 6:
						d.query = "no new match"
					}
					priorBase := d.archiveFilter
					d.liveCache = mergeLiveDiagnostics(d.liveCache, d.archived, memory, d.entries, run)
					d.entries = d.liveCache.entries
					assertDiagnosticFullView(t, a)
					if step == 1 && priorBase.valid && option != "parent" && option != "task" && (!d.archiveFilter.valid || diagnosticSliceIdentity(d.archiveFilter.entries) != diagnosticSliceIdentity(priorBase.entries)) {
						t.Fatal("unchanged archive rescanned")
					}
				}
			})
		}
	}
}

func TestDiagnosticIncrementalCapacityMaskAndTieFallback(t *testing.T) {
	run := diagnostic.Default.Run()
	archive := performanceLogEntries(6000)
	for i := range archive {
		archive[i].Run = run
		archive[i].Operation = "show"
	}
	a := &App{prefs: defaults()}
	d := &a.diagnostic
	d.archived = archive
	d.source = "全部运行"
	d.query = "show"
	for _, n := range []int{0, 500, 1000, 1001, 0} {
		memory := slices.Clone(archive[len(archive)-n:])
		for i := range memory {
			memory[i].Operation = "hide"
		}
		d.liveCache = mergeLiveDiagnostics(d.liveCache, d.archived, memory, d.entries, run)
		d.entries = d.liveCache.entries
		assertDiagnosticFullView(t, a)
	}
	// A tied cutoff may be ordered differently by the published merge. Fall back
	// rather than silently return a different latest-2000 subset.
	archive = make([]diagnostic.Entry, 4000)
	for i := range archive {
		archive[i] = diagnostic.Entry{ID: 1, Run: fmt.Sprint(i), Started: time.Unix(1, 0), Operation: "show", Result: "ok"}
	}
	d.archived = archive
	d.liveCache = mergeLiveDiagnostics(d.liveCache, archive, nil, d.entries, run)
	d.entries = d.liveCache.entries
	assertDiagnosticFullView(t, a)
	if !d.archiveFilter.blocked {
		t.Fatal("ambiguous cutoff was cached")
	}
}

func TestDiagnosticPreviousRunUsesPublishedTieOrder(t *testing.T) {
	run := diagnostic.Default.Run()
	now := time.Unix(1, 0)
	archive := []diagnostic.Entry{{ID: 1, Run: "A", Started: now, Result: "ok"}, {ID: 1, Run: "B", Started: now, Result: "ok"}}
	memory := []diagnostic.Entry{{ID: 2, Run: run, Started: now.Add(time.Second), Result: "ok"}}
	a := &App{prefs: defaults()}
	d := &a.diagnostic
	d.archived = archive
	d.source = "上次运行"
	for _, order := range [][]int{{1, 0}, {0, 1}, {1, 0}} {
		published := []diagnostic.Entry{archive[order[0]], archive[order[1]], memory[0]}
		d.liveCache = diagnosticLiveCache{archive: diagnosticSliceIdentity(archive), archiveCount: len(archive), run: run, previous: published[1].Run, memory: memory, entries: published}
		d.entries = published
		assertDiagnosticFullView(t, a)
		if got := a.filteredDiagnostics(); len(got) != 1 || got[0].Run != published[1].Run {
			t.Fatal("wrong previous run", got)
		}
	}
}
