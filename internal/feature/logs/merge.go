package logs

import (
	"reflect"
	"sort"

	"xggit/internal/diagnostic"
)

// This index belongs to one immutable archive/run, never to a widget or saved
// workspace. Most archives can be used directly; only normalization, duplicate
// identities or unsorted input require a separate base slice.
type archiveBase struct {
	entries  []diagnostic.Entry
	byID     map[identity]int
	missing  map[identity]bool
	previous string
}

// An unchanged poll must not rebuild the list or reset what was derived from
// it. Only one memory snapshot and one merged result are kept.
type liveCache struct {
	base            *archiveBase
	archive         *diagnostic.Entry
	archiveCount    int
	run             string
	previous        string
	memory, entries []diagnostic.Entry
}

func before(a, b diagnostic.Entry) bool {
	if a.Started.Equal(b.Started) {
		return a.ID < b.ID
	}
	return a.Started.Before(b.Started)
}

func newArchiveBase(archive []diagnostic.Entry, run string) *archiveBase {
	b := &archiveBase{entries: archive, byID: make(map[identity]int, len(archive)), missing: map[identity]bool{}}
	copyNeeded, duplicate := false, false
	for i, e := range archive {
		key := identity{e.Run, e.ID}
		if _, ok := b.byID[key]; ok {
			duplicate = true
		}
		b.byID[key] = i
		copyNeeded = copyNeeded || e.Result == "running" || i > 0 && before(e, archive[i-1])
	}
	if copyNeeded || duplicate {
		b.entries = make([]diagnostic.Entry, 0, len(archive))
		for i, e := range archive {
			if duplicate && b.byID[identity{e.Run, e.ID}] != i {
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
		sort.SliceStable(b.entries, func(i, j int) bool { return before(b.entries[i], b.entries[j]) })
		clear(b.byID)
		for i, e := range b.entries {
			b.byID[identity{e.Run, e.ID}] = i
		}
	}
	for _, e := range b.entries {
		if e.Run != run {
			b.previous = e.Run
		}
		if e.Parent != 0 {
			parent := identity{e.Run, e.Parent}
			if _, ok := b.byID[parent]; !ok {
				b.missing[parent] = true
			}
		}
	}
	return b
}

func (b *archiveBase) lookup(key identity) (diagnostic.Entry, bool) {
	i, ok := b.byID[key]
	if !ok {
		return diagnostic.Entry{}, false
	}
	return b.entries[i], true
}

func merge(prior liveCache, archive, memory, published []diagnostic.Entry, run string) liveCache {
	sameArchive := prior.run == run && prior.archive == first(archive) && prior.archiveCount == len(archive)
	if sameArchive && first(prior.entries) == first(published) && len(prior.entries) == len(published) && reflect.DeepEqual(prior.memory, memory) {
		return prior
	}
	base := prior.base
	if !sameArchive || base == nil {
		base = newArchiveBase(archive, run)
	}
	cache := liveCache{archive: first(archive), archiveCount: len(archive), run: run, memory: memory, base: base, previous: base.previous}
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
	masked := make(map[identity]int, len(memory))
	for i, e := range memory {
		masked[identity{e.Run, e.ID}] = i
	}
	current := make([]diagnostic.Entry, 0, len(masked))
	for i, e := range memory {
		if masked[identity{e.Run, e.ID}] == i {
			current = append(current, e)
		}
	}
	sort.SliceStable(current, func(i, j int) bool { return before(current[i], current[j]) })
	out := make([]diagnostic.Entry, 0, len(base.entries)+len(current))
	j := 0
	for _, e := range base.entries {
		if _, overridden := masked[identity{e.Run, e.ID}]; overridden {
			continue
		}
		for j < len(current) && before(current[j], e) {
			out = append(out, current[j])
			j++
		}
		out = append(out, e)
	}
	out = append(out, current[j:]...)
	cache.entries = out
	return cache
}
