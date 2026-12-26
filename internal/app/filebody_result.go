package app

import (
	"context"
	"fmt"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/detailread"
	"xggit/internal/feature/body"
	"xggit/internal/filebodyview"

	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// fileBodyRead freezes the original execution or an explicit installed-snapshot
// read. Neither result port accepts an arbitrary state-install callback.
type fileBodyRead struct {
	pageRead
	snapshot  *savedPage
	sourceKey string
	input     body.Read
}

func (a *App) prepareFileBodyRead(p *page, kind string, f gitread.File, limit int) (*fileBodyRead, error) {
	s := a.sessionForPage(p)
	if p == nil || s == nil || p.repo == nil {
		return nil, fmt.Errorf("正文读取缺少已安装页面")
	}
	if kind != "file" && kind != "artifact" {
		return nil, fmt.Errorf("未知正文读取类型")
	}
	plan := &fileBodyRead{pageRead: a.newPageRead(s, p, &p.fileJob, nil), sourceKey: fileBodyPoseKey(p),
		input: body.Read{Kind: kind, ArtifactKind: p.fileBody.ArtifactKind(), Commit: p.commit.OID, FileRequest: detailread.FileRequest{
			Comparison: p.Comparison, Mode: p.mode, Side: p.Side, Limit: limit, Scope: p.Scope, File: f}}}
	if p.fileBody.ArtifactKind() == "comment-snapshot" {
		state := a.collaboration.snapshot()
		th, ok := state.Threads[strings.TrimPrefix(p.collaboration.Thread, "thread:")]
		anchor := th.Anchor
		space := th.Space
		if !ok {
			t, found := state.Todos[p.collaboration.Thread]
			ok = found
			anchor = t.Anchor
			space = t.Space
		}
		if !ok || space != a.collaborationSpace(s) || anchor.Snapshot == "" {
			return nil, fmt.Errorf("评论快照不可用")
		}
		plan.input.SnapshotPatch = anchor.Patch
	}
	return plan, nil
}
func (a *App) readCommandFileBody(p *page, kind string, f gitread.File, limit int) {
	e, parent := a.commands.active, a.commands.activeTask
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil && undoOf(e) == nil {
		a.error = "正文读取缺少正式执行合同"
		if e != nil && e.Kernel != nil {
			e.Fail("missing_body_contract", a.error)
		}
		return
	}
	plan, err := a.prepareFileBodyRead(p, kind, f, limit)
	if err != nil {
		e.Fail("missing_body_contract", err.Error())
		return
	}
	plan.execution = e
	plan.resources = a.repositoryTaskResources(e, &p.fileJob, p.repo)
	a.beginFileBodyRead(plan, parent)
}
func (a *App) readSnapshotFileBody(origin *pageRestoreRead, kind string, f gitread.File) {
	if origin == nil || origin.execution != nil || origin.task != nil || !a.pageRestoreContinuationCurrent(origin) {
		a.error = "正文恢复缺少原快照读取合同"
		return
	}
	plan, err := a.prepareFileBodyRead(origin.page, kind, f, gitread.MaxBlob)
	if err != nil {
		a.error = err.Error()
		return
	}
	plan.snapshot, plan.resources = origin.snapshot, origin.resources
	a.beginFileBodyRead(plan, nil)
}
func (a *App) beginFileBodyRead(plan *fileBodyRead, parent *cmdexec.Task) {
	if plan == nil || plan.execution == nil && plan.snapshot == nil {
		a.error = "正文读取缺少发布合同"
		return
	}
	repo, reader, input := plan.repo, a.fileReader(), plan.input
	plan.start(a, parent, repo.Location(), input.Operation(), func(ctx context.Context) (func(), error) {
		result := input.Load(ctx, repo, reader)
		return func() { a.publishFileBody(plan, result) }, result.Failure
	})
}
func (a *App) fileBodyReadCurrent(plan *fileBodyRead) bool {
	p := plan.page
	return plan.current(a) && readtarget.SameComparison(p.repo, plan.repo, plan.input.Comparison, plan.input.Scope) && fileBodyPoseKey(p) == plan.sourceKey
}
func (a *App) installFileBodyResult(plan *fileBodyRead, result body.Result) {
	p := plan.page
	p.captureBodyComponentPose()
	if plan.input.Kind == "file" {
		setFileIdentity(p, plan.input.File)
		a.installFileContent(p, result.Content)
		rememberDetail(p)
		p.settleFile()
	} else {
		p.fileBody = p.fileBody.WithRaw(result.Artifact).WithModel(result.Model)
		p.bodyDocumentVersion++
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{}
		restoreReadingPreview(p)
	}
}
func (a *App) publishFileBody(plan *fileBodyRead, result body.Result) bool {
	if !a.fileBodyReadCurrent(plan) {
		plan.discard()
		return false
	}
	if (plan.execution != nil || result.Failure == nil) && !plan.input.Matches(plan.repo, plan.resources.binding, result) {
		plan.slot.Result, plan.slot.Completed = "failed", false
		if plan.execution != nil {
			plan.execution.Fail("missing_body_result", "正文结果与原请求合同不匹配")
		} else {
			plan.slot.Err = "恢复正文结果与快照不匹配"
		}
		return false
	}
	return plan.publish(a, pageReadResult{body: result.Body, install: func() { a.installFileBodyResult(plan, result) }})
}
