package app

import (
	"context"
	"fmt"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/searchread"
)

type searchContextRead struct {
	pageRead
	snapshot             *savedPage
	projection, revision string
	row                  int
	hit                  gitread.Match
	hits                 map[int]gitread.Match
	cached               bool
}
type searchContextResult struct {
	lines   []string
	failure error
}

func (a *App) prepareSearchContext(p *page, e *cmdexec.Execution) (*searchContextRead, error) {
	s := a.sessionForPage(p)
	if s == nil || p.repo == nil || p.kind != pagekind.Search {
		return nil, fmt.Errorf("搜索上下文缺少原页面")
	}
	if p.matchRow == p.searchReading.row {
		return nil, nil
	}
	p.captureSearchComponentPose()
	plan := &searchContextRead{pageRead: a.newPageRead(s, p, &p.searchReading.job, e), projection: resultProjectionToken(p), revision: p.sourceRev, row: p.matchRow, hits: map[int]gitread.Match{}}
	if plan.row >= 0 && plan.row < len(p.matches) {
		plan.hit = p.matches[plan.row]
		plan.hit.Ranges = slices.Clone(plan.hit.Ranges)
		for line, hit := range p.searchReading.index[plan.hit.Path] {
			hit.Ranges = slices.Clone(hit.Ranges)
			plan.hits[line] = hit
		}
		plan.cached = p.sourceRev != "WORKTREE" && p.searchReading.path == plan.hit.Path && p.searchReading.lines != nil && searchread.Validate(p.searchReading.lines, plan.hit) == nil
	}
	return plan, nil
}
func installSearchContextTarget(plan *searchContextRead) {
	p := plan.page
	v := &p.searchReading
	if plan.hit.Line == 0 || plan.cached {
		v.previous = searchContextDisplay{}
	} else if current := installedSearchContext(p); current.id != "" {
		v.previous = current
	}
	v.job.Stop()
	v.job.Err = ""
	v.row = plan.row
	p.searchContextX, p.searchContextY = 0, 0
	if !plan.cached {
		v.path, v.lines, v.hits = "", nil, nil
	} else {
		v.hits = plan.hits
	}
}
func (a *App) searchContext(p *page) {
	e := a.commands.active
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil && undoOf(e) == nil {
		a.error = "搜索上下文缺少正式执行合同"
		return
	}
	plan, err := a.prepareSearchContext(p, e)
	if err != nil {
		e.Fail("missing_context_contract", err.Error())
		return
	}
	if plan == nil {
		return
	}
	plan.resources = a.repositoryTaskResources(e, &p.searchReading.job, p.repo)
	before := bodySummary{Kind: "search-context", Revision: p.sourceRev, Path: p.searchReading.path, Count: len(p.searchReading.lines)}
	after := bodySummary{Kind: "search-context", Revision: plan.revision, Path: plan.hit.Path, Status: "pending"}
	if plan.cached {
		after.Status, after.Count = "ready", len(p.searchReading.lines)
	} else if plan.hit.Line == 0 {
		after.Status = "cleared"
	}
	beforeTarget := a.lifecycleValue(plan.owner, p, p.repo, "reading")
	afterTarget := beforeTarget
	beforeTarget.Revision, beforeTarget.Path = p.sourceRev, p.searchReading.path
	afterTarget.Phase, afterTarget.Revision, afterTarget.Path = "context-requested", plan.revision, plan.hit.Path
	if !a.publishReadModel(e, "search.context.target.applied", cmdkernel.Target{Facts: cmdkernel.Facts{bodyFact.Of(&before), feature.LifecycleFact.Of(&beforeTarget)}}, cmdkernel.Target{Facts: cmdkernel.Facts{bodyFact.Of(&after), feature.LifecycleFact.Of(&afterTarget)}}, func() { installSearchContextTarget(plan) }) {
		return
	}
	if plan.hit.Line > 0 && !plan.cached {
		a.beginSearchContextRead(plan, a.commands.activeTask)
	}
}
func (a *App) readSnapshotSearchContext(origin *searchReadPlan) {
	if origin == nil || !origin.installed || origin.execution != nil || origin.saved == nil || !origin.restoring || origin.resources.binding == nil || a.commands.active != nil || a.commands.activeTask != nil || a.taskBinding != origin.resources.binding || origin.page.primaryJob.Seq != origin.generation || !origin.guard.Matches(a.liveOpenPageGuard(origin.owner, origin.page)) {
		a.error = "搜索上下文恢复缺少已安装的原快照合同"
		return
	}
	plan, err := a.prepareSearchContext(origin.page, nil)
	if err != nil {
		a.error = err.Error()
		return
	}
	if plan == nil {
		return
	}
	plan.resources, plan.snapshot = origin.resources, origin.saved
	installSearchContextTarget(plan)
	if plan.hit.Line > 0 && !plan.cached {
		a.beginSearchContextRead(plan, nil)
	}
}
func (a *App) beginSearchContextRead(plan *searchContextRead, parent *cmdexec.Task) {
	if plan == nil || plan.resources.binding == nil && plan.resources.err == nil || plan.execution == nil && plan.snapshot == nil {
		a.error = "搜索上下文缺少执行或快照结果合同"
		if plan != nil && plan.execution != nil {
			plan.execution.Fail("missing_search_contract", a.error)
		}
		return
	}
	plan.start(a, parent, plan.repo.Location(), "load-search-result", func(ctx context.Context) (func(), error) {
		result := searchContextResult{}
		data, err := plan.repo.Blob(ctx, plan.revision, plan.hit.Path, gitread.MaxBlob)
		if err == nil {
			result.lines, err = searchread.ContextLines(data, plan.hit)
		}
		result.failure = err
		return func() { a.publishSearchContext(plan, result) }, err
	})
}
func (a *App) searchContextReadCurrent(plan *searchContextRead) bool {
	p := plan.page
	if !plan.current(a) || !readtarget.SameRepository(p.repo, plan.repo) || p.sourceRev != plan.revision || resultProjectionToken(p) != plan.projection || p.matchRow != plan.row || p.searchReading.row != plan.row || plan.row < 0 || plan.row >= len(p.matches) {
		return false
	}
	hit := p.matches[plan.row]
	return hit.Path == plan.hit.Path && hit.Line == plan.hit.Line && hit.Text == plan.hit.Text
}
func installSearchContextResult(plan *searchContextRead, result searchContextResult) {
	p := plan.page
	p.searchReading.path, p.searchReading.lines, p.searchReading.hits = plan.hit.Path, result.lines, plan.hits
	p.searchReading.previous = searchContextDisplay{}
}
func (a *App) publishSearchContext(plan *searchContextRead, result searchContextResult) bool {
	if !a.searchContextReadCurrent(plan) {
		plan.discard()
		return false
	}
	body := bodySummary{Kind: "search-context", Status: pageReadStatus(result.failure), Revision: plan.revision, Path: plan.hit.Path}
	if result.failure == nil {
		body.Count = len(result.lines)
	}
	return plan.publish(a, pageReadResult{body: body, nested: true, install: func() { installSearchContextResult(plan, result) }})
}
