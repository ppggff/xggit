package app

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/blameread"
	"xggit/internal/gitread"
)

// Every ordinary Blame read belongs to an accepted execution. Snapshot loading
// remains in pageRestoreRead and never enters this user execution port.
type blameRead struct {
	owner          *session
	page           *page
	repo           *gitread.Repo
	guard          commandKernelGuard
	execution      *uiCommandExecution
	task           *uiCommandTask
	resources      taskResources
	generation     uint64
	revision, path string
	selected       savedPage
	record         bool
}
type blameReadResult struct {
	lines   []gitread.BlameLine
	tokens  [][]editor.Token
	failure error
}

func (a *App) loadBlame(p *page) {
	e, parent := a.commands.active, a.commands.activeTask
	s := a.sessionForPage(p)
	if e == nil || e.kernel == nil || e.lifecycle == nil || s == nil || p.repo == nil || p.kind != "blame" {
		a.error = "Blame读取缺少正式执行合同"
		if e != nil {
			e.fail("missing_blame_contract", a.error)
		}
		return
	}
	p.captureBlameComponentPose()
	plan := &blameRead{owner: s, page: p, repo: p.repo, guard: a.historyOwnerGuard(s, p), execution: e, revision: p.sourceRev, path: p.currentPath, selected: savedPage{BlameLine: selectedBlameLine(p), BlameRow: p.blameRow}, record: p.recordReadingVisit}
	plan.resources = a.repositoryTaskResources(e, &p.historyJob, plan.repo)
	p.recordReadingVisit = false
	a.runTask(e, parent, &p.historyJob, plan.repo.Location(), "load-blame", plan.resources, discardCanceledRead, func(ctx context.Context) (func(), error) {
		result := blameReadResult{}
		result.lines, result.failure = plan.repo.Blame(ctx, plan.revision, plan.path)
		if result.failure == nil {
			result.tokens = blameread.Tokens(plan.path, result.lines)
		}
		return func() { a.publishBlameResult(plan, result) }, result.failure
	})
	plan.generation, plan.task = p.historyJob.seq, p.historyJob.command
}
func (a *App) blameReadCurrent(plan *blameRead) bool {
	if plan == nil || a.closing || plan.owner == nil || plan.page == nil || plan.resources.binding == nil || plan.generation == 0 || plan.execution == nil || plan.task == nil {
		return false
	}
	p := plan.page
	return plan.guard.matches(a.liveOpenPageGuard(plan.owner, p)) && p.kind == "blame" && sameReadRepository(p.repo, plan.repo) && p.sourceRev == plan.revision && p.currentPath == plan.path && p.historyJob.seq == plan.generation && a.commands.active == plan.execution && a.commands.activeTask == plan.task && a.taskBinding == plan.resources.binding
}
func (a *App) publishBlameResult(plan *blameRead, result blameReadResult) bool {
	if !a.blameReadCurrent(plan) {
		if plan != nil && plan.page != nil && plan.page.historyJob.seq == plan.generation {
			plan.page.historyJob.result, plan.page.historyJob.completed = "canceled", false
		}
		return false
	}
	status := "ready"
	count := len(result.lines)
	if result.failure != nil {
		status = "failed"
		count = 0
	}
	e, p := plan.execution, plan.page
	before := a.lifecycleValue(plan.owner, p, plan.repo, "reading")
	after := before
	before.Operation, after.Operation = e.result.CommandID, e.result.CommandID
	after.Phase, after.Revision, after.Path = "body-"+status, plan.revision, plan.path
	body := commandKernelBody{Kind: "blame", Status: status, Revision: plan.revision, Path: plan.path, Count: count}
	fact := commandKernelEffect{Kind: "page.body." + status, Before: commandKernelTarget{Owner: plan.task.kernel.guard.Owner, Lifecycle: &before}, After: commandKernelTarget{Owner: plan.task.kernel.guard.Owner, Lifecycle: &after, Body: &body}}
	err := plan.task.kernel.commit(plan.task.kernel.guard, []commandKernelEffect{fact}, func() UIStateToken {
		if result.failure == nil {
			selected := plan.selected
			selected.Reading = &pageReading{Blame: p.blameViewport()}
			installBlameData(p, result.lines, result.tokens, selected)
		}
		e.lifecycle.state = after
		return a.uiStateToken()
	})
	if err != nil {
		e.fail("publication_failed", fmt.Sprint(err))
		return false
	}
	if result.failure == nil && plan.record {
		a.rememberLoadedReadingPage(p)
	}
	return true
}
