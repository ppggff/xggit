package app

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

type tagRead struct {
	pageRead
	snapshot     *savedPage
	object, name string
	record       bool
}
type tagReadResult struct {
	info    gitread.TagInfo
	failure error
}

func (a *App) prepareTagRead(p *page, e *cmdexec.Execution) (*tagRead, error) {
	s := a.sessionForPage(p)
	if a.closing || s == nil || p.repo == nil || p.kind != pagekind.Tag || !fixedFileRevision(p.sourceRev) {
		return nil, fmt.Errorf("Tag读取缺少原固定对象页面")
	}
	p.captureTagComponentPose()
	return &tagRead{pageRead: a.newPageRead(s, p, &p.primaryJob, e), object: p.sourceRev, name: p.tagName}, nil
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
	plan.resources = a.repositoryTaskResources(e, &p.primaryJob, p.repo)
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
	plan.start(a, parent, plan.repo.Location(), "load-tags", func(ctx context.Context) (func(), error) {
		info, err := plan.repo.TagInfo(ctx, plan.object)
		info.Name = plan.name
		return func() { a.publishTagResult(plan, tagReadResult{info: info, failure: err}) }, err
	})
}
func (a *App) tagReadCurrent(plan *tagRead) bool {
	p := plan.page
	return plan.current(a) && sameReadRepository(p.repo, plan.repo) && p.kind == pagekind.Tag && p.sourceRev == plan.object && p.tagName == plan.name
}
func (a *App) publishTagResult(plan *tagRead, result tagReadResult) bool {
	if !a.tagReadCurrent(plan) {
		plan.discard()
		return false
	}
	e, p := plan.execution, plan.page
	if result.failure == nil && e != nil && tagOf(e) != nil && tagOf(e).destination == p {
		p.captureTagComponentPose()
		if err := a.commitTagLoaded(e, result.info); err != nil {
			e.Fail("publication_failed", err.Error())
			return false
		}
	} else {
		v := pageReadResult{body: bodySummary{Kind: "tag", Status: pageReadStatus(result.failure), Revision: plan.object}, before: tagObjectValue(p.tag)}
		if result.failure == nil {
			v.after = tagObjectValue(&result.info)
			v.install = func() {
				p.captureTagComponentPose()
				p.tag = &result.info
			}
		}
		if !plan.publish(a, v) {
			return false
		}
	}
	if result.failure == nil && plan.record {
		a.rememberTagPage(plan.owner, p)
	}
	return true
}
