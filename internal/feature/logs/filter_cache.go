package logs

import (
	"bytes"
	"sort"
	"strconv"
	"strings"

	"xggit/internal/diagnostic"
)

// Only one query's bounded archive matches are retained. Disk snapshots are
// unique by (run,id), chronological and immutable, as published by Store.Archive.
type archiveFilter struct {
	valid   bool
	blocked bool
	key     conditions
	entries []diagnostic.Entry
}

func textMatches(e diagnostic.Entry, needle string, scratch []byte) (bool, []byte) {
	scratch = scratch[:0]
	for _, field := range []string{e.Operation, e.Repository, e.Result, diagnostic.Level(e)} {
		scratch = append(scratch, field...)
		scratch = append(scratch, ' ')
	}
	scratch = append(scratch, e.Run...)
	scratch = append(scratch, '/')
	scratch = strconv.AppendUint(scratch, e.ID, 10)
	for i, c := range scratch {
		if c >= 128 {
			return strings.Contains(strings.ToLower(string(scratch)), needle), scratch
		}
		if c >= 'A' && c <= 'Z' {
			scratch[i] = c + ('a' - 'A')
		}
	}
	return bytes.Contains(scratch, []byte(needle)), scratch
}

// Stable parent metadata can use the archive's index. A changed parent or a
// newly retained formerly missing parent still requires the full merged view.
func (l *Engine) incremental(key conditions) ([]diagnostic.Entry, bool) {
	// An unrestricted tail is already O(2000); keep that cheaper path.
	if key.source == "all" && strings.TrimSpace(key.query) == "" && key.repository == "" && key.action == "" && key.operation == "" && key.task.id == 0 && (key.kind == "" || key.kind == "all") && (key.result == "" || key.result == "all") && (key.level == "" || key.level == "all") {
		return nil, false
	}
	c := l.content.live
	if c.base == nil || c.run != key.run || c.archive != first(l.content.archive) || c.archiveCount != len(l.content.archive) || first(c.entries) != key.input || len(c.entries) != key.count || len(c.memory) > 2*diagnostic.Capacity {
		return nil, false
	}
	seen := make(map[identity]bool, len(c.memory))
	for _, e := range c.memory {
		if e.Run != key.run {
			return nil, false
		}
		id := identity{e.Run, e.ID}
		if seen[id] {
			return nil, false
		}
		seen[id] = true
	}
	if key.operation != "" || key.task.id != 0 {
		for _, e := range c.memory {
			id := identity{e.Run, e.ID}
			old, ok := c.base.lookup(id)
			if ok && (old.Parent != e.Parent || old.Kind != e.Kind || old.Operation != e.Operation) || !ok && c.base.missing[id] {
				return nil, false
			}
		}
	}
	baseKey := key
	if key.source == "previous" {
		baseKey.previous, baseKey.previousSet = c.previous, true
	}
	baseKey.input = first(l.content.archive)
	baseKey.count = len(l.content.archive)
	if !l.archived.valid || l.archived.key != baseKey {
		l.archived = archiveFilter{valid: true, key: baseKey, entries: filterWithLookup(c.base.entries, baseKey, diagnostic.ArchiveCapacity+2*diagnostic.Capacity, false, c.base.lookup)}
		// The original merge leaves same-time/same-ID rows across runs tied.
		// A bounded base must not exclude rows tied at its cutoff in a
		// different published order; use the full view for this rare case.
		if len(l.archived.entries) == diagnostic.ArchiveCapacity+2*diagnostic.Capacity {
			e := l.archived.entries[0]
			i := sort.Search(len(l.content.archive), func(i int) bool {
				v := l.content.archive[i]
				return v.Started.After(e.Started) || v.Started.Equal(e.Started) && v.ID >= e.ID
			})
			if i+1 < len(l.content.archive) && l.content.archive[i+1].Started.Equal(e.Started) && l.content.archive[i+1].ID == e.ID {
				l.archived.blocked = true
			}
		}
	}
	if l.archived.blocked {
		return nil, false
	}
	masked := make(map[identity]bool, len(c.memory))
	for _, e := range c.memory {
		masked[identity{e.Run, e.ID}] = true
	}
	candidates := make([]diagnostic.Entry, 0, len(l.archived.entries)+len(c.memory))
	for _, e := range l.archived.entries {
		if !masked[identity{e.Run, e.ID}] {
			candidates = append(candidates, e)
		}
	}
	if key.source != "previous" {
		current := make(map[identity]diagnostic.Entry, len(c.memory))
		for _, e := range c.memory {
			current[identity{e.Run, e.ID}] = e
		}
		lookup := func(id identity) (diagnostic.Entry, bool) {
			if e, ok := current[id]; ok {
				return e, true
			}
			return c.base.lookup(id)
		}
		candidates = append(candidates, filterWithLookup(c.memory, key, diagnostic.ArchiveCapacity, false, lookup)...)
	}
	// Preserve the published order, even when different runs share timestamps/IDs.
	type positioned struct {
		entry    diagnostic.Entry
		position int
	}
	positions := make([]positioned, 0, len(candidates))
	for _, e := range candidates {
		pos := sort.Search(len(l.content.entries), func(i int) bool {
			v := l.content.entries[i]
			return v.Started.After(e.Started) || v.Started.Equal(e.Started) && v.ID >= e.ID
		})
		for pos < len(l.content.entries) && l.content.entries[pos].Started.Equal(e.Started) && l.content.entries[pos].ID == e.ID && l.content.entries[pos].Run != e.Run {
			pos++
		}
		if pos >= len(l.content.entries) || l.content.entries[pos].Run != e.Run || l.content.entries[pos].ID != e.ID {
			return nil, false
		}
		positions = append(positions, positioned{l.content.entries[pos], pos})
	}
	sort.Slice(positions, func(i, j int) bool { return positions[i].position < positions[j].position })
	start := max(0, len(positions)-diagnostic.ArchiveCapacity)
	out := make([]diagnostic.Entry, 0, len(positions)-start)
	for _, p := range positions[start:] {
		out = append(out, p.entry)
	}
	return out, true
}
