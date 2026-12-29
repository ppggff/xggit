package app

// Cross-feature coordination. Combine the shared table with history or comparison selection
// and local filtering.

import (
	"xggit/internal/feature/history"
)

// historyTable is the displayed row order, distinct from both the repository
// traversal and the full range of a locate scan. Only comparison filtering
// changes that order. It never changes the persisted pair or history selection.
type historyTable = history.TableView

func (p *page) displayedHistory() historyTable {
	list := p.historyListProjection()
	if !list.Local() {
		return list.History(p.timeline, p.observedSelection())
	}
	f := p.compare.Find()
	found := p.findInHistoryList(list, f)
	pair, _, _ := p.comparison().Compared()
	return list.Comparison(f, found, p.timeline.Cursor(), pair, p.compare.Visiting(), p.CommitID())
}
