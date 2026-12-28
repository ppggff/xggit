package app

// Cross-feature coordination. Check the repository, file and task before publishing lines
// into the blame page.

import (
	"context"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/pages"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// blameRead is one read of a Blame page, whether it opens, refreshes or
// restores it. An execution owns every read except that of a saved page, which
// may also be rebuilt without one.
type blameRead struct {
	pageRead
	common string
	next   blame.Target
	record bool
}
type blameReadResult struct {
	repo    *gitread.Repo
	content blame.Content
	failure error
}

func (a *App) loadBlame(p *page) {
	e := a.commands.active
	s := a.sessionForPage(p)
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil || s == nil || p.repo == nil || p.Kind() != pagekind.Blame {
		a.reportError("Blame读取缺少正式执行合同")
		if e != nil {
			e.Fail("missing_blame_contract", a.error)
		}
		return
	}
	p.captureBlameComponentPose()
	next := p.blame.Selection().Of(blame.Target{Location: p.repo.Location(), Revision: p.SourceRevision(), Path: p.CurrentPath()})
	a.beginBlameRead(e, a.commands.activeTask, s, p, next, a.repositoryTaskResources(e, p.primaryReadSlot(), p.repo))
}

func (a *App) beginBlameRead(e *cmdexec.Execution, parent *cmdexec.Task, s *session, p *page, next blame.Target, resources taskResources) {
	plan := &blameRead{pageRead: a.newPageRead(s, p, p.primaryReadSlot(), e), common: s.repo.Identity(), next: next, record: p.takeReadingVisit()}
	plan.resources = resources
	operation := "load-blame"
	if next.Unverified {
		operation = "restore-page"
	}
	if !plan.start(a, parent, next.Location, operation, func(ctx context.Context) (func(), error) {
		var result blameReadResult
		result.repo, result.content, result.failure = blame.Read(ctx, plan.repo, plan.common, plan.next)
		return func() { a.publishBlameResult(plan, result) }, result.failure
	}) {
		return
	}
	p.blame = p.blame.WithRead(next, plan.generation)
	if !p.primaryJob.Busy {
		p.blame = p.blame.WithoutRead(plan.generation)
		return
	}
	p.observePrimaryRead(func(err error) {
		if err != nil {
			p.blame = p.blame.WithoutRead(plan.generation)
		}
	})
}

func (a *App) blameReadCurrent(plan *blameRead) bool {
	p := plan.page
	return plan.current(a) && (plan.execution != nil || plan.next.Unverified) && p.Kind() == pagekind.Blame && readtarget.SameRepository(p.repo, plan.repo) && p.SourceRevision() == plan.next.Revision && p.CurrentPath() == plan.next.Path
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
				plan.slot.SetOutcome("failed", plan.slot.Completed, "恢复读取结果与请求不匹配")
				if plan.execution != nil {
					plan.execution.Fail("invalid_restore_result", plan.slot.Err)
				}
			}
			p.blame = p.blame.WithoutRead(plan.generation)
		}
		return false
	}
	v := pageReadResult{from: plan.repo, body: bodySummary{Kind: "blame", Status: pages.ReadStatus(result.failure), Revision: plan.next.Revision, Path: plan.next.Path}}
	if result.failure == nil {
		v.body.Count = result.content.Len()
		v.install = func() { p.showBlame(plan.next, result.content) }
	}
	if restoring {
		v.from, v.restored = p.repo, result.repo
		v.install = func() {
			p.bindPageRepository(result.repo)
			p.showBlame(plan.next, result.content)
		}
	}
	if !plan.publish(a, v) {
		p.blame = p.blame.WithoutRead(plan.generation)
		return false
	}
	if result.failure == nil && plan.record && plan.execution != nil {
		a.rememberLoadedReadingPage(p)
	}
	return true
}
