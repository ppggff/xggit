package app

// Cross-feature coordination. Bind a prepared search to the page scope that the
// pending read will replace.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

type historyInputsSummary = history.InputsSummary

var historyInputsFact = history.InputsFact

type historyInputIntent = history.InputChange

func historyInputSnapshot(p *page) historyread.Inputs { return p.timeline.InputSnapshot() }

// Coordinate the applied history with a replaceable in-flight filter.
func prepareHistoryInputs(id string, args cmdexec.Args, p *page) (*historyInputIntent, error) {
	switch id {
	case "history.search", "history.filter.add", "history.filters.clear":
		return p.timeline.PrepareInputs(id, historyEdit(args), historyConditionsFor(p), p.conditionBase())
	}
	return nil, nil
}

// readHistoryQuery starts a new traversal of an explicit query over the
// reference scope it builds on.
func (a *App) readHistoryQuery(s *session, p *page, q gitread.Query) {
	scope := p.scopeBase(s)
	q = p.historyRangeFor(q, &scope).resolve(s, p.repo)
	q.Skip, q.Limit = 0, a.historyBatchSize()
	a.historyMode(s, p, false, a.prefs.HistoryBatch == 0, q)
}
