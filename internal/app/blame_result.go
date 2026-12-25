package app

import (
	"context"
	"xggit/internal/blameread"
	"xggit/internal/blamestate"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// blameRead is one read of a Blame page, whether it opens, refreshes or
// restores it. An execution owns every read except that of a saved page, which
// may also be rebuilt without one.
type blameRead struct {
	pageRead
	common string
	next   blamestate.Target
	record bool
}
type blameReadResult struct {
	repo    *gitread.Repo
	content blamestate.Content
	failure error
}

func (a *App) loadBlame(p *page) {
	e := a.commands.active
	s := a.sessionForPage(p)
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil || s == nil || p.repo == nil || p.kind != pagekind.Blame {
		a.error = "Blame读取缺少正式执行合同"
		if e != nil {
			e.Fail("missing_blame_contract", a.error)
		}
		return
	}
	p.captureBlameComponentPose()
	next := blamestate.Target{Location: p.repo.Location(), Revision: p.sourceRev, Path: p.currentPath, Line: p.blame.SelectedLine(), Row: p.blame.Row()}
	a.beginBlameRead(e, a.commands.activeTask, s, p, next, a.repositoryTaskResources(e, &p.primaryJob, p.repo))
}

func (a *App) beginBlameRead(e *cmdexec.Execution, parent *cmdexec.Task, s *session, p *page, next blamestate.Target, resources taskResources) {
	plan := &blameRead{pageRead: a.newPageRead(s, p, &p.primaryJob, e), common: s.repo.Identity(), next: next, record: p.recordReadingVisit}
	plan.resources = resources
	p.recordReadingVisit = false
	operation := "load-blame"
	if next.Unverified {
		operation = "restore-page"
	}
	if !plan.start(a, parent, next.Location, operation, func(ctx context.Context) (func(), error) {
		result := readBlame(ctx, plan)
		return func() { a.publishBlameResult(plan, result) }, result.failure
	}) {
		return
	}
	p.blame.Begin(next, plan.generation)
	if !p.primaryJob.Busy {
		p.blame.Drop(plan.generation)
		return
	}
	p.primaryJob.OnResult = func(err error) {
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
	p := plan.page
	return plan.current(a) && (plan.execution != nil || plan.next.Unverified) && p.kind == pagekind.Blame && readtarget.SameRepository(p.repo, plan.repo) && p.sourceRev == plan.next.Revision && p.currentPath == plan.next.Path
}

func (a *App) publishBlameResult(plan *blameRead, result blameReadResult) bool {
	p, restoring := plan.page, plan.next.Unverified
	if result.failure != nil && restoring {
		return false // The page has shown nothing, so there is no body to report on.
	}
	// A failed read has already left the slot; its receipt still belongs to it.
	current := a.blameReadCurrent(plan) && (result.failure != nil || p.blame.Reading(plan.generation))
	if !current || restoring && (result.repo == nil || result.repo.Identity() != plan.common) {
		if plan.discard() {
			if current {
				plan.slot.Result, plan.slot.Err = "failed", "恢复读取结果与请求不匹配"
				if plan.execution != nil {
					plan.execution.Fail("invalid_restore_result", plan.slot.Err)
				}
			}
			p.blame.Drop(plan.generation)
		}
		return false
	}
	v := pageReadResult{from: plan.repo, body: bodySummary{Kind: "blame", Status: pageReadStatus(result.failure), Revision: plan.next.Revision, Path: plan.next.Path}}
	if result.failure == nil {
		v.body.Count = len(result.content.Lines)
		v.install = func() { p.showBlame(plan.next, result.content) }
	}
	if restoring {
		v.from, v.restored = p.repo, result.repo
		v.install = func() {
			p.pageState = p.withRepo(result.repo)
			p.showBlame(plan.next, result.content)
		}
	}
	if !plan.publish(a, v) {
		p.blame.Drop(plan.generation)
		return false
	}
	if result.failure == nil && plan.record && plan.execution != nil {
		a.rememberLoadedReadingPage(p)
	}
	return true
}
