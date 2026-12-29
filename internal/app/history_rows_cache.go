package app

// Native mount. Retain only bounded row projections for visible and recently parked history
// components.

import (
	"xggit/internal/feature/history"
)

type historyRowsCache = history.RowCache

func (a *App) pruneHistoryRows() {
	active := a.current()
	a.historyRows.Prune(func(owner history.RowOwner) history.Retention {
		for _, session := range a.sessions.All() {
			if session.commandEpoch != owner.Epoch {
				continue
			}
			for _, p := range session.pages.All() {
				if p.commandInstance == owner.Instance {
					return history.Retention{Present: true, Mounted: a.historyMount.page == p, Active: session == active, Version: p.historyProjection.Version(), Rows: p.timeline.Visible(), References: len(session.refs), SameRows: p.historyProjection.Rows() == p.timeline.RowsKey()}
				}
			}
			break
		}
		return history.Retention{}
	})
}
