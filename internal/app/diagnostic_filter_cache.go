package app

import (
	"bytes"
	"sort"
	"strconv"
	"strings"

	"xggit/internal/diagnostic"
)

// Only one query's bounded archive matches are retained. Disk snapshots are
// unique by (run,id), chronological and immutable, as published by Store.Archive.
type diagnosticArchiveFilter struct {
	valid   bool
	blocked bool
	key     diagnosticFilterKey
	entries []diagnostic.Entry
}

func diagnosticTextMatches(e diagnostic.Entry, needle string, scratch []byte) (bool, []byte) {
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
func (a *App) incrementalDiagnostics(key diagnosticFilterKey) ([]diagnostic.Entry, bool) {
	// An unrestricted tail is already O(2000); keep that cheaper path.
	if key.source == "全部运行" && strings.TrimSpace(key.query) == "" && key.repository == "" && key.action == "" && key.operation == "" && key.taskID == 0 && (key.kind == "" || key.kind == "全部类型") && (key.filter == "" || key.filter == "全部") && (key.level == "" || key.level == "全部级别") {
		return nil, false
	}
	d := &a.diagnostic
	c := d.liveCache
	if c.base == nil || c.run != key.run || c.archive != diagnosticSliceIdentity(d.archived) || c.archiveCount != len(d.archived) || diagnosticSliceIdentity(c.entries) != key.input || len(c.entries) != key.count || len(c.memory) > 2*diagnostic.Capacity {
		return nil, false
	}
	seen := make(map[diagnosticIdentity]bool, len(c.memory))
	for _, e := range c.memory {
		if e.Run != key.run {
			return nil, false
		}
		id := diagnosticIdentity{e.Run, e.ID}
		if seen[id] {
			return nil, false
		}
		seen[id] = true
	}
	if key.operation != "" || key.taskID != 0 {
		for _, e := range c.memory {
			id := diagnosticIdentity{e.Run, e.ID}
			old, ok := c.base.lookup(id)
			if ok && (old.Parent != e.Parent || old.Kind != e.Kind || old.Operation != e.Operation) || !ok && c.base.missing[id] {
				return nil, false
			}
		}
	}
	baseKey := key
	if key.source == "上次运行" {
		baseKey.previous, baseKey.previousSet = c.previous, true
	}
	baseKey.input = diagnosticSliceIdentity(d.archived)
	baseKey.count = len(d.archived)
	if !d.archiveFilter.valid || d.archiveFilter.key != baseKey {
		d.archiveFilter = diagnosticArchiveFilter{valid: true, key: baseKey, entries: filterDiagnosticEntriesWithLookup(c.base.entries, baseKey, diagnostic.ArchiveCapacity+2*diagnostic.Capacity, false, c.base.lookup)}
		// The original merge leaves same-time/same-ID rows across runs tied.
		// A bounded base must not exclude rows tied at its cutoff in a
		// different published order; use the full view for this rare case.
		if len(d.archiveFilter.entries) == diagnostic.ArchiveCapacity+2*diagnostic.Capacity {
			e := d.archiveFilter.entries[0]
			i := sort.Search(len(d.archived), func(i int) bool {
				v := d.archived[i]
				return v.Started.After(e.Started) || v.Started.Equal(e.Started) && v.ID >= e.ID
			})
			if i+1 < len(d.archived) && d.archived[i+1].Started.Equal(e.Started) && d.archived[i+1].ID == e.ID {
				d.archiveFilter.blocked = true
			}
		}
	}
	if d.archiveFilter.blocked {
		return nil, false
	}
	masked := make(map[diagnosticIdentity]bool, len(c.memory))
	for _, e := range c.memory {
		masked[diagnosticIdentity{e.Run, e.ID}] = true
	}
	candidates := make([]diagnostic.Entry, 0, len(d.archiveFilter.entries)+len(c.memory))
	for _, e := range d.archiveFilter.entries {
		if !masked[diagnosticIdentity{e.Run, e.ID}] {
			candidates = append(candidates, e)
		}
	}
	if key.source != "上次运行" {
		current := make(map[diagnosticIdentity]diagnostic.Entry, len(c.memory))
		for _, e := range c.memory {
			current[diagnosticIdentity{e.Run, e.ID}] = e
		}
		lookup := func(id diagnosticIdentity) (diagnostic.Entry, bool) {
			if e, ok := current[id]; ok {
				return e, true
			}
			return c.base.lookup(id)
		}
		candidates = append(candidates, filterDiagnosticEntriesWithLookup(c.memory, key, diagnostic.ArchiveCapacity, false, lookup)...)
	}
	// Preserve the published order, even when different runs share timestamps/IDs.
	type positioned struct {
		entry    diagnostic.Entry
		position int
	}
	positions := make([]positioned, 0, len(candidates))
	for _, e := range candidates {
		pos := sort.Search(len(d.entries), func(i int) bool {
			v := d.entries[i]
			return v.Started.After(e.Started) || v.Started.Equal(e.Started) && v.ID >= e.ID
		})
		for pos < len(d.entries) && d.entries[pos].Started.Equal(e.Started) && d.entries[pos].ID == e.ID && d.entries[pos].Run != e.Run {
			pos++
		}
		if pos >= len(d.entries) || d.entries[pos].Run != e.Run || d.entries[pos].ID != e.ID {
			return nil, false
		}
		positions = append(positions, positioned{d.entries[pos], pos})
	}
	sort.Slice(positions, func(i, j int) bool { return positions[i].position < positions[j].position })
	start := max(0, len(positions)-diagnostic.ArchiveCapacity)
	out := make([]diagnostic.Entry, 0, len(positions)-start)
	for _, p := range positions[start:] {
		out = append(out, p.entry)
	}
	return out, true
}
