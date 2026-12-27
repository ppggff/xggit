package app

// Cross-feature coordination. History and code searches share the primary task, retry
// command, CLI projection and workspace fields.

import (
	"xggit/internal/feature/history"
	"xggit/internal/pagekind"
)

type QueryFailure = history.QueryFailure

func failedQuery(p *page) *QueryFailure {
	if p == nil {
		return nil
	}
	return p.queries.Failed()
}

func beginQuery(p *page, request QueryFailure) history.QueryAttempt {
	p.queries = p.queries.Start(request)
	return p.queries.Attempt()
}

func trackQuery(p *page, request QueryFailure) {
	pending := beginQuery(p, request)
	p.primaryJob.Observe(func(err error) { settleQuery(p, pending, err) })
}
func settleQuery(p *page, pending history.QueryAttempt, err error) {
	p.queries = p.queries.Settled(pending, err)
}
func retryQueryDisabled(p *page) string {
	if p == nil {
		return (history.Queries{}).RetryDisabled(history.RetryContext{})
	}
	return p.queries.RetryDisabled(history.RetryContext{
		Reading: p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy || p.listWaiting() || p.historySourcePending(),
		Search:  p.kind == pagekind.Search, History: hasHistory(p), Revision: p.sourceRev, Subset: p.search.HasSubset(),
	})
}

type UIQueryFailure struct {
	QueryFailure
	CanRetry bool   `json:"canRetry"`
	Disabled string `json:"disabledReason,omitempty"`
}

func queryFailureState(p *page) *UIQueryFailure {
	f := failedQuery(p)
	if f == nil {
		return nil
	}
	reason := retryQueryDisabled(p)
	return &UIQueryFailure{QueryFailure: *f, CanRetry: reason == "", Disabled: reason}
}

// The applied code query is separate from both the failed request and drafts.
type UIAppliedCodeQuery struct {
	Text     string `json:"text"`
	Regexp   bool   `json:"regexp"`
	Revision string `json:"revision"`
}

func appliedCodeQueryState(p *page) *UIAppliedCodeQuery {
	if p == nil || p.kind != pagekind.Search || !p.search.Shown() {
		return nil
	}
	return &UIAppliedCodeQuery{Text: p.search.Query().Text, Regexp: p.search.Query().Regexp, Revision: p.sourceRev}
}

func (p *page) restoreQueryStatus(failed, requested *QueryFailure) {
	p.queries = history.RestoreQueries(failed, requested)
}
