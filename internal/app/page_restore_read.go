package app

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/blameread"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// This is a runtime read of a saved page, not a saved command or a generic
// callback whose execution context can be cleared by its caller.
type pageRestoreRead struct {
	owner      *session
	page       *page
	snapshot   *savedPage
	guard      commandKernelGuard
	generation uint64
	resources  taskResources
	request    historyread.RestoreRequest
	execution  *uiCommandExecution
	task       *uiCommandTask
	// Set only by the accepted identity installation; retained until this
	// callback starts its concrete content continuation, then the plan expires.
	installedRepo *gitread.Repo
}

func (a *App) snapshotReadResources(location string) taskResources {
	r := taskResources{}
	if ref, ok := a.catalogLookup(location); ok {
		r.sourceID = ref.SourceID
	}
	r.executor, r.err = a.configuredExecutionForLocation(location)
	if r.err != nil {
		return r
	}
	r.binding, r.err = a.newExecutionBinding(r.executor)
	if r.err == nil {
		r.executor = r.binding.Executor()
	}
	return r
}

// Rebuild only the active installed snapshot during lifecycle maintenance.
// Renderers and projections cannot start restore reads.
func (a *App) maintainPageRestores() {
	s := a.current()
	if s != nil && s.unavailable == nil && s.current() != nil && s.current().restore != nil {
		a.readRestoredPage(s, s.current())
	}
}

// Direct snapshot installation has already retained the page's saved values.
// Its content rebuild is an independent read, even inside a workspace command.
func (a *App) readRestoredPage(s *session, p *page) {
	if a.closing || p == nil || p.restore == nil {
		return
	}
	if err := a.beginPageRestore(nil, nil, s, p, a.snapshotReadResources(p.restore.Path)); err != nil {
		a.error = err.Error()
	}
}

func (a *App) restoreCommandPage(e *uiCommandExecution, parent *uiCommandTask, s *session, p *page) {
	if e == nil || e.kernel == nil || e.lifecycle == nil && e.undo == nil {
		a.error = "恢复读取缺少原执行合同"
		if e != nil && e.kernel != nil {
			e.fail("missing_restore_contract", a.error)
		}
		return
	}
	if !a.taskOwnerAllowed(e, parent) || a.closing {
		return
	}
	if s == nil || p == nil || p.restore == nil {
		e.fail("missing_restore_contract", "缺少恢复页面快照")
		return
	}
	resources := taskResources{}
	if e.undo != nil && e.undo.binding != nil {
		resources.binding, resources.sourceID = e.undo.binding, e.undo.guard.Owner.SourceID
	} else if e.lifecycle != nil && e.lifecycle.binding != nil {
		resources.binding = e.lifecycle.binding
		if ref, ok := a.catalogLookup(p.restore.Path); ok {
			resources.sourceID = ref.SourceID
		}
	} else {
		resources = a.snapshotReadResources(p.restore.Path)
		if resources.err == nil && e.lifecycle != nil {
			e.lifecycle.binding = resources.binding
		}
	}
	if resources.binding != nil {
		resources.executor = resources.binding.Executor()
	}
	if err := a.beginPageRestore(e, parent, s, p, resources); err != nil {
		e.fail("restore_failed", err.Error())
	}
}

func (a *App) beginPageRestore(e *uiCommandExecution, parent *uiCommandTask, s *session, p *page, resources taskResources) error {
	if s == nil || s.repo == nil || p == nil || p.restore == nil {
		return fmt.Errorf("缺少恢复页面快照")
	}
	saved, err := cloneCatalogPageReading(*p.restore)
	if err != nil {
		return fmt.Errorf("恢复页面快照无效：%w", err)
	}
	if !p.inputsRestored {
		applyPageInputs(p, saved)
	}
	if saved.Kind == "commit" && saved.Commit != "" {
		saved.Kind = "revision"
		saved.Query = gitread.Query{Tips: []string{saved.Commit}, Limit: 200}
		saved.Notice = "此页显示目标提交及其祖先；原历史筛选条件已保留。"
		p.kind = saved.Kind
	}
	p.restoreIdentity = &saved
	p.restore = nil
	request := historyread.RestoreRequest{Location: saved.Path, Common: s.repo.Identity(), Kind: saved.Kind, Commit: saved.Commit, Revision: saved.SourceRev, Path: saved.CurrentPath}
	if _, live := saved.target().headScopedTarget(); live {
		request.Commit = "" // The previously displayed HEAD need not still exist.
	}
	plan := &pageRestoreRead{owner: s, page: p, snapshot: &saved, guard: a.historyOwnerGuard(s, p), resources: resources, execution: e, request: request}
	a.runTask(e, parent, &p.historyJob, saved.Path, "restore-page", resources, discardCanceledRead, func(ctx context.Context) (func(), error) {
		result, err := historyread.Restore(ctx, request)
		if err != nil {
			return nil, err
		}
		var tokens [][]editor.Token
		if request.Kind == "blame" {
			tokens = blameread.Tokens(request.Path, result.Blame)
		}
		return func() {
			accepted := false
			if plan.execution == nil {
				accepted = a.publishSnapshotPageRead(plan, result, tokens)
			} else {
				accepted = a.publishCommandPageRestore(plan, result, tokens)
			}
			if accepted {
				a.continueRestoredPageRead(plan)
			}
		}, nil
	})
	plan.generation, plan.task = p.historyJob.seq, p.historyJob.command
	return nil
}

func (a *App) pageRestoreReadCurrent(plan *pageRestoreRead) bool {
	return a.pageRestoreContextCurrent(plan) && plan.page.restoreIdentity == plan.snapshot
}

func (a *App) pageRestoreContextCurrent(plan *pageRestoreRead) bool {
	if plan == nil || plan.owner == nil || plan.page == nil || plan.snapshot == nil || plan.resources.binding == nil || plan.generation == 0 || a.closing {
		return false
	}
	p := plan.page
	return p.historyJob.seq == plan.generation && plan.guard.matches(a.liveOpenPageGuard(plan.owner, p)) && a.commands.active == plan.execution && a.commands.activeTask == plan.task && a.taskBinding == plan.resources.binding
}

func (a *App) pageRestoreContinuationCurrent(plan *pageRestoreRead) bool {
	if !a.pageRestoreContextCurrent(plan) || plan.installedRepo == nil {
		return false
	}
	p, saved := plan.page, plan.snapshot
	return p.restoreIdentity == nil && sameReadComparison(p.repo, plan.installedRepo, saved.Comparison, saved.Scope) && p.kind == saved.Kind && p.comparison == saved.Comparison && p.currentPath == saved.CurrentPath && p.sourceRev == saved.SourceRev && p.mode == saved.Mode && p.side == saved.Side && p.scope == saved.Scope && p.artifactKind == saved.ArtifactKind
}

func pageRestoreResultMatches(plan *pageRestoreRead, result historyread.RestoreResult) bool {
	return plan != nil && result.Repo != nil && result.Request == plan.request && result.Repo.Identity() == plan.request.Common && (plan.request.Commit == "" || result.Commit.OID == plan.request.Commit)
}

func discardPageRestoreRead(plan *pageRestoreRead) {
	if plan != nil && plan.page != nil && plan.page.historyJob.seq == plan.generation {
		plan.page.historyJob.result, plan.page.historyJob.completed = "canceled", false
	}
}

func (a *App) installRestoredPageRead(plan *pageRestoreRead, result historyread.RestoreResult, tokens [][]editor.Token) {
	p, v := plan.page, plan.snapshot
	p.restoreIdentity = nil
	p.repo = result.Repo
	plan.installedRepo = result.Repo
	applyRestoredPageInputs(p, *v)
	p.commit, p.stashParts = result.Commit, result.StashParts
	if v.Kind == "blame" {
		installBlameData(p, result.Blame, tokens, *v)
	}
	// A validated identity result may move the page to a linked worktree.
	// Advance only this consumed read plan, never the execution/task kernel.
	plan.guard = a.historyOwnerGuard(plan.owner, p)
}

// A concrete page-reading publication has no permission to create a user root,
// a recent visit, or to install an arbitrary caller-provided state callback.
func (a *App) publishSnapshotPageRead(plan *pageRestoreRead, result historyread.RestoreResult, tokens [][]editor.Token) bool {
	if plan == nil || plan.execution != nil || plan.task != nil || !a.pageRestoreReadCurrent(plan) {
		discardPageRestoreRead(plan)
		return false
	}
	if !pageRestoreResultMatches(plan, result) {
		plan.page.historyJob.result, plan.page.historyJob.completed = "failed", false
		plan.page.historyJob.err = "恢复读取结果与请求不匹配"
		return false
	}
	a.installRestoredPageRead(plan, result, tokens)
	if !hasHistory(plan.page) {
		a.reconcileNavigationPage(plan.page, true)
	}
	return true
}

func (a *App) publishCommandPageRestore(plan *pageRestoreRead, result historyread.RestoreResult, tokens [][]editor.Token) bool {
	if plan == nil || plan.execution == nil || plan.task == nil || !a.pageRestoreReadCurrent(plan) {
		discardPageRestoreRead(plan)
		return false
	}
	if !pageRestoreResultMatches(plan, result) {
		plan.page.historyJob.result, plan.page.historyJob.completed = "failed", false
		plan.execution.fail("invalid_restore_result", "恢复读取结果与请求不匹配")
		return false
	}
	e, p, s := plan.execution, plan.page, plan.owner
	before := a.lifecycleValue(s, p, p.repo, "restoring")
	after := a.lifecycleValue(s, p, result.Repo, "restored")
	before.Operation, after.Operation = e.result.CommandID, e.result.CommandID
	guard := a.typedTaskGuard(e, &p.historyJob, plan.generation)
	b, z := commandKernelTarget{Owner: guard.Owner, Lifecycle: &before}, commandKernelTarget{Owner: guard.Owner, Lifecycle: &after}
	if plan.snapshot.Kind == "blame" {
		z.Body = &commandKernelBody{Kind: "blame", Status: "ready", Revision: plan.snapshot.SourceRev, Path: plan.snapshot.CurrentPath, Count: len(result.Blame)}
	}
	err := plan.task.kernel.commit(guard, []commandKernelEffect{{Kind: "page.restored", Before: b, After: z}}, func() UIStateToken {
		a.installRestoredPageRead(plan, result, tokens)
		if e.lifecycle != nil {
			e.lifecycle.state = after
		}
		return a.uiStateToken()
	})
	if err != nil {
		e.fail("publication_failed", err.Error())
		return false
	}
	return true
}

func (a *App) continueRestoredPageRead(plan *pageRestoreRead) {
	if !a.pageRestoreContinuationCurrent(plan) {
		discardPageRestoreRead(plan)
		return
	}
	defer func() { plan.installedRepo = nil }()
	p, v := plan.page, plan.snapshot
	switch v.Kind {
	case "todo":
		// Repository identity is validated; collaboration data is already local.
		return
	case "history", "file", "revision":
		a.readRestoredHistory(plan)
	case "tag":
		a.readRestoredTag(plan)
	case "blame":
	case "artifact":
		a.prepareArtifactName(p)
		if plan.execution == nil {
			a.readSnapshotFileBody(plan, "artifact", gitread.File{})
		} else {
			a.loadArtifact(p)
		}
	case "search":
		if !restoreCodeSearch(*v) {
			p.matches = nil
			p.matchRow = -1
			p.matchSelected.Clear()
			return
		}
		a.readRestoredSearch(plan)
	default:
		if v.Kind == "compare" && p.readingTarget.standaloneWorktreeFile(v.CurrentPath) {
			p.files = []gitread.File{{Path: v.CurrentPath}}
			p.buildTree()
			if plan.execution == nil {
				a.readSnapshotFileBody(plan, "file", p.files[0])
			} else {
				a.loadFile(p, p.files[0])
			}
		} else {
			a.readRestoredDetail(plan)
		}
	}
}
