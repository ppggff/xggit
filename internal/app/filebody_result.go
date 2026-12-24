package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/detailread"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
)

// fileBodyRead freezes the original execution or an explicit installed-snapshot
// read. Neither result port accepts an arbitrary state-install callback.
type fileBodyRead struct {
	owner                             *session
	page                              *page
	guard                             cmdkernel.Guard
	execution                         *cmdexec.Execution
	task                              *cmdexec.Task
	snapshot                          *savedPage
	resources                         taskResources
	generation                        uint64
	sourceKey                         string
	repo                              *gitread.Repo
	comparison                        gitread.Comparison
	mode, side, limit                 int
	scope, kind, artifactKind, commit string
	snapshotPatch                     string
	file                              gitread.File
}
type fileBodyResult struct {
	body     bodySummary
	content  *fileContent
	artifact []byte
	model    *filereading.Model
	failure  error
}

func (a *App) prepareFileBodyRead(p *page, kind string, f gitread.File, limit int) (*fileBodyRead, error) {
	s := a.sessionForPage(p)
	if p == nil || s == nil || p.repo == nil {
		return nil, fmt.Errorf("正文读取缺少已安装页面")
	}
	if kind != "file" && kind != "artifact" {
		return nil, fmt.Errorf("未知正文读取类型")
	}
	plan := &fileBodyRead{owner: s, page: p, guard: a.historyOwnerGuard(s, p), sourceKey: fileBodyPoseKey(p), repo: p.repo, comparison: p.comparison, mode: p.mode, side: p.side, limit: limit, scope: p.scope, kind: kind, artifactKind: p.artifactKind, commit: p.commit.OID, file: f}
	if p.artifactKind == "comment-snapshot" {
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
		plan.snapshotPatch = anchor.Patch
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
	operation := "load-file"
	if plan.kind == "artifact" {
		operation = "generate-artifact"
	}
	repo, reader := plan.repo, a.fileReader()
	kind, artifactKind, commit, snapshotPatch := plan.kind, plan.artifactKind, plan.commit, plan.snapshotPatch
	req := detailread.FileRequest{Comparison: plan.comparison, Mode: plan.mode, Side: plan.side, Scope: plan.scope, File: plan.file, Limit: plan.limit}
	a.runTask(plan.execution, parent, &plan.page.fileJob, plan.repo.Location(), operation, plan.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		result := fileBodyResult{body: bodySummary{Kind: kind, Revision: req.Comparison.New, Path: req.File.Path, Status: "ready"}}
		if kind == "file" {
			result.content, result.failure = reader.read(ctx, repo, req)
			if result.content != nil {
				result.body.SourceRevision, result.body.SourcePath = result.content.revision, result.content.path
			}
		} else {
			if artifactKind == "comment-snapshot" {
				result.artifact = []byte(snapshotPatch)
			} else if artifactKind == "mail-patch" {
				result.artifact, result.failure = repo.MailPatch(ctx, commit)
			} else {
				result.artifact, result.failure = repo.ComparisonExport(ctx, req.Comparison, artifactKind != "diff")
			}
			if result.failure == nil {
				document := filebodyview.NewDocument(filebodyview.DocumentValues{Source: editor.NewBuffer(string(result.artifact)).String(), SourcePath: "change.diff"}, editor.FilePatch{}, nil)
				result.model, result.failure = filereading.New(document, true)
				result.body.Bytes = len(result.artifact)
			}
		}
		if result.failure != nil {
			result.body.Status = "failed"
			result.body.Bytes = 0
		}
		return func() {
			if plan.execution != nil {
				a.publishCommandFileBody(plan, result)
			} else {
				a.installSnapshotFileBody(plan, result)
			}
		}, result.failure
	})
	plan.generation, plan.task = plan.page.fileJob.Seq, plan.page.fileJob.Command
}
func (a *App) fileBodyReadCurrent(plan *fileBodyRead) bool {
	if plan == nil || a.closing || plan.owner == nil || plan.page == nil || plan.resources.binding == nil || plan.generation == 0 {
		return false
	}
	p := plan.page
	return plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p)) && sameReadComparison(p.repo, plan.repo, plan.comparison, plan.scope) && fileBodyPoseKey(p) == plan.sourceKey && p.fileJob.Seq == plan.generation && a.commands.active == plan.execution && a.commands.activeTask == plan.task && a.taskBinding == plan.resources.binding
}
func (a *App) installFileBodyResult(plan *fileBodyRead, result fileBodyResult) {
	if result.failure != nil {
		return
	}
	p := plan.page
	p.captureBodyComponentPose()
	if plan.kind == "file" {
		setFileIdentity(p, plan.file)
		result.content.install(a, p)
		rememberDetail(p)
		p.settleFile()
	} else {
		p.raw, p.body = result.artifact, result.model
		p.bodyDocumentVersion++
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{}
		restoreReadingPreview(p)
	}
}
func (a *App) publishCommandFileBody(plan *fileBodyRead, result fileBodyResult) bool {
	if !a.fileBodyReadCurrent(plan) || plan.execution == nil || plan.task == nil {
		discardFileBodyRead(plan)
		return false
	}
	if !fileBodyResultMatches(plan, result) {
		plan.page.fileJob.Result, plan.page.fileJob.Completed = "failed", false
		plan.execution.Fail("missing_body_result", "正文结果与原请求合同不匹配")
		return false
	}
	e, p := plan.execution, plan.page
	before := a.lifecycleValue(plan.owner, p, p.repo, "reading")
	after := before
	before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
	after.Phase, after.Revision, after.Path = "body-"+result.body.Status, result.body.Revision, result.body.Path
	fact := cmdkernel.Effect{Kind: "page.body." + result.body.Status, Before: cmdkernel.Target{Owner: plan.task.Kernel.Guard.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: plan.task.Kernel.Guard.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&after), bodyFact.Of(&result.body)}}}
	// The scheduler has already validated this exact task's request fences;
	// fileBodyReadCurrent additionally proves its concrete page/document target.
	err := plan.task.Kernel.Commit(plan.task.Kernel.Guard, []cmdkernel.Effect{fact}, func() cmdkernel.StateToken {
		a.installFileBodyResult(plan, result)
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
func (a *App) installSnapshotFileBody(plan *fileBodyRead, result fileBodyResult) bool {
	if !a.fileBodyReadCurrent(plan) || plan.execution != nil || plan.task != nil || plan.snapshot == nil {
		discardFileBodyRead(plan)
		return false
	}
	if result.failure != nil {
		return false
	}
	if !fileBodyResultMatches(plan, result) {
		plan.page.fileJob.Result, plan.page.fileJob.Completed, plan.page.fileJob.Err = "failed", false, "恢复正文结果与快照不匹配"
		return false
	}
	a.installFileBodyResult(plan, result)
	a.reconcileNavigationPage(plan.page, true)
	return true
}

func discardFileBodyRead(plan *fileBodyRead) {
	if plan != nil && plan.page != nil && plan.page.fileJob.Seq == plan.generation {
		plan.page.fileJob.Result = "canceled"
		plan.page.fileJob.Completed = false
	}
}

func fileBodyResultMatches(plan *fileBodyRead, result fileBodyResult) bool {
	if plan == nil || result.body.Kind != plan.kind || result.body.Revision != plan.comparison.New || result.body.Path != plan.file.Path {
		return false
	}
	if result.failure != nil {
		return result.body.Status == "failed" && result.body.Bytes == 0
	}
	if result.body.Status != "ready" {
		return false
	}
	if plan.kind == "file" {
		v := result.content
		if v == nil {
			return false
		}
		revision, path := fileSource(plan.repo, plan.comparison, plan.file, plan.scope, plan.side)
		return v.revision == revision && v.path == path && (v.repo == plan.repo && v.binding == plan.resources.binding) && result.body.SourceRevision == revision && result.body.SourcePath == path
	}
	return plan.kind == "artifact" && result.model != nil && result.model.HasSource() && result.model.Document().Values().SourcePath == "change.diff" && result.body.Bytes == len(result.artifact)
}
