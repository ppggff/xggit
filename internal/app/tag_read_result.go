package app

// Cross-feature coordination. Start and publish a tag read only for the matching page, object
// and task.

import (
	"context"
	"fmt"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/tag"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

type tagRead struct {
	pageRead
	snapshot *savedPage
	target   tag.Target
	record   bool
}

func (a *App) prepareTagRead(p *page, e *cmdexec.Execution) (*tagRead, error) {
	s := a.sessionForPage(p)
	if a.closing || s == nil || p.repo == nil || p.Kind() != pagekind.Tag || !historyread.FixedRevision(p.SourceRevision()) {
		return nil, fmt.Errorf("Tag读取缺少原固定对象页面")
	}
	p.captureTagComponentPose()
	return &tagRead{pageRead: a.newPageRead(s, p, p.primaryReadSlot(), e), target: p.tag.DocumentTarget(p.SourceRevision())}, nil
}

func (a *App) loadTag(p *page, remember ...bool) {
	e := a.commands.active
	if e == nil || e.Kernel == nil || opensTag(e, p) == nil && lifecycleOf(e) == nil && undoOf(e) == nil {
		a.reportError("Tag读取缺少正式执行合同")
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
	plan.resources = a.repositoryTaskResources(e, p.primaryReadSlot(), p.repo)
	a.beginTagRead(plan, a.commands.activeTask)
}

func (a *App) readRestoredTag(origin *pageRestoreRead) {
	if origin == nil || !a.pageRestoreContinuationCurrent(origin) {
		a.reportError("Tag恢复缺少原快照安装合同")
		return
	}
	plan, err := a.prepareTagRead(origin.page, origin.execution)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	plan.resources, plan.snapshot = origin.resources, origin.snapshot
	a.beginTagRead(plan, origin.task)
}

func (a *App) beginTagRead(plan *tagRead, parent *cmdexec.Task) {
	if plan == nil || plan.resources.binding == nil && plan.resources.err == nil || plan.execution == nil && plan.snapshot == nil {
		a.reportError("Tag缺少执行或快照结果合同")
		if plan != nil && plan.execution != nil {
			plan.execution.Fail("missing_tag_contract", a.error)
		}
		return
	}
	plan.start(a, parent, plan.repo.Location(), "load-tags", func(ctx context.Context) (func(), error) {
		content, err := tag.Read(ctx, plan.repo, plan.target)
		return func() { a.publishTagResult(plan, content, err) }, err
	})
}

func (a *App) tagReadCurrent(plan *tagRead) bool {
	p := plan.page
	return plan.current(a) && readtarget.SameRepository(p.repo, plan.repo) && p.Kind() == pagekind.Tag && p.tag.DocumentTarget(p.SourceRevision()) == plan.target
}

func (a *App) publishTagResult(plan *tagRead, content tag.Content, failure error) bool {
	if !a.tagReadCurrent(plan) {
		plan.discard()
		return false
	}
	p := plan.page
	v := pageReadResult{body: bodySummary{Kind: "tag", Status: pages.ReadStatus(failure), Revision: plan.target.Object}, before: tag.ObjectFact.Of(p.tagContent.Object())}
	if failure == nil {
		v.after = tag.ObjectFact.Of(content.Object())
		v.install = func() {
			p.captureTagComponentPose()
			p.tagContent = content
		}
		if e := plan.execution; e != nil && opensTag(e, p) != nil {
			opening := opensTag(e, p)
			v.commandEffects, v.commandGuard = []cmdkernel.Effect{opening.Loaded(content)}, opening.TaskGuard(p.primaryJob.Seq)
		}
	}
	if !plan.publish(a, v) {
		return false
	}
	if failure == nil && plan.record {
		a.rememberTagPage(plan.owner, p)
	}
	return true
}
