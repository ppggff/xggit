// Cross-feature coordination. Validate the repository and dispatch its original page reader.
package app

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// This is a runtime read of a saved page, not a saved command or a generic
// callback whose execution context can be cleared by its caller.
type pageRestoreRead struct {
	owner      *session
	page       *page
	snapshot   *savedPage
	guard      cmdkernel.Guard
	generation uint64
	resources  taskResources
	request    historyread.RestoreRequest
	execution  *cmdexec.Execution
	task       *cmdexec.Task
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
	if s != nil && !s.unavailable.Present() && s.current() != nil && s.current().restoreParked() {
		a.readRestoredPage(s, s.current())
	}
}

// Direct snapshot installation has already retained the page's saved values.
// Its content rebuild is an independent read, even inside a workspace command.
func (a *App) readRestoredPage(s *session, p *page) {
	if a.closing || p == nil || !p.restoreParked() {
		return
	}
	if err := a.beginPageRestore(nil, nil, s, p, a.snapshotReadResources(p.restoreLocation())); err != nil {
		a.error = err.Error()
	}
}

func (a *App) restoreCommandPage(e *cmdexec.Execution, parent *cmdexec.Task, s *session, p *page) {
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil && undoOf(e) == nil {
		a.error = "恢复读取缺少原执行合同"
		if e != nil && e.Kernel != nil {
			e.Fail("missing_restore_contract", a.error)
		}
		return
	}
	if !a.taskOwnerAllowed(e, parent) || a.closing {
		return
	}
	if s == nil || p == nil || !p.restorePending() {
		e.Fail("missing_restore_contract", "缺少恢复页面快照")
		return
	}
	resources := taskResources{}
	if undoOf(e) != nil && undoOf(e).binding != nil {
		resources.binding, resources.sourceID = undoOf(e).binding, undoOf(e).guard.Owner.SourceID
	} else if lifecycleOf(e) != nil && lifecycleOf(e).binding != nil {
		resources.binding = lifecycleOf(e).binding
		if ref, ok := a.catalogLookup(p.restoreLocation()); ok {
			resources.sourceID = ref.SourceID
		}
	} else {
		resources = a.snapshotReadResources(p.restoreLocation())
		if resources.err == nil && lifecycleOf(e) != nil {
			lifecycleOf(e).binding = resources.binding
		}
	}
	if resources.binding != nil {
		resources.executor = resources.binding.Executor()
	}
	if err := a.beginPageRestore(e, parent, s, p, resources); err != nil {
		e.Fail("restore_failed", err.Error())
	}
}

func (a *App) beginPageRestore(e *cmdexec.Execution, parent *cmdexec.Task, s *session, p *page, resources taskResources) error {
	if s == nil || s.repo == nil || p == nil {
		return fmt.Errorf("缺少恢复页面快照")
	}
	if next, waiting := p.blame.Restoring(); waiting {
		a.beginBlameRead(e, parent, s, p, next, resources)
		return nil
	}
	if !p.primary.next.unverified {
		return fmt.Errorf("缺少恢复页面快照")
	}
	saved, err := cloneCatalogPageReading(*p.primary.next.saved)
	if err != nil {
		return fmt.Errorf("恢复页面快照无效：%w", err)
	}
	if !p.inputsRestored {
		applyPageInputs(p, saved)
	}
	if saved.Kind == pagekind.Commit && saved.Commit != "" {
		saved.Kind = pagekind.Revision
		saved.Query = gitread.Query{Tips: []string{saved.Commit}, Limit: 200}
		saved.Notice = "此页显示目标提交及其祖先；原历史筛选条件已保留。"
		p.pageState = p.withKind(saved.Kind)
	}
	request := historyread.RestoreRequest{Location: saved.Path, Common: s.repo.Identity(), Kind: string(saved.Kind), Commit: saved.Commit, Revision: saved.SourceRev, Path: saved.CurrentPath}
	if _, live := saved.target().HeadScopedTarget(); live {
		request.Commit = "" // The previously displayed HEAD need not still exist.
	}
	plan := &pageRestoreRead{owner: s, page: p, snapshot: &saved, guard: a.historyOwnerGuard(s, p), resources: resources, execution: e, request: request}
	previous := p.primaryJob.Seq
	a.runTask(e, parent, &p.primaryJob, saved.Path, "restore-page", resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		result, err := historyread.Restore(ctx, request)
		if err != nil {
			return nil, err
		}
		return func() {
			accepted := false
			if plan.execution == nil {
				accepted = a.publishSnapshotPageRead(plan, result)
			} else {
				accepted = a.publishCommandPageRestore(plan, result)
			}
			if accepted {
				a.continueRestoredPageRead(plan)
			}
			p.endPrimary(plan.generation)
		}, nil
	})
	if p.primaryJob.Seq == previous {
		return nil // Not admitted: the page keeps waiting.
	}
	plan.generation, plan.task = p.primaryJob.Seq, p.primaryJob.Command
	p.beginPrimary(primaryTarget{saved: &saved, unverified: true}, nil)
	return nil
}

func (a *App) pageRestoreReadCurrent(plan *pageRestoreRead) bool {
	return a.pageRestoreContextCurrent(plan) && plan.page.primary.reading(plan.generation)
}

func (a *App) pageRestoreContextCurrent(plan *pageRestoreRead) bool {
	if plan == nil || plan.owner == nil || plan.page == nil || plan.snapshot == nil || plan.resources.binding == nil || plan.generation == 0 || a.closing {
		return false
	}
	p := plan.page
	return p.primaryJob.Seq == plan.generation && plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p)) && a.commands.active == plan.execution && a.commands.activeTask == plan.task && a.taskBinding == plan.resources.binding
}

func (a *App) pageRestoreContinuationCurrent(plan *pageRestoreRead) bool {
	if !a.pageRestoreContextCurrent(plan) || plan.installedRepo == nil {
		return false
	}
	p, saved := plan.page, plan.snapshot
	return !p.restorePending() && readtarget.SameComparison(p.repo, plan.installedRepo, saved.Comparison, saved.Scope) && p.kind == saved.Kind && p.Comparison == saved.Comparison && p.currentPath == saved.CurrentPath && p.sourceRev == saved.SourceRev && p.mode == saved.Mode && p.Side == saved.Side && p.Scope == saved.Scope && p.fileBody.ArtifactKind() == saved.ArtifactKind
}

func pageRestoreResultMatches(plan *pageRestoreRead, result historyread.RestoreResult) bool {
	return plan != nil && result.Repo != nil && result.Request == plan.request && result.Repo.Identity() == plan.request.Common && (plan.request.Commit == "" || result.Commit.OID == plan.request.Commit)
}

func discardPageRestoreRead(plan *pageRestoreRead) {
	if plan != nil && plan.page != nil && plan.page.primaryJob.Seq == plan.generation {
		plan.page.primaryJob.Result, plan.page.primaryJob.Completed = "canceled", false
	}
}

func (a *App) installRestoredPageRead(plan *pageRestoreRead, result historyread.RestoreResult) {
	p, v := plan.page, plan.snapshot
	p.primary.clear()
	p.pageState = p.withRepo(result.Repo)
	plan.installedRepo = result.Repo
	applyRestoredPageInputs(p, *v)
	p.pageState, p.info = p.withCommit(result.Commit), p.info.WithParts(result.StashParts)
	// A validated identity result may move the page to a linked worktree.
	// Advance only this consumed read plan, never the execution/task kernel.
	plan.guard = a.historyOwnerGuard(plan.owner, p)
}

// A concrete page-reading publication has no permission to create a user root,
// a recent visit, or to install an arbitrary caller-provided state callback.
func (a *App) publishSnapshotPageRead(plan *pageRestoreRead, result historyread.RestoreResult) bool {
	if plan == nil || plan.execution != nil || plan.task != nil || !a.pageRestoreReadCurrent(plan) {
		discardPageRestoreRead(plan)
		return false
	}
	if !pageRestoreResultMatches(plan, result) {
		plan.page.primaryJob.Result, plan.page.primaryJob.Completed = "failed", false
		plan.page.primaryJob.Err = "恢复读取结果与请求不匹配"
		return false
	}
	a.installRestoredPageRead(plan, result)
	if !hasHistory(plan.page) {
		a.reconcileNavigationPage(plan.page, true)
	}
	return true
}

func (a *App) publishCommandPageRestore(plan *pageRestoreRead, result historyread.RestoreResult) bool {
	if plan == nil || plan.execution == nil || plan.task == nil || !a.pageRestoreReadCurrent(plan) {
		discardPageRestoreRead(plan)
		return false
	}
	if !pageRestoreResultMatches(plan, result) {
		plan.page.primaryJob.Result, plan.page.primaryJob.Completed = "failed", false
		plan.execution.Fail("invalid_restore_result", "恢复读取结果与请求不匹配")
		return false
	}
	e, p, s := plan.execution, plan.page, plan.owner
	before := a.lifecycleValue(s, p, p.repo, "restoring")
	after := a.lifecycleValue(s, p, result.Repo, "restored")
	before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
	guard := a.typedTaskGuard(e, &p.primaryJob, plan.generation)
	b, z := cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after)}}
	err := plan.task.Kernel.Commit(guard, []cmdkernel.Effect{{Kind: "page.restored", Before: b, After: z}}, func() cmdkernel.StateToken {
		a.installRestoredPageRead(plan, result)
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

func (a *App) continueRestoredPageRead(plan *pageRestoreRead) {
	if !a.pageRestoreContinuationCurrent(plan) {
		discardPageRestoreRead(plan)
		return
	}
	defer func() { plan.installedRepo = nil }()
	behaviorOf(plan.snapshot.Kind).restore(a, plan)
}

func (a *App) restoreHistoryPage(plan *pageRestoreRead) { a.readRestoredHistory(plan) }
func (a *App) restoreTagPage(plan *pageRestoreRead)     { a.readRestoredTag(plan) }

// A Todo page shows only local records, so there is nothing to read.
func (*App) restoreTodoPage(*pageRestoreRead) {}

func (a *App) restoreArtifactPage(plan *pageRestoreRead) {
	a.prepareArtifactName(plan.page)
	if plan.execution == nil {
		a.readSnapshotFileBody(plan, "artifact", gitread.File{})
	} else {
		a.loadArtifact(plan.page)
	}
}
func (a *App) restoreSearchPage(plan *pageRestoreRead) {
	if restoreCodeSearch(*plan.snapshot) {
		a.readRestoredSearch(plan)
	}
}
func (a *App) restoreDetailPage(plan *pageRestoreRead) {
	p, v := plan.page, plan.snapshot
	if v.Kind != pagekind.Compare || !p.ReadingTarget.StandaloneWorktreeFile(v.CurrentPath) {
		a.readRestoredDetail(plan)
		return
	}
	p.files = p.listedFiles().WithFiles([]gitread.File{{Path: v.CurrentPath}}, p.mode == 1)
	if plan.execution == nil {
		a.readSnapshotFileBody(plan, "file", p.files.First())
	} else {
		a.loadFile(p, p.files.First())
	}
}
