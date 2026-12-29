package app

// Cross-feature coordination. Bind a prepared search to the page scope that the pending read
// will replace.

import (
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
)

type historyInputsSummary = history.InputsSummary

var historyInputsFact = history.InputsFact

type historyInputIntent = history.InputChange

// Coordinate the applied history with a replaceable in-flight filter.
func prepareHistoryInputs(id string, args history.Plan, p *page) (*historyInputIntent, error) {
	return p.timeline.PrepareInputs(id, args, historyConditionsFor(p), p.conditionBase())
}

// readHistoryQuery starts a new traversal of an explicit query over the
// reference scope it builds on.
func (a *App) readHistoryQuery(s *session, p *page, q gitread.Query) {
	scope := p.scopeBase(s)
	r := p.timeline.RangeFor(q, &scope, p.Kind() == pagekind.File)
	a.historyMode(s, p, false, a.prefs.HistoryBatch == 0, r.FirstPage(p.repo, s.refs, s.worktrees, preferences.HistoryPageSize(a.prefs.HistoryBatch)))
}
