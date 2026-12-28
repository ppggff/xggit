package app

// Cross-feature coordination. History and code searches share the primary task, retry
// command, CLI projection and workspace fields.

import (
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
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
	return p.queries.RetryDisabled(p.queryRetryContext())
}

type UIQueryFailure = history.FailureState

func queryFailureState(p *page) *UIQueryFailure {
	if p == nil {
		return nil
	}
	return p.queries.FailureState(p.queryRetryContext)
}

// The applied code query is separate from both the failed request and drafts.
type UIAppliedCodeQuery = search.AppliedQuery

func appliedCodeQueryState(p *page) *UIAppliedCodeQuery {
	if p == nil {
		return nil
	}
	return p.search.AppliedQuery(p.Kind(), p.SourceRevision())
}

func (p *page) installQueries(next history.Queries) { p.queries = next }

func (p *page) queryRetryContext() history.RetryContext {
	return (history.RetryPage{Kind: p.Kind(), Revision: p.SourceRevision(), Primary: p.primaryJob.Busy, Detail: p.detailJob.Busy, File: p.fileJob.Busy, List: p.listWaiting(), Source: p.historySourcePending(), Subset: p.search.HasSubset()}).Context()
}
