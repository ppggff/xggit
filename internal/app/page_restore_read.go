package app

// Cross-feature coordination. Validate the repository and dispatch its original page reader.

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/pages"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// This is a runtime read of a saved page, not a saved command or a generic
// callback whose execution context can be cleared by its caller.
type pageRestoreRead struct {
	pageRead
	snapshot *savedPage
	request  historyread.RestoreRequest
	// Set only by the accepted identity installation; retained until this
	// callback starts its concrete content continuation, then the plan expires.
	handoff *pageRead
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
	if !pages.MayRestoreSnapshot(a.closing, p != nil, p.restoreParked) {
		return
	}
	if err := a.beginPageRestore(nil, nil, s, p, a.snapshotReadResources(p.restoreLocation())); err != nil {
		a.reportError(err.Error())
	}
}

func (a *App) restoreCommandPage(e *cmdexec.Execution, parent *cmdexec.Task, s *session, p *page) {
	contract := pages.RestoreContract{Execution: e != nil && e.Kernel != nil}
	if contract.Execution {
		contract.Reading, contract.Undo = lifecycleOf(e) != nil, undoOf(e) != nil
	}
	check := contract.Admit(func() bool { return a.taskOwnerAllowed(e, parent) && !a.closing }, func() bool { return s != nil && p != nil && p.restorePending() })
	if !check.Proceed {
		reason := check.Reason
		if check.Report {
			a.reportError(reason)
			reason = a.error
		}
		if check.Fail {
			e.Fail(pages.MissingRestore, reason)
		}
		return
	}
	resources := taskResources{}
	switch pages.RestoreSource(contract.Undo && undoOf(e).binding != nil, contract.Reading && lifecycleOf(e).binding != nil) {
	case pages.UseUndoBinding:
		resources.binding, resources.sourceID = undoOf(e).binding, undoOf(e).guard.Owner.SourceID
	case pages.UseReadingBinding:
		resources.binding = lifecycleOf(e).binding
		if ref, ok := a.catalogLookup(p.restoreLocation()); ok {
			resources.sourceID = ref.SourceID
		}
	case pages.NewRestoreBinding:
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
		return fmt.Errorf("%s", pages.MissingSnapshot)
	}
	next, waiting := p.blame.Restoring()
	reader := pages.ReaderForRestore(waiting, p.primary.Next().unverified)
	if reader == pages.MissingReader {
		return fmt.Errorf("%s", pages.MissingSnapshot)
	}
	// The saved inputs install the page ID. Freeze the task owner only
	// after that installation, never against the temporary page shell.
	var saved *savedPage
	var request historyread.RestoreRequest
	if reader == pages.ReadSavedPage {
		v, err := cloneCatalogPageReading(*p.primary.Next().saved)
		if err != nil {
			return fmt.Errorf("恢复页面快照无效：%w", err)
		}
		saved = &v
		if !p.inputsRestored {
			applyPageInputs(p, v)
		}
		target := pages.RestoreTarget{Location: v.Path, Commit: v.Commit, Kind: v.Kind, Source: v.SourceRev, Path: v.CurrentPath, Reading: v.target()}
		var legacy *pages.RevisionHistory
		request, legacy = target.Request(s.repo.Identity())
		if legacy != nil {
			v.Kind, v.Query, v.Notice = legacy.Kind, legacy.Query, legacy.Notice
			p.installPageState(p.WithKind(v.Kind))
		}
	}
	read := a.newPageRead(s, p, p.primaryReadSlot(), e)
	read.resources = resources
	if reader == pages.ReadSavedBlame {
		a.beginBlameRead(read, parent, next)
		return nil
	}
	plan := &pageRestoreRead{pageRead: read, snapshot: saved, request: request}
	if !plan.start(a, parent, saved.Path, "restore-page", func(ctx context.Context) (func(), error) {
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
	}) {
		return nil // The page keeps waiting if another read still owns the slot.
	}
	p.beginPrimary(primaryTarget{saved: saved, unverified: true}, nil)
	return nil
}

func (a *App) pageRestoreReadCurrent(plan *pageRestoreRead) bool {
	return plan != nil && plan.snapshot != nil && plan.handoff == nil && plan.current(a) && plan.page.primary.Reading(plan.generation)
}

func (a *App) restoredPageKind(plan *pageRestoreRead) (pagekind.Kind, bool) {
	if plan == nil || plan.snapshot == nil || plan.handoff == nil || !plan.handoff.current(a) {
		var zero pagekind.Kind
		return zero, false
	}
	p, saved := plan.page, plan.snapshot
	if p.restorePending() || !readtarget.SameComparison(p.repo, plan.handoff.repo, saved.Comparison, saved.Scope) {
		var zero pagekind.Kind
		return zero, false
	}
	return p.RestoredKind(pages.RestoreIdentity{
		Kind: saved.Kind, Comparison: saved.Comparison, Path: saved.CurrentPath, Source: saved.SourceRev,
		Mode: saved.Mode, Side: saved.Side, Scope: saved.Scope, Artifact: saved.ArtifactKind,
	}, p.fileBody.ArtifactKind())
}

func (a *App) pageRestoreContinuationCurrent(plan *pageRestoreRead) bool {
	_, current := a.restoredPageKind(plan)
	return current
}

func pageRestoreResultMatches(plan *pageRestoreRead, result historyread.RestoreResult) bool {
	return plan != nil && pages.RestoreMatches(plan.request, result)
}

func discardPageRestoreRead(plan *pageRestoreRead) {
	if plan != nil && plan.page != nil && plan.ownsSlot() {
		plan.page.invalidatePrimaryRead("canceled")
	}
}

func (a *App) installRestoredPageRead(plan *pageRestoreRead, result historyread.RestoreResult) {
	p, v := plan.page, plan.snapshot
	p.clearPrimaryTarget()
	p.bindPageRepository(result.Repo)
	p.installFilesState(p.files.RebindTree(readPageFilesFields(v).Visit(), p.Mode(), p.Comparison()))
	resumePageContent(p, v)
	p.installPageState(p.WithCommit(result.Commit).WithNotice(v.Notice))
	p.installDetailState(p.info.WithParts(result.StashParts))
	plan.handoff = plan.restoredWorktree(a)
}

// A concrete page-reading publication has no permission to create a user root,
// a recent visit, or to install an arbitrary caller-provided state callback.
func (a *App) publishSnapshotPageRead(plan *pageRestoreRead, result historyread.RestoreResult) bool {
	if plan == nil || plan.execution != nil || plan.task != nil || !a.pageRestoreReadCurrent(plan) {
		discardPageRestoreRead(plan)
		return false
	}
	if !pageRestoreResultMatches(plan, result) {
		plan.page.settlePrimaryRead("failed", false, "恢复读取结果与请求不匹配")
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
		plan.page.invalidatePrimaryRead("failed")
		plan.execution.Fail("invalid_restore_result", "恢复读取结果与请求不匹配")
		return false
	}
	e, p, s := plan.execution, plan.page, plan.owner
	before := a.lifecycleValue(s, p, p.repo, "restoring")
	after := a.lifecycleValue(s, p, result.Repo, "restored")
	before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
	guard := a.typedTaskGuard(e, p.primaryReadSlot(), plan.generation)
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
	if plan == nil {
		return
	}
	defer func() { plan.handoff = nil }()
	kind, current := a.restoredPageKind(plan)
	if !current {
		discardPageRestoreRead(plan)
		return
	}
	behaviorOf(kind).restore(a, plan)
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
	if plan.snapshot.savedSearch.ShouldRestore(plan.snapshot.Inputs != nil) {
		a.readRestoredSearch(plan)
	}
}
func (a *App) restoreDetailPage(plan *pageRestoreRead) {
	p, v := plan.page, plan.snapshot
	if v.Kind != pagekind.Compare || !p.ReadingTarget().StandaloneWorktreeFile(v.CurrentPath) {
		a.readRestoredDetail(plan)
		return
	}
	p.installFilesState(p.listedFiles().WithFiles([]gitread.File{{Path: v.CurrentPath}}, p.Mode() == 1))
	if plan.execution == nil {
		a.readSnapshotFileBody(plan, "file", p.files.First())
	} else {
		a.loadFile(p, p.files.First())
	}
}
