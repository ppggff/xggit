package history

import (
	"slices"
	"xggit/internal/historyrow"
	"xggit/internal/historyview"
)

// RowCache retains only detached models, never a native input or command port.
const (
	CachePages    = 4
	CacheRows     = 12_000
	ParkedCommits = 80_000
	ParkedParents = 100_000
	ParkedRefs    = 2_048
)

type RowOwner struct {
	Epoch, Instance uint64
	Comparison      bool
}

type rowEntry struct {
	generation          uint64
	parkedProjection    uint64
	lineage             Lineage
	owner               RowOwner
	key                 string
	cursor, hiddenOwner string
	focused             historyview.Snapshot
	model               historyview.Snapshot
	commits             *historyrow.Document
}

// Entries contain detached display data and follow oldest-to-newest use order.
// Native mounts and executable requests remain on the current history frame.
type RowCache struct {
	entries []*rowEntry
}

func (cache *RowCache) slot(owner RowOwner) *rowEntry {
	index := slices.IndexFunc(cache.entries, func(entry *rowEntry) bool { return entry.owner == owner })
	if index < 0 {
		cache.entries = append(cache.entries, &rowEntry{owner: owner})
	} else if index != len(cache.entries)-1 {
		entry := cache.entries[index]
		copy(cache.entries[index:], cache.entries[index+1:])
		cache.entries[len(cache.entries)-1] = entry
	}
	return cache.entries[len(cache.entries)-1]
}

func (cache *RowCache) trim() {
	total := 0
	for _, entry := range cache.entries {
		total += entry.model.Count()
	}
	drop := 0
	// Keep the current entry even when it exceeds the budget on its own.
	// It remains useful for active frames and is discarded when it goes away.
	for len(cache.entries)-drop > 1 && (len(cache.entries)-drop > CachePages || total > CacheRows) {
		total -= cache.entries[drop].model.Count()
		drop++
	}
	cache.entries = slices.Delete(cache.entries, 0, drop)
}

type RowSource struct {
	Owner       RowOwner
	Key, Cursor string
	Generation  uint64
	Busy        bool
	References  int
}
type Retention struct {
	Present, Mounted, Active bool
	Version                  uint64
	Rows, References         int
	SameRows                 bool
}

func (c *RowCache) Len() int             { return len(c.entries) }
func (c *RowCache) Owner(i int) RowOwner { return c.entries[i].owner }
func (c *RowCache) Prune(lookup func(RowOwner) Retention) {
	c.entries = slices.DeleteFunc(c.entries, func(entry *rowEntry) bool {
		current := lookup(entry.owner)
		if !current.Present {
			return true
		}
		n := entry.model.Count()
		if n <= CacheRows || current.Mounted {
			return false
		}
		return !current.Active || entry.parkedProjection == 0 || entry.parkedProjection != current.Version || current.Rows != n || !current.SameRows || current.References > ParkedRefs
	})
}

// Frame moves an entry to the most recent position, rebuilding only its rows
// or its cursor decoration when necessary. The builder is never retained.
func (c *RowCache) Frame(v RowSource, s State, projection RowProjection, build func() (historyview.Snapshot, *historyrow.Document)) (historyview.Snapshot, *historyrow.Document, string) {
	comparing := v.Owner.Comparison
	cached := c.slot(v.Owner)
	rebuildRows := cached.commits == nil || cached.key != v.Key || !v.Busy && cached.generation != v.Generation
	if rebuildRows {

		model, doc := build()
		*cached = rowEntry{owner: v.Owner, key: v.Key, model: model, commits: doc}
		if !comparing {
			cached.lineage = s.Lineage(projection.Index())
		}
		if !comparing && s.Visible() > CacheRows && s.Len() <= ParkedCommits &&
			cached.lineage.ParentCount() <= ParkedParents && v.References <= ParkedRefs {
			cached.parkedProjection = projection.Version()
		}
	}
	if rebuildRows || cached.cursor != v.Cursor {
		flags := cached.lineage.Related(v.Cursor)
		// Build preserves commit order and only drops rows hidden by folding.
		if !comparing && len(flags) > 0 && s.Visible() != s.Len() {
			visible := make([]uint8, s.Visible())
			for i := range s.Visible() {
				if pos, ok := cached.lineage.Lookup(s.VisibleID(i)); ok {
					visible[i] = flags[pos]
				}
			}
			flags = visible
		}
		cached.hiddenOwner = ""
		if !comparing && v.Cursor != "" && s.Row() < 0 && len(s.Folds()) > 0 {
			index := s.FoldIndex()
			for i, visibleID := range s.VisibleIDs() {
				if s.HiddenCount(i) > 0 && index.Foldable(visibleID)[v.Cursor] {
					cached.hiddenOwner = visibleID
					break
				}
			}
		}
		cached.cursor = v.Cursor
		cached.focused = cached.model.WithCommitFocus(flags)
	}
	cached.generation = v.Generation
	if rebuildRows {
		c.trim()
	}
	hidden := ""
	if !comparing && cached.hiddenOwner != "" && s.Row() < 0 && s.Selected().Has(v.Cursor) {
		hidden = cached.hiddenOwner
	}
	return cached.focused, cached.commits, hidden
}
