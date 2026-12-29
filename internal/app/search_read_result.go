package app

// Cross-feature coordination. Connect search reads to the page lifecycle and publish results
// for the matching request.

import (
	"context"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// searchRead is one read of a page of results: a new search, the same one again,
// or that of a saved page. Only the last may run without an execution.
type searchRead struct {
	pageRead
	search.ReadPlan
}

type searchReadResult struct {
	results search.Results
	failure error
}

func (a *App) search(p *page, remember ...bool) {
	a.searchText(p, p.timeline.Draft().Text(), p.timeline.Draft().Regexp(), len(remember) == 0 || remember[0])
}

// searchText runs an explicit search, or the last one again when it is not to be
// recorded. The page's field may hold other text.
func (a *App) searchText(p *page, text string, regexp, record bool) {
	e := a.commands.active
	s := a.sessionForPage(p)
	if e == nil || e.Kernel == nil || !readsPages(e) || s == nil || p.repo == nil || p.Kind() != pagekind.Search {
		a.reportError("Search读取缺少正式执行合同")
		if e != nil {
			e.Fail("missing_search_contract", a.error)
		}
		return
	}
	next, ok := p.search.StartQuery(search.Query{Text: text, Regexp: regexp}, record, func() search.State { p.captureSearchComponentPose(); return p.search })
	if !ok {
		return
	}
	plan := a.newSearchRead(s, p, e, next)
	plan.resources = a.repositoryTaskResources(e, p.primaryReadSlot(), p.repo)
	plan.ReadPlan = plan.WithRecording(p.repo.Path, record)
	a.beginSearchRead(plan, a.commands.activeTask)
	if query, ok := plan.TrackedQuery(); ok {
		trackQuery(p, QueryFailure{Kind: "code", Query: query, Revision: plan.Revision})
	}
}

func (a *App) newSearchRead(s *session, p *page, e *cmdexec.Execution, next search.Target) *searchRead {
	return &searchRead{pageRead: a.newPageRead(s, p, p.primaryReadSlot(), e), ReadPlan: p.search.Freeze(p.SourceRevision(), next)}
}

// readRestoredSearch runs the search of a saved page whose repository has just
// been confirmed.
func (a *App) readRestoredSearch(origin *pageRestoreRead) {
	if origin == nil || !a.pageRestoreContinuationCurrent(origin) {
		a.reportError("Search恢复缺少原快照读取合同")
		return
	}
	p := origin.page
	p.search = p.search.Awaiting(savedSearchTarget(origin.snapshot))
	next, _ := p.search.Waiting()
	plan := a.newSearchRead(origin.owner, p, origin.execution, next)
	plan.resources = origin.resources
	a.beginSearchRead(plan, origin.task)
}

func (a *App) beginSearchRead(plan *searchRead, parent *cmdexec.Task) {
	p := plan.page
	p.stopFileRead()
	p.searchJob.Stop()
	if plan.start(a, parent, plan.repo.Location(), "search-code", func(ctx context.Context) (func(), error) {
		var result searchReadResult
		result.results, result.failure = search.Read(ctx, plan.repo, plan.Revision, plan.Next.Query, plan.Subset)
		return func() { a.publishSearchResult(plan, result) }, result.failure
	}) {
		p.search = p.search.WithRead(plan.generation)
	}
}

func (a *App) searchReadCurrent(plan *searchRead) bool {
	p := plan.page
	return plan.current(a) && (plan.execution != nil || plan.Next.Saved) && p.search.Owns(plan.generation) && p.Kind() == pagekind.Search && readtarget.SameRepository(p.repo, plan.repo) && p.SourceRevision() == plan.Revision
}

func (a *App) publishSearchResult(plan *searchRead, result searchReadResult) bool {
	if !a.searchReadCurrent(plan) {
		plan.discard()
		return false
	}
	delivery := plan.Delivery(result.results, pages.ReadStatus(result.failure), result.failure != nil)
	p := plan.page
	if !plan.publish(a, pageReadResult{body: delivery.Body, install: func() {
		p.captureSearchComponentPose()
		p.showResults(plan.Next, result.results)
	}}) {
		return false
	}
	if delivery.Remember != nil {
		a.rememberSearch(plan.repo, *delivery.Remember)
	}
	if delivery.Context {
		a.readNearby(p, plan.execution, plan.resources)
	}
	return true
}
