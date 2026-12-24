package app

import (
	"context"
	"fmt"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/searchread"
)

type searchContextRead struct {
	owner                *session
	page                 *page
	repo                 *gitread.Repo
	guard                cmdkernel.Guard
	execution            *cmdexec.Execution
	task                 *cmdexec.Task
	resources            taskResources
	snapshot             *savedPage
	generation           uint64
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
	if s == nil || p.repo == nil || p.kind != "search" {
		return nil, fmt.Errorf("搜索上下文缺少原页面")
	}
	if p.matchRow == p.searchReading.row {
		return nil, nil
	}
	p.captureSearchComponentPose()
	plan := &searchContextRead{owner: s, page: p, repo: p.repo, guard: a.historyOwnerGuard(s, p), execution: e, projection: resultProjectionToken(p), revision: p.sourceRev, row: p.matchRow, hits: map[int]gitread.Match{}}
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
	if !a.publishReadModel(e, "search.context.target.applied", cmdkernel.Target{Facts: cmdkernel.Facts{bodyFact.Of(&before), lifecycleFact.Of(&beforeTarget)}}, cmdkernel.Target{Facts: cmdkernel.Facts{bodyFact.Of(&after), lifecycleFact.Of(&afterTarget)}}, func() { installSearchContextTarget(plan) }) {
		return
	}
	if plan.hit.Line > 0 && !plan.cached {
		a.beginSearchContextRead(plan, a.commands.activeTask)
	}
}
func (a *App) readSnapshotSearchContext(origin *searchReadPlan) {
	if origin == nil || !origin.installed || origin.execution != nil || origin.saved == nil || !origin.restoring || origin.resources.binding == nil || a.commands.active != nil || a.commands.activeTask != nil || a.taskBinding != origin.resources.binding || origin.page.historyJob.Seq != origin.generation || !origin.guard.Matches(a.liveOpenPageGuard(origin.owner, origin.page)) {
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
	a.runTask(plan.execution, parent, &plan.page.searchReading.job, plan.repo.Location(), "load-search-result", plan.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		result := searchContextResult{}
		data, err := plan.repo.Blob(ctx, plan.revision, plan.hit.Path, gitread.MaxBlob)
		if err == nil {
			result.lines, err = searchread.ContextLines(data, plan.hit)
		}
		result.failure = err
		return func() {
			if plan.execution == nil {
				a.installSnapshotSearchContext(plan, result)
			} else {
				a.publishCommandSearchContext(plan, result)
			}
		}, err
	})
	plan.generation, plan.task = plan.page.searchReading.job.Seq, plan.page.searchReading.job.Command
}
func (a *App) searchContextReadCurrent(plan *searchContextRead) bool {
	if plan == nil || a.closing || plan.page == nil || plan.owner == nil || plan.resources.binding == nil || plan.generation == 0 {
		return false
	}
	p := plan.page
	if !plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p)) || !sameReadRepository(p.repo, plan.repo) || p.sourceRev != plan.revision || resultProjectionToken(p) != plan.projection || p.searchReading.job.Seq != plan.generation || p.matchRow != plan.row || p.searchReading.row != plan.row || plan.row < 0 || plan.row >= len(p.matches) || a.commands.active != plan.execution || a.commands.activeTask != plan.task || a.taskBinding != plan.resources.binding {
		return false
	}
	hit := p.matches[plan.row]
	return hit.Path == plan.hit.Path && hit.Line == plan.hit.Line && hit.Text == plan.hit.Text
}
func discardSearchContextRead(plan *searchContextRead) {
	if plan != nil && plan.page != nil && plan.page.searchReading.job.Seq == plan.generation {
		plan.page.searchReading.job.Result, plan.page.searchReading.job.Completed = "canceled", false
	}
}
func installSearchContextResult(plan *searchContextRead, result searchContextResult) {
	if result.failure != nil {
		return
	}
	p := plan.page
	p.searchReading.path, p.searchReading.lines, p.searchReading.hits = plan.hit.Path, result.lines, plan.hits
	p.searchReading.previous = searchContextDisplay{}
}
func (a *App) publishCommandSearchContext(plan *searchContextRead, result searchContextResult) bool {
	if !a.searchContextReadCurrent(plan) || plan.execution == nil || plan.task == nil {
		discardSearchContextRead(plan)
		return false
	}
	e, p := plan.execution, plan.page
	status, count := "ready", len(result.lines)
	if result.failure != nil {
		status, count = "failed", 0
	}
	before := a.lifecycleValue(plan.owner, p, p.repo, "reading")
	after := before
	before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
	after.Phase, after.Revision, after.Path = "body-"+status, plan.revision, plan.hit.Path
	body := bodySummary{Kind: "search-context", Status: status, Revision: plan.revision, Path: plan.hit.Path, Count: count}
	fact := cmdkernel.Effect{Kind: "page.body." + status, Before: cmdkernel.Target{Owner: plan.task.Kernel.Guard.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: plan.task.Kernel.Guard.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&after), bodyFact.Of(&body)}}}
	err := plan.task.Kernel.Commit(plan.task.Kernel.Guard, []cmdkernel.Effect{fact}, func() cmdkernel.StateToken {
		installSearchContextResult(plan, result)
		if lifecycleOf(e) != nil {
			lifecycleOf(e).state = after
		}
		return a.uiStateToken()
	})
	if err != nil {
		e.Fail("publication_failed", err.Error())
		return false
	}
	return true
}
func (a *App) installSnapshotSearchContext(plan *searchContextRead, result searchContextResult) bool {
	if !a.searchContextReadCurrent(plan) || plan.execution != nil || plan.task != nil || plan.snapshot == nil {
		discardSearchContextRead(plan)
		return false
	}
	if result.failure != nil {
		return false
	}
	installSearchContextResult(plan, result)
	return true
}
