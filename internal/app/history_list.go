package app

import (
	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// historyListProjection defines the same row scope for search, rendering and
// navigation. It never changes the repository query or selected comparison.
type historyListProjection struct {
	layout  graph.Layout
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
		return historyListProjection{layout: p.graph, key: base}
	}
	rows := shown.Rows(base, func(oid string) (int, *gitread.Commit) {
		row, ok := historyProjection(p).index.Lookup(oid)
		if !ok {
			return -1, nil
		}
		return row, p.graph.Rows[row].Commit
	})
	return historyListProjection{layout: rows.Layout, shared: rows.Shared, key: rows.Key, mode: rows.Mode, fixed: rows.Fixed, partial: rows.Partial}
}
