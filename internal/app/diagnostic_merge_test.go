package app

import (
	"encoding/json"
	"math/rand"
	"reflect"
	"slices"
	"testing"
	"time"

	"xggit/internal/diagnostic"
)

func TestDiagnosticLinearMergeMatchesReferenceAndKeepsPublishedImmutable(t *testing.T) {
	rng := rand.New(rand.NewSource(177))
	for n := 0; n < 400; n++ {
		makeEntries := func(size int, current bool) []diagnostic.Entry {
			var out []diagnostic.Entry
			for i := 0; i < size; i++ {
				run := "current"
				if !current && rng.Intn(3) == 0 {
					run = "old"
				}
				e := diagnostic.Entry{ID: uint64(rng.Intn(25)), Run: run, Started: time.Unix(int64(rng.Intn(15)), 0), Result: "ok", Operation: "log", Parent: uint64(rng.Intn(25))}
				if rng.Intn(3) == 0 {
					e.Result = "running"
				}
				out = append(out, e)
			}
			return out
		}
		archive, memory := makeEntries(rng.Intn(80), false), makeEntries(rng.Intn(35), true)
		inputBefore, _ := json.Marshal([][]diagnostic.Entry{archive, memory})
		first := mergeLiveDiagnostics(diagnosticLiveCache{}, archive, memory, nil, "current")
		publishedBefore, _ := json.Marshal(first.entries)
		nextMemory := slices.Clone(memory)
		nextMemory = append(nextMemory, diagnostic.Entry{ID: 99, Run: "current", Started: time.Unix(99, 0), Result: "ok"})
		next := mergeLiveDiagnostics(first, archive, nextMemory, first.entries, "current")
		want := diagnostic.MergeEntries(archive, nextMemory, "current")
		byID := func(entries []diagnostic.Entry) map[diagnosticIdentity]diagnostic.Entry {
			out := map[diagnosticIdentity]diagnostic.Entry{}
			for _, e := range entries {
				key := diagnosticIdentity{e.Run, e.ID}
				if _, duplicate := out[key]; duplicate {
					t.Fatal("duplicate published identity", key)
				}
				out[key] = e
			}
			return out
		}
		if !reflect.DeepEqual(byID(next.entries), byID(want)) {
			t.Fatal("linear merge changed overwrite/normalization semantics", n)
		}
		for i := 1; i < len(next.entries); i++ {
			if diagnosticLess(next.entries[i], next.entries[i-1]) {
				t.Fatal("merge output not chronological")
			}
		}
		inputAfter, _ := json.Marshal([][]diagnostic.Entry{archive, memory})
		publishedAfter, _ := json.Marshal(first.entries)
		if string(inputBefore) != string(inputAfter) || string(publishedBefore) != string(publishedAfter) || next.base != first.base {
			t.Fatal("poll mutated input/published data or rebuilt stable archive")
		}
	}
}

func TestDiagnosticParentCacheWarmAndTopologyFallback(t *testing.T) {
	run := diagnostic.Default.Run()
	root := diagnostic.Entry{Run: run, ID: 1, Started: time.Unix(1, 0), Kind: "app", Operation: "load-history", Result: "running"}
	child := diagnostic.Entry{Run: run, ID: 2, Parent: 1, Started: time.Unix(2, 0), Kind: "git", Operation: "log", Result: "ok"}
	for _, tc := range []struct {
		name    string
		archive []diagnostic.Entry
		memory  []diagnostic.Entry
		fast    bool
	}{
		{"stable completion", []diagnostic.Entry{root, child}, []diagnostic.Entry{func() diagnostic.Entry { e := root; e.Result = "ok"; return e }()}, true},
		{"operation changes", []diagnostic.Entry{root, child}, []diagnostic.Entry{func() diagnostic.Entry { e := root; e.Operation = "load-file"; return e }()}, false},
		{"parent changes", []diagnostic.Entry{root, child}, []diagnostic.Entry{func() diagnostic.Entry { e := child; e.Parent = 99; return e }()}, false},
		{"kind changes", []diagnostic.Entry{root, child}, []diagnostic.Entry{func() diagnostic.Entry { e := root; e.Kind = "git"; return e }()}, false},
		{"missing parent appears", []diagnostic.Entry{child}, []diagnostic.Entry{root}, false},
		{"new unrelated task", []diagnostic.Entry{root, child}, []diagnostic.Entry{{Run: run, ID: 100, Started: time.Unix(100, 0), Kind: "app", Operation: "load-file", Result: "ok"}}, true},
		{"new descendant of archived root", []diagnostic.Entry{root, child}, []diagnostic.Entry{{Run: run, ID: 3, Parent: 1, Started: time.Unix(3, 0), Kind: "git", Operation: "show", Result: "ok"}}, true},
	} {
		for _, mode := range []string{"operation", "task"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				a := &App{prefs: defaults()}
				d := &a.diagnostic
				d.source, d.archived = "全部运行", tc.archive
				if mode == "operation" {
					d.operation = "load-history"
				} else {
					d.taskRun, d.taskID = run, 1
				}
				d.liveCache = mergeLiveDiagnostics(diagnosticLiveCache{}, tc.archive, nil, nil, run)
				d.entries = d.liveCache.entries
				assertDiagnosticFullView(t, a)
				d.liveCache = mergeLiveDiagnostics(d.liveCache, tc.archive, tc.memory, d.entries, run)
				d.entries = d.liveCache.entries
				_, fast := a.incrementalDiagnostics(filterCacheKey(d))
				if fast != tc.fast {
					t.Fatal("unsafe topology reuse or unnecessary cold path", fast)
				}
				assertDiagnosticFullView(t, a)
				// Once the override ages out, the cached archive's original
				// ancestry must become usable again, without retaining a mask.
				d.liveCache = mergeLiveDiagnostics(d.liveCache, tc.archive, nil, d.entries, run)
				d.entries = d.liveCache.entries
				if _, fast := a.incrementalDiagnostics(filterCacheKey(d)); !fast {
					t.Fatal("evicted overlay kept ancestry fallback active")
				}
				assertDiagnosticFullView(t, a)
			})
		}
	}
}

func TestDiagnosticDuplicateMemoryUsesPublishedLastWrite(t *testing.T) {
	run := diagnostic.Default.Run()
	a := &App{prefs: defaults()}
	d := &a.diagnostic
	d.source, d.query = "全部运行", "log"
	memory := []diagnostic.Entry{{ID: 1, Run: run, Operation: "log", Result: "ok"}, {ID: 1, Run: run, Operation: "show", Result: "ok"}}
	d.liveCache = mergeLiveDiagnostics(diagnosticLiveCache{}, nil, memory, nil, run)
	d.entries = d.liveCache.entries
	if _, fast := a.incrementalDiagnostics(filterCacheKey(d)); fast {
		t.Fatal("duplicate memory snapshot reused an obsolete row's predicate")
	}
	assertDiagnosticFullView(t, a)
	if len(a.filteredDiagnostics()) != 0 {
		t.Fatal("old duplicate resurrected a nonmatching published row")
	}
}
