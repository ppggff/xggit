package app

// Cross-feature coordination. Check the requested search match before replacing its nearby
// lines.

import (
	"context"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"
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
	if _, wanted := p.search.Unread(p.SourceRevision()); wanted {
		a.readNearby(p, e, a.repositoryTaskResources(e, &p.searchJob, p.repo))
	}
}

func (a *App) readNearby(p *page, e *cmdexec.Execution, resources taskResources) {
	s := a.sessionForPage(p)
	if s == nil || p.repo == nil || p.Kind() != pagekind.Search {
		a.reportError("搜索上下文缺少原页面")
		if e != nil {
			e.Fail("missing_context_contract", a.error)
		}
		return
	}
	wanted, ok := p.search.Unread(p.SourceRevision())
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
	p, hit := plan.page, plan.wanted.Hit
	path, lines := p.search.File()
	before := bodySummary{Kind: "search-context", Revision: plan.revision, Path: path, Count: lines}
	after := bodySummary{Kind: "search-context", Revision: plan.revision, Path: hit.Path, Status: "pending"}
	if plan.wanted.Known() {
		after.Status, after.Count = "ready", lines
	}
	from := a.lifecycleValue(plan.owner, p, p.repo, "reading")
	to := from
	from.Path = path
	to.Phase, to.Path = "context-requested", hit.Path
	target := func(body *bodySummary, page *feature.LifecycleSummary) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{feature.BodyFact.Of(body), feature.LifecycleFact.Of(page)}}
	}
	return a.publishReadModel(plan.execution, "search.context.target.applied", target(&before, &from), target(&after, &to), ask)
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
