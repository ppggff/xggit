package app

import "xggit/internal/feature"

import "xggit/internal/gitread"

const historyReadingReason = "历史列表正在读取"

func historyReadNotReady() *feature.Rejection {
	return &feature.Rejection{Code: "view_not_ready", Message: historyReadingReason}
}

// A history read can be a replaceable filter or a change of the list itself
// (restore, refresh, paging or scope). Only a pending filter can be superseded
// by another edit. The filter owns the read, never the locate input.
type historyFilterState struct {
	status, action            string
	reading, editable, inline bool
	failure                   *QueryFailure
}

// A manual refresh discovers repository metadata before it starts the list
// job. The same source slot can also serve unrelated file or comment reads.
func (p *page) sourceRefreshing() bool {
	return p.loadingSnapshot || p.sourceJob.Busy && p.sourceJob.Operation == "refresh-repository"
}

func (p *page) historySourcePending() bool { return p.restoreUnfinished() || p.sourceRefreshing() }

func (p *page) historyFilter() historyFilterState {
	restoring := p.historySourcePending()
	v := historyFilterState{
		status:   "complete",
		inline:   p.filterRunning && !p.historyFind.Enabled && !p.hasComparisonTable(),
		reading:  restoring || p.historyJob.Busy,
		editable: !restoring && (!p.historyJob.Busy || p.filterRunning),
	}
	if p.historyJob.Busy {
		v.status = "running"
		if v.editable {
			v.action = "cancel"
		}
	} else if f := p.failedQuery; f != nil && f.Kind == "history" {
		v.failure = f
		v.status = "failed"
		if f.Status == "interrupted" {
			v.status = "canceled"
		}
		if retryQueryDisabled(p) == "" {
			v.action = "retry"
		}
	}
	return v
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
	q := p.query
	if r := p.runningHistoryQuery(); r != nil {
		q = r.Query
	}
	q = cloneUIQuery(q)
	q.Follow = p.follow
	if q.Kind == "" {
		q.Kind = "提交"
	}
	return q
}

// scopeBase is the reference scope that goes with conditionBase. A selection
// whose read failed or was canceled is not part of it.
func (p *page) scopeBase(s *session) filterState {
	if r := p.runningHistoryQuery(); r != nil && r.Scope != nil {
		return *cloneFilterState(r.Scope)
	}
	return p.historyBaseline(s)
}
