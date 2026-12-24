package app

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

type tagRead struct {
	owner        *session
	page         *page
	repo         *gitread.Repo
	guard        cmdkernel.Guard
	execution    *cmdexec.Execution
	task         *cmdexec.Task
	resources    taskResources
	snapshot     *savedPage
	generation   uint64
	object, name string
	record       bool
}
type tagReadResult struct {
	info    gitread.TagInfo
	failure error
}

func (a *App) prepareTagRead(p *page, e *cmdexec.Execution) (*tagRead, error) {
	s := a.sessionForPage(p)
	if a.closing || s == nil || p.repo == nil || p.kind != "tag" || !fixedFileRevision(p.sourceRev) {
		return nil, fmt.Errorf("Tag读取缺少原固定对象页面")
	}
	p.captureTagComponentPose()
	return &tagRead{owner: s, page: p, repo: p.repo, guard: a.historyOwnerGuard(s, p), execution: e, object: p.sourceRev, name: p.draft.Text()}, nil
}
func (a *App) loadTag(p *page, remember ...bool) {
	e := a.commands.active
	if e == nil || e.Kernel == nil || (tagOf(e) == nil || tagOf(e).destination != p) && lifecycleOf(e) == nil && undoOf(e) == nil {
		a.error = "Tag读取缺少正式执行合同"
		if e != nil {
			e.Fail("missing_tag_contract", a.error)
		}
		return
	}
	plan, err := a.prepareTagRead(p, e)
	if err != nil {
		e.Fail("missing_tag_contract", err.Error())
		return
	}
	plan.record = len(remember) > 0 && remember[0]
	plan.resources = a.repositoryTaskResources(e, &p.historyJob, p.repo)
	a.beginTagRead(plan, a.commands.activeTask)
}
func (a *App) readRestoredTag(origin *pageRestoreRead) {
	if origin == nil || !a.pageRestoreContinuationCurrent(origin) {
		a.error = "Tag恢复缺少原快照安装合同"
		return
	}
	plan, err := a.prepareTagRead(origin.page, origin.execution)
	if err != nil {
		a.error = err.Error()
		return
	}
	plan.resources, plan.snapshot = origin.resources, origin.snapshot
	a.beginTagRead(plan, origin.task)
}
func (a *App) beginTagRead(plan *tagRead, parent *cmdexec.Task) {
	if plan == nil || plan.resources.binding == nil && plan.resources.err == nil || plan.execution == nil && plan.snapshot == nil {
		a.error = "Tag缺少执行或快照结果合同"
		if plan != nil && plan.execution != nil {
			plan.execution.Fail("missing_tag_contract", a.error)
		}
		return
	}
	a.runTask(plan.execution, parent, &plan.page.historyJob, plan.repo.Location(), "load-tags", plan.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		info, err := plan.repo.TagInfo(ctx, plan.object)
		info.Name = plan.name
		result := tagReadResult{info: info, failure: err}
		return func() {
			if plan.execution == nil {
				a.installSnapshotTagResult(plan, result)
			} else {
				a.publishCommandTagResult(plan, result)
			}
		}, err
	})
	plan.generation, plan.task = plan.page.historyJob.Seq, plan.page.historyJob.Command
}
func (a *App) tagReadCurrent(plan *tagRead) bool {
	if plan == nil || a.closing || plan.owner == nil || plan.page == nil || plan.resources.binding == nil || plan.generation == 0 {
		return false
	}
	p := plan.page
	return plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p)) && sameReadRepository(p.repo, plan.repo) && p.kind == "tag" && p.sourceRev == plan.object && p.draft.Text() == plan.name && p.historyJob.Seq == plan.generation && a.commands.active == plan.execution && a.commands.activeTask == plan.task && a.taskBinding == plan.resources.binding
}
func discardTagRead(plan *tagRead) {
	if plan != nil && plan.page != nil && plan.page.historyJob.Seq == plan.generation {
		plan.page.historyJob.Result, plan.page.historyJob.Completed = "canceled", false
	}
}
func installTagResult(plan *tagRead, result tagReadResult) {
	plan.page.captureTagComponentPose()
	info := result.info
	plan.page.tag = &info
}
func (a *App) publishCommandTagResult(plan *tagRead, result tagReadResult) bool {
	if !a.tagReadCurrent(plan) || plan.execution == nil || plan.task == nil {
		discardTagRead(plan)
		return false
	}
	e, p := plan.execution, plan.page
	if result.failure == nil && tagOf(e) != nil && tagOf(e).destination == p {
		p.captureTagComponentPose()
		if err := a.commitTagLoaded(e, result.info); err != nil {
			e.Fail("publication_failed", err.Error())
			return false
		}
	} else {
		status := "ready"
		if result.failure != nil {
			status = "failed"
		}
		before := a.lifecycleValue(plan.owner, p, p.repo, "reading")
		after := before
		before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
		after.Phase, after.Revision, after.Path = "body-"+status, plan.object, ""
		body := bodySummary{Kind: "tag", Status: status, Revision: plan.object}
		owner := plan.task.Kernel.Guard.Owner
		b := cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&before), objectFact.Of(tagObjectValue(p.tag))}}
		z := cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&after), bodyFact.Of(&body)}}
		if result.failure == nil {
			objectFact.Set(&z, tagObjectValue(&result.info))
		}
		err := plan.task.Kernel.Commit(plan.task.Kernel.Guard, []cmdkernel.Effect{{Kind: "page.body." + status, Before: b, After: z}}, func() cmdkernel.StateToken {
			if result.failure == nil {
				installTagResult(plan, result)
			}
			if lifecycleOf(e) != nil {
				lifecycleOf(e).state = after
			}
			return a.uiStateToken()
		})
		if err != nil {
			e.Fail("publication_failed", err.Error())
			return false
		}
	}
	if result.failure == nil && plan.record {
		a.rememberTagPage(plan.owner, p)
	}
	return true
}
func (a *App) installSnapshotTagResult(plan *tagRead, result tagReadResult) bool {
	if !a.tagReadCurrent(plan) || plan.execution != nil || plan.task != nil || plan.snapshot == nil {
		discardTagRead(plan)
		return false
	}
	if result.failure != nil {
		return false
	}
	installTagResult(plan, result)
	a.reconcileNavigationPage(plan.page, true)
	return true
}
