package app

// Cross-feature coordination. Project page restore, active task and failure
// information into history filter availability.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
)

func historyReadNotReady() *feature.Rejection { return history.ReadNotReady() }

// A history read can be a replaceable filter or a change of the list itself
// (restore, refresh, paging or scope). Only a pending filter can be superseded
// by another edit. The filter owns the read, never the locate input.
type historyFilterState struct {
	status, action            string
	reading, editable, inline bool
	failure                   *QueryFailure
}

func (p *page) historyFilter() historyFilterState {
	f := history.Filtering{Restoring: p.historySourcePending(), Busy: p.primaryJob.Busy, Running: p.filterRunning, Finding: p.timeline.Find().Enabled, Comparing: p.hasComparisonTable()}
	var failure *QueryFailure
	if !f.Busy && p.failedQuery != nil && p.failedQuery.Kind == "history" {
		failure = p.failedQuery
		f.Failed, f.Interrupted, f.Retry = true, failure.Status == "interrupted", retryQueryDisabled(p) == ""
	}
	v := f.Status()
	return historyFilterState{status: v.Status, action: v.Action, reading: v.Reading, editable: v.Editable, inline: v.Inline, failure: failure}
}

func (v historyFilterState) checkEdit() error {
	if !v.editable {
		return historyReadNotReady()
	}
	return nil
}

// runningHistoryQuery is the read an edit made now would replace.
func (p *page) runningHistoryQuery() *QueryFailure {
	if r := p.requestedQuery; r != nil && r.Kind == "history" && r.Status == "running" {
		return r
	}
	return nil
}

// conditionBase is the query an edit changes: the one still being read, which
// the edit replaces, or the last successful one. Text not yet submitted is
// never part of it.
func (p *page) conditionBase() gitread.Query {
	if r := p.runningHistoryQuery(); r != nil {
		return history.ConditionBase(gitread.Query{}, &r.Query, p.timeline.Follow())
	}
	return history.ConditionBase(p.timeline.Query(), nil, p.timeline.Follow())
}

// scopeBase is the reference scope that goes with conditionBase. A selection
// whose read failed or was canceled is not part of it.
func (p *page) scopeBase(s *session) filterState {
	if r := p.runningHistoryQuery(); r != nil && r.Scope != nil {
		return *cloneFilterState(r.Scope)
	}
	return p.historyBaseline(s)
}
