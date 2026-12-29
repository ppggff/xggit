package app

// Cross-feature coordination. Project page restore, active task and failure information into
// history filter availability.

import (
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
)

// Only the shared slot, restoration and other mounted views are live facts.
func (p *page) historyFilter() history.FilterStatus {
	return p.queries.FilterView(history.Filtering{Restoring: p.historySourcePending(), Busy: p.primaryJob.Busy, Running: p.filterRunning, Finding: p.timeline.Find().Enabled, Comparing: p.hasComparisonTable()}, func() history.RetryContext { return p.queryRetryContext() })
}

func (p *page) conditionBase() gitread.Query {
	return p.queries.EditBase(p.timeline)
}
func (p *page) scopeBase(s *session) filterState {
	return p.queries.EditScope(func() history.Filter { return p.historyBaseline(s) })
}
