package app

import (
	"reflect"
	"sort"

	"xggit/internal/diagnostic"
)

// This index belongs to one immutable archive/run, never to a widget or saved
// workspace. Most archives can be used directly; only normalization, duplicate
// identities or unsorted input require a separate base slice.
type diagnosticArchiveBase struct {
	entries  []diagnostic.Entry
	byID     map[diagnosticIdentity]int
	missing  map[diagnosticIdentity]bool
	previous string
}

func diagnosticLess(a, b diagnostic.Entry) bool {
	if a.Started.Equal(b.Started) {
		return a.ID < b.ID
	}
	return a.Started.Before(b.Started)
}

func newDiagnosticArchiveBase(archive []diagnostic.Entry, run string) *diagnosticArchiveBase {
	b := &diagnosticArchiveBase{entries: archive, byID: make(map[diagnosticIdentity]int, len(archive)), missing: map[diagnosticIdentity]bool{}}
	copyNeeded, duplicate := false, false
	for i, e := range archive {
		key := diagnosticIdentity{e.Run, e.ID}
		if _, ok := b.byID[key]; ok {
			duplicate = true
		}
		b.byID[key] = i
		copyNeeded = copyNeeded || e.Result == "running" || i > 0 && diagnosticLess(e, archive[i-1])
	}
	if copyNeeded || duplicate {
		b.entries = make([]diagnostic.Entry, 0, len(archive))
		for i, e := range archive {
			if duplicate && b.byID[diagnosticIdentity{e.Run, e.ID}] != i {
				continue
			}
			if e.Result == "running" {
				e.Result = "interrupted"
				if e.Run == run {
					e.Result = "unobserved"
				}
			}
			b.entries = append(b.entries, e)
		}
		sort.SliceStable(b.entries, func(i, j int) bool { return diagnosticLess(b.entries[i], b.entries[j]) })
		clear(b.byID)
		for i, e := range b.entries {
			b.byID[diagnosticIdentity{e.Run, e.ID}] = i
		}
	}
	for _, e := range b.entries {
		if e.Run != run {
			b.previous = e.Run
		}
		if e.Parent != 0 {
			parent := diagnosticIdentity{e.Run, e.Parent}
			if _, ok := b.byID[parent]; !ok {
				b.missing[parent] = true
			}
		}
	}
	return b
}

func (b *diagnosticArchiveBase) lookup(key diagnosticIdentity) (diagnostic.Entry, bool) {
	i, ok := b.byID[key]
	if !ok {
		return diagnostic.Entry{}, false
	}
	return b.entries[i], true
}

func mergeLiveDiagnostics(prior diagnosticLiveCache, archive, memory, published []diagnostic.Entry, run string) diagnosticLiveCache {
	sameArchive := prior.run == run && prior.archive == diagnosticSliceIdentity(archive) && prior.archiveCount == len(archive)
	if sameArchive && diagnosticSliceIdentity(prior.entries) == diagnosticSliceIdentity(published) && len(prior.entries) == len(published) && reflect.DeepEqual(prior.memory, memory) {
		return prior
	}
	base := prior.base
	if !sameArchive || base == nil {
		base = newDiagnosticArchiveBase(archive, run)
	}
	cache := diagnosticLiveCache{archive: diagnosticSliceIdentity(archive), archiveCount: len(archive), run: run, memory: memory, base: base, previous: base.previous}
	// Store.Snapshot is current-run only. Preserve the reference semantics for
	// foreign/malformed snapshots instead of relying on that bounded overlay.
	for _, e := range memory {
		if e.Run != run {
			cache.entries = diagnostic.MergeEntries(archive, memory, run)
			for i := len(cache.entries) - 1; i >= 0; i-- {
				if cache.entries[i].Run != run {
					cache.previous = cache.entries[i].Run
					break
				}
			}
			return cache
		}
	}
	// Only the at-most-1000-row memory snapshot is indexed and sorted on a
	// changed poll. The archive is already unique/normalized/ordered. Publishing
	// still copies the flat result; no published slice is ever mutated in place.
	masked := make(map[diagnosticIdentity]int, len(memory))
	for i, e := range memory {
		masked[diagnosticIdentity{e.Run, e.ID}] = i
	}
	current := make([]diagnostic.Entry, 0, len(masked))
	for i, e := range memory {
		if masked[diagnosticIdentity{e.Run, e.ID}] == i {
			current = append(current, e)
		}
	}
	sort.SliceStable(current, func(i, j int) bool { return diagnosticLess(current[i], current[j]) })
	out := make([]diagnostic.Entry, 0, len(base.entries)+len(current))
	j := 0
	for _, e := range base.entries {
		if _, overridden := masked[diagnosticIdentity{e.Run, e.ID}]; overridden {
			continue
		}
		for j < len(current) && diagnosticLess(current[j], e) {
			out = append(out, current[j])
			j++
		}
		out = append(out, e)
	}
	out = append(out, current[j:]...)
	cache.entries = out
	return cache
}
