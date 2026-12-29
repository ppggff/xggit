package app

// Cross-feature coordination. Check the requested search match before replacing its nearby
// lines.

import (
	"context"
	"xggit/internal/feature/pages"
	"xggit/internal/pagekind"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/search"
	"xggit/internal/readtarget"
)

// nearbyRead reads the file around the match under the cursor of a page of
// results. A page that is restored without an execution also reads it so.
type nearbyRead struct {
	pageRead
	projection, revision string
	wanted               search.Nearby
}

type nearbyResult struct {
	lines   []string
	failure error
}

// searchContext reads that file for the active command, unless it is there.
func (a *App) searchContext(p *page) {
	e := a.commands.active
	if e == nil || e.Kernel == nil || !readsPages(e) {
		a.reportError("搜索上下文缺少正式执行合同")
		return
	}
	if p.search.NeedsContext() {
		a.readNearby(p, e, a.repositoryTaskResources(e, &p.searchJob, p.repo))
	}
}

func (a *App) readNearby(p *page, e *cmdexec.Execution, resources taskResources) {
	s := a.sessionForPage(p)
	wanted, ok, err := search.PrepareNearby(s != nil && p != nil && p.repo != nil, func() (search.State, pagekind.Kind, string) { return p.search, p.Kind(), p.SourceRevision() })
	if err != nil {
		a.reportError(err.Error())
		if e != nil {
			e.Fail("missing_context_contract", a.error)
		}
		return
	}
	if !ok {
		return
	}
	p.captureSearchComponentPose()
	plan := &nearbyRead{pageRead: a.newPageRead(s, p, &p.searchJob, e), projection: resultProjectionToken(p), revision: p.SourceRevision(), wanted: wanted}
	plan.resources = resources
	ask := func() {
		p.searchJob.Stop()
		p.searchJob.ReportError("")
		p.search = p.search.Asking(wanted)
	}
	if e == nil {
		ask()
	} else if !a.publishNearbyTarget(plan, ask) {
		return
	}
	if !wanted.Known() {
		a.beginNearbyRead(plan, a.commands.activeTask)
	}
}

func (a *App) beginNearbyRead(plan *nearbyRead, parent *cmdexec.Task) {
	plan.start(a, parent, plan.repo.Location(), "load-search-result", func(ctx context.Context) (func(), error) {
		var result nearbyResult
		result.lines, result.failure = plan.wanted.Read(ctx, plan.repo, plan.revision)
		return func() { a.publishNearby(plan, result) }, result.failure
	})
}

func (a *App) publishNearbyTarget(plan *nearbyRead, ask func()) bool {
	p := plan.page
	before, after := plan.wanted.Targets(plan.revision, p.search, a.lifecycleValue(plan.owner, p, p.repo, "reading"))
	return a.publishReadModel(plan.execution, "search.context.target.applied", before, after, ask)
}

func (a *App) nearbyCurrent(plan *nearbyRead) bool {
	p := plan.page
	return plan.current(a) && readtarget.SameRepository(p.repo, plan.repo) && p.SourceRevision() == plan.revision && resultProjectionToken(p) == plan.projection && p.search.Asks(plan.wanted)
}

func (a *App) publishNearby(plan *nearbyRead, result nearbyResult) bool {
	if !a.nearbyCurrent(plan) {
		plan.discard()
		return false
	}
	p := plan.page
	body := bodySummary{Kind: "search-context", Status: pages.ReadStatus(result.failure), Revision: plan.revision, Path: plan.wanted.Hit.Path}
	if result.failure == nil {
		body.Count = len(result.lines)
	}
	return plan.publish(a, pageReadResult{body: body, nested: true, install: func() { p.search = p.search.WithNearby(plan.wanted, result.lines) }})
}
