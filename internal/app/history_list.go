package app

// Cross-feature coordination. Select the history or comparison table supplying the shared
// list.

import (
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
)

// historyListProjection defines the same row scope for search, rendering and
// navigation. It never changes the repository query or selected comparison.
type historyListProjection struct {
	layout  history.Table
	shared  map[string]bool
	key     string
	mode    string
	fixed   bool
	partial bool // The comparison gap is still being read, unavailable or limited.
}

func (p *page) hasCommitTable() bool {
	return p != nil && (hasHistory(p) || p.hasComparisonTable())
}

func (p *page) historyListProjection() historyListProjection {
	base := historyProjectionToken(p)
	shown := p.comparison()
	if !shown.Table() {
		return historyListProjection{layout: p.timeline.Table(), key: base}
	}
	rows := shown.Rows(base, func(oid string) (int, *gitread.Commit) {
		row, ok := historyProjection(p).index.Lookup(oid)
		if !ok {
			return -1, nil
		}
		commit := p.timeline.VisibleCommit(row)
		return row, &commit
	})
	return historyListProjection{layout: history.ComparisonTable(rows.Layout), shared: rows.Shared, key: rows.Key, mode: rows.Mode, fixed: rows.Fixed, partial: rows.Partial}
}
