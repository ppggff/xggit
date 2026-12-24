package app

import (
	"context"
	"fmt"
	"xggit/internal/blameread"
	"xggit/internal/blamestate"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// blameRead is one read of a Blame page, whether it opens, refreshes or
// restores it. An execution owns every read except that of a saved page, which
// may also be rebuilt without one.
type blameRead struct {
	owner      *session
	page       *page
	repo       *gitread.Repo
	common     string
	guard      cmdkernel.Guard
	execution  *cmdexec.Execution
	task       *cmdexec.Task
	resources  taskResources
	generation uint64
	next       blamestate.Target
	record     bool
}
type blameReadResult struct {
	repo    *gitread.Repo
	content blamestate.Content
	failure error
}

func (a *App) loadBlame(p *page) {
	e := a.commands.active
	s := a.sessionForPage(p)
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil || s == nil || p.repo == nil || p.kind != "blame" {
		a.error = "Blame读取缺少正式执行合同"
		if e != nil {
			e.Fail("missing_blame_contract", a.error)
		}
		return
	}
	p.captureBlameComponentPose()
	next := blamestate.Target{Location: p.repo.Location(), Revision: p.sourceRev, Path: p.currentPath, Line: p.blame.SelectedLine(), Row: p.blame.Row()}
	a.beginBlameRead(e, a.commands.activeTask, s, p, next, a.repositoryTaskResources(e, &p.historyJob, p.repo))
}

func (a *App) beginBlameRead(e *cmdexec.Execution, parent *cmdexec.Task, s *session, p *page, next blamestate.Target, resources taskResources) {
	plan := &blameRead{owner: s, page: p, repo: p.repo, common: s.repo.Identity(), guard: a.historyOwnerGuard(s, p), execution: e, resources: resources, next: next, record: p.recordReadingVisit}
	p.recordReadingVisit = false
	operation := "load-blame"
	if next.Unverified {
		operation = "restore-page"
	}
	previous := p.historyJob.Seq
	a.runTask(e, parent, &p.historyJob, next.Location, operation, resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		result := readBlame(ctx, plan)
		return func() { a.publishBlameResult(plan, result) }, result.failure
	})
	if p.historyJob.Seq == previous {
		return // Not admitted: another read may still own the job.
	}
	plan.generation, plan.task = p.historyJob.Seq, p.historyJob.Command
	p.blame.Begin(next, plan.generation)
	if !p.historyJob.Busy {
		p.blame.Drop(plan.generation)
		return
	}
	p.historyJob.OnResult = func(err error) {
		if err != nil {
			p.blame.Drop(plan.generation)
		}
	}
}

func readBlame(ctx context.Context, plan *blameRead) blameReadResult {
	next, result := plan.next, blameReadResult{repo: plan.repo}
	if next.Unverified {
		var restored historyread.RestoreResult
		restored, result.failure = historyread.Restore(ctx, historyread.RestoreRequest{Location: next.Location, Common: plan.common, Kind: "blame", Revision: next.Revision, Path: next.Path})
		result.repo, result.content.Lines = restored.Repo, restored.Blame
	} else {
		result.content.Lines, result.failure = plan.repo.Blame(ctx, next.Revision, next.Path)
	}
	if result.failure == nil {
		result.content.Tokens = blameread.Tokens(next.Path, result.content.Lines)
	}
	return result
}

func (a *App) blameReadCurrent(plan *blameRead) bool {
	if plan == nil || a.closing || plan.owner == nil || plan.page == nil || plan.resources.binding == nil || plan.generation == 0 || (plan.execution == nil) != (plan.task == nil) || plan.execution == nil && !plan.next.Unverified {
		return false
	}
	p := plan.page
	return plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p)) && p.kind == "blame" && sameReadRepository(p.repo, plan.repo) && p.sourceRev == plan.next.Revision && p.currentPath == plan.next.Path && p.historyJob.Seq == plan.generation && a.commands.active == plan.execution && a.commands.activeTask == plan.task && a.taskBinding == plan.resources.binding
}

func (a *App) publishBlameResult(plan *blameRead, result blameReadResult) bool {
	if result.failure != nil && plan.next.Unverified {
		return false // The page has shown nothing, so there is no body to report on.
	}
	// A failed read has already left the slot; its receipt still belongs to it.
	current := a.blameReadCurrent(plan) && (result.failure != nil || plan.page.blame.Reading(plan.generation))
	if !current || plan.next.Unverified && (result.repo == nil || result.repo.Identity() != plan.common) {
		if p := plan.page; p.historyJob.Seq == plan.generation {
			p.historyJob.Result, p.historyJob.Completed = "canceled", false
			if current {
				p.historyJob.Result, p.historyJob.Err = "failed", "恢复读取结果与请求不匹配"
				if plan.execution != nil {
					plan.execution.Fail("invalid_restore_result", p.historyJob.Err)
				}
			}
			p.blame.Drop(plan.generation)
		}
		return false
	}
	install := func() {
		if result.failure == nil {
			if plan.next.Unverified {
				plan.page.repo = result.repo
			}
			plan.page.showBlame(plan.next, result.content)
		}
	}
	if plan.execution == nil {
		install()
		a.reconcileNavigationPage(plan.page, true)
		return true
	}
	e, p := plan.execution, plan.page
	kind, before, after, body := a.blameReadFact(plan, result)
	before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
	fact := cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Owner: plan.task.Kernel.Guard.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: plan.task.Kernel.Guard.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&after), bodyFact.Of(&body)}}}
	err := plan.task.Kernel.Commit(plan.task.Kernel.Guard, []cmdkernel.Effect{fact}, func() cmdkernel.StateToken {
		install()
		if lifecycleOf(e) != nil {
			lifecycleOf(e).state = after
		}
		return a.uiStateToken()
	})
	if err != nil {
		p.blame.Drop(plan.generation)
		e.Fail("publication_failed", fmt.Sprint(err))
		return false
	}
	if result.failure == nil && plan.record {
		a.rememberLoadedReadingPage(p)
	}
	return true
}

// Receipts keep telling a restored page from a page body that was read.
func (a *App) blameReadFact(plan *blameRead, result blameReadResult) (string, lifecycleSummary, lifecycleSummary, bodySummary) {
	body := bodySummary{Kind: "blame", Status: "ready", Revision: plan.next.Revision, Path: plan.next.Path, Count: len(result.content.Lines)}
	if plan.next.Unverified {
		return "page.restored", a.lifecycleValue(plan.owner, plan.page, plan.page.repo, "restoring"), a.lifecycleValue(plan.owner, plan.page, result.repo, "restored"), body
	}
	if result.failure != nil {
		body.Status, body.Count = "failed", 0
	}
	before := a.lifecycleValue(plan.owner, plan.page, plan.repo, "reading")
	after := before
	after.Phase, after.Revision, after.Path = "body-"+body.Status, plan.next.Revision, plan.next.Path
	return "page.body." + body.Status, before, after, body
}
