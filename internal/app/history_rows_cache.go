package app

import (
	"slices"

	"xggit/internal/historyrow"
	"xggit/internal/historyview"
)

const historyRowsCachePages = 4
const historyRowsCacheRows = 12_000

// A single large history can stay parked while a non-history tab is visible.
// Its graph edges are shared with that same live page. Bound the incremental
// row metadata, ancestry lists and badges independently of the graph width.
const parkedHistoryCommits = 80_000
const parkedHistoryParents = 100_000
const parkedHistoryRefs = 2_048

type historyRowsOwner struct {
	epoch, instance uint64
	comparison      bool
}

type historyRowsProjection struct {
	generation          uint64
	parkedProjection    uint64
	lineage             historyLineage
	owner               historyRowsOwner
	key                 string
	cursor, hiddenOwner string
	focused             historyview.Snapshot
	model               historyview.Snapshot
	commits             *historyrow.Document
}

// Entries contain detached display data and follow oldest-to-newest use order.
// Native mounts and executable requests remain on the current history frame.
type historyRowsCache struct {
	entries []historyRowsProjection
}

func (cache *historyRowsCache) slot(owner historyRowsOwner) *historyRowsProjection {
	index := slices.IndexFunc(cache.entries, func(entry historyRowsProjection) bool { return entry.owner == owner })
	if index < 0 {
		cache.entries = append(cache.entries, historyRowsProjection{owner: owner})
	} else if index != len(cache.entries)-1 {
		entry := cache.entries[index]
		copy(cache.entries[index:], cache.entries[index+1:])
		cache.entries[len(cache.entries)-1] = entry
	}
	return &cache.entries[len(cache.entries)-1]
}

func (cache *historyRowsCache) trim() {
	total := 0
	for _, entry := range cache.entries {
		total += entry.model.Count()
	}
	drop := 0
	// Keep the current entry even when it exceeds the budget on its own.
	// It remains useful for active frames and is discarded when it goes away.
	for len(cache.entries)-drop > 1 && (len(cache.entries)-drop > historyRowsCachePages || total > historyRowsCacheRows) {
		total -= cache.entries[drop].model.Count()
		drop++
	}
	cache.entries = slices.Delete(cache.entries, 0, drop)
}

func (a *App) pruneHistoryRows() {
	active := a.current()
	// Never park a large table projection for a background repository.
	a.historyRows.entries = slices.DeleteFunc(a.historyRows.entries, func(entry historyRowsProjection) bool {
		for _, session := range a.sessions.All() {
			if session.commandEpoch == entry.owner.epoch {
				for _, p := range session.pages.All() {
					if p.commandInstance != entry.owner.instance {
						continue
					}
					if entry.model.Count() <= historyRowsCacheRows || a.historyMount.page == p {
						return false
					}
					return session != active || entry.parkedProjection == 0 || entry.parkedProjection != p.historyProjection.projection ||
						len(p.graph.Rows) != entry.model.Count() || p.historyProjection.rows != &p.graph.Rows[0] ||
						len(session.refs) > parkedHistoryRefs
				}
				return true
			}
		}
		return true
	})
}
