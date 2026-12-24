package logs

import (
	"encoding/json"
	"math/rand"
	"reflect"
	"slices"
	"testing"
	"time"
	"xggit/internal/diagnostic"
)

func TestLinearMergeMatchesReferenceAndKeepsPublishedImmutable(t *testing.T) {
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
		first := merge(liveCache{}, archive, memory, nil, "current")
		publishedBefore, _ := json.Marshal(first.entries)
		nextMemory := slices.Clone(memory)
		nextMemory = append(nextMemory, diagnostic.Entry{ID: 99, Run: "current", Started: time.Unix(99, 0), Result: "ok"})
		next := merge(first, archive, nextMemory, first.entries, "current")
		want := diagnostic.MergeEntries(archive, nextMemory, "current")
		byID := func(entries []diagnostic.Entry) map[identity]diagnostic.Entry {
			out := map[identity]diagnostic.Entry{}
			for _, e := range entries {
				key := identity{e.Run, e.ID}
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
			if before(next.entries[i], next.entries[i-1]) {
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

func TestParentCacheWarmAndTopologyFallback(t *testing.T) {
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
				l := &Engine{}
				l.content.run = run
				l.State.console.Source, l.content.archive = "all", tc.archive
				if mode == "operation" {
					l.State.console.Operation = "load-history"
				} else {
					l.State.console.Task = joinKey(run, 1)
				}
				l.content.live = merge(liveCache{}, tc.archive, nil, nil, run)
				l.content.entries = l.content.live.entries
				full(t, l)
				l.content.live = merge(l.content.live, tc.archive, tc.memory, l.content.entries, run)
				l.content.entries = l.content.live.entries
				_, fast := l.incremental(chosen(l))
				if fast != tc.fast {
					t.Fatal("unsafe topology reuse or unnecessary cold path", fast)
				}
				full(t, l)
				// Once the override ages out, the cached archive's original
				// ancestry must become usable again, without retaining a mask.
				l.content.live = merge(l.content.live, tc.archive, nil, l.content.entries, run)
				l.content.entries = l.content.live.entries
				if _, fast := l.incremental(chosen(l)); !fast {
					t.Fatal("evicted overlay kept ancestry fallback active")
				}
				full(t, l)
			})
		}
	}
}

func TestDuplicateMemoryUsesPublishedLastWrite(t *testing.T) {
	run := diagnostic.Default.Run()
	l := &Engine{}
	l.content.run = run
	l.State.console.Source, l.State.console.Query = "all", "log"
	memory := []diagnostic.Entry{{ID: 1, Run: run, Operation: "log", Result: "ok"}, {ID: 1, Run: run, Operation: "show", Result: "ok"}}
	l.content.live = merge(liveCache{}, nil, memory, nil, run)
	l.content.entries = l.content.live.entries
	if _, fast := l.incremental(chosen(l)); fast {
		t.Fatal("duplicate memory snapshot reused an obsolete row's predicate")
	}
	full(t, l)
	if len(l.shown()) != 0 {
		t.Fatal("old duplicate resurrected a nonmatching published row")
	}
}
func TestLiveDiagnosticsReusesOnlyIdenticalPublishedSnapshots(t *testing.T) {
	archive := []diagnostic.Entry{{ID: 1, Run: "old", Started: time.Unix(1, 0), Result: "ok"}, {ID: 1, Run: "r", Started: time.Unix(2, 0), Result: "running"}}
	memory := []diagnostic.Entry{{ID: 1, Run: "r", Started: time.Unix(2, 0), Result: "running", Detail: &diagnostic.Detail{Stdout: []byte("body")}}}
	published := merge(liveCache{}, archive, memory, nil, "r")
	copyMemory := []diagnostic.Entry{{ID: 1, Run: "r", Started: time.Unix(2, 0), Result: "running", Detail: &diagnostic.Detail{Stdout: []byte("body")}}}
	again := merge(published, archive, copyMemory, published.entries, "r")
	if first(again.entries) != first(published.entries) {
		t.Fatal("idle poll rebuilt entries")
	}
	for _, tc := range []struct {
		name   string
		change func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string)
	}{
		{"completion", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			v := append([]diagnostic.Entry(nil), memory...)
			v[0].Result = "ok"
			return archive, v, published.entries, "r"
		}},
		{"body", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			v := append([]diagnostic.Entry(nil), memory...)
			v[0].Detail = &diagnostic.Detail{Stdout: []byte("changed")}
			return archive, v, published.entries, "r"
		}},
		{"eviction", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			return archive, nil, published.entries, "r"
		}},
		{"archive replacement", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			return append([]diagnostic.Entry(nil), archive...), memory, published.entries, "r"
		}},
		{"published replacement", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			return archive, memory, append([]diagnostic.Entry(nil), published.entries...), "r"
		}},
		{"run change", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			return archive, memory, published.entries, "other"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ar, mem, pub, run := tc.change()
			got := merge(published, ar, mem, pub, run)
			if first(got.entries) == first(published.entries) {
				t.Fatal("stale reuse")
			}
			if !reflect.DeepEqual(got.entries, diagnostic.MergeEntries(ar, mem, run)) {
				t.Fatal("merge semantics changed")
			}
		})
	}
}
