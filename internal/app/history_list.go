package app

// Cross-feature coordination. Select the history or comparison table supplying the shared
// list.

import (
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
)

// historyListProjection defines the same row scope for search, rendering and
// navigation. It never changes the repository query or selected comparison.
type historyListProjection = history.ListProjection

func (p *page) hasCommitTable() bool {
	return p != nil && (hasHistory(p) || p.hasComparisonTable())
}

func (p *page) historyListProjection() historyListProjection {
	base := historyProjectionToken(p)
	shown := p.comparison()
	if !shown.Table() {
		return p.timeline.List(base)
	}
	rows := shown.Rows(base, func(oid string) (int, *gitread.Commit) { return p.timeline.Listed(historyProjection(p).Index(), oid) })
	return history.ComparisonList(rows.Layout, rows.Shared, rows.Key, rows.Mode, rows.Fixed, rows.Partial)
}
