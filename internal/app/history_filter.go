package app

const historyReadingReason = "历史列表正在读取"

func historyReadNotReady() *commandPreparationError {
	return &commandPreparationError{code: "view_not_ready", message: historyReadingReason}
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
	return p.loadingSnapshot || p.sourceJob.busy && p.sourceJob.operation == "refresh-repository"
}

func (p *page) historySourcePending() bool { return p.restoreUnfinished() || p.sourceRefreshing() }

func (p *page) historyFilter() historyFilterState {
	restoring := p.historySourcePending()
	v := historyFilterState{
		status:   "complete",
		inline:   p.filterRunning && !p.historyFind.Enabled && !p.hasComparisonTable(),
		reading:  restoring || p.historyJob.busy,
		editable: !restoring && (!p.historyJob.busy || p.filterRunning),
	}
	if p.historyJob.busy {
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
