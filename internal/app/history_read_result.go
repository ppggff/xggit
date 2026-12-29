package app

// Cross-feature coordination. Guard worker delivery, swap the window and schedule any
// dependent detail or undo work.

import (
	"context"
	"fmt"
	"slices"
	"xggit/internal/preferences"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui"
)

type historyReadPlan struct {
	external            *externalPageRead
	owner               *session
	page                *page
	repo                *gitread.Repo
	guard               cmdkernel.Guard
	execution           *cmdexec.Execution
	task                *cmdexec.Task
	resources           taskResources
	generation          uint64
	snapshot, installed bool
	saved               *savedPage
	window              history.PreparedWindow
	recordValue         search.Record
	queryAttempt        history.QueryAttempt
}
type historyReadResult struct {
	next         *historyread.PendingWindow
	loadedFilter *historyread.LoadedFilter
	data         historyread.WindowResult
	failure      error
}
type historyInstallation struct {
	result      historyReadResult
	position    stdwidgets.ListPosition
	top, cursor string
	window      UIHistoryWindow
}
type historyFollowup struct {
	needsFiles   bool
	chosenRecent *gitread.Commit
}

func (a *App) prepareHistoryRead(s *session, p *page, execution *cmdexec.Execution, more, all bool, applied ...gitread.Query) (*historyReadPlan, error) {
	h := p.historyState()
	if h == nil || s == nil || p.repo == nil {
		return nil, fmt.Errorf("历史读取缺少已安装原页面")
	}
	guard := a.liveOpenPageGuard(s, p)
	if guard.PageIncarnation == 0 {
		return nil, fmt.Errorf("历史读取缺少已安装原页面")
	}
	if p.restorePending() {
		return nil, fmt.Errorf("请等待页面恢复完成")
	}
	origin := history.ReadOrigin{Executing: execution != nil, Foreground: s.current() == p, UndoBusy: s.undoRun.busy, More: more, All: all}
	if execution != nil {
		origin.Command, origin.Operation = execution.Result.CommandID, execution.OperationKind
		if live := lifecycleOf(execution); live != nil {
			origin.Lifecycle, origin.OriginPage, origin.Load = true, live.origin == p, live.load != nil
			origin.ID, origin.Sort = live.id, live.historyPlan.Sort
			origin.HasScope = live.referenceScope != nil
			origin.ReferencesOnly = live.referenceScope != nil && live.referenceScope.OnlyReferences()
		}
	}
	before, requested := p.timeline.ReadFilters(origin, p.filterOwner(), p.queries)
	if execution != nil {
		if undo := undoOf(execution); undo != nil && undo.page == p && !undo.applied {
			requested = requestedUndoFilter(undo, requested)
		}
	}
	record, advance := p.recordSearch, p.searchAdvance
	p.recordSearch, p.searchAdvance = false, false
	if origin.StopLocation() {
		p.stopLocationRead()
		p.reportLocationReadError("")
	}
	saved := p.listTarget()
	input := history.WindowInput{Origin: origin, Kind: p.Kind(), Index: p.historyIndex, PageSize: preferences.HistoryPageSize(a.prefs.HistoryBatch), AutoLimit: a.prefs.AutoHistoryLimit, Ready: p.primaryReady, Advance: advance, RecordSearch: record, Visit: p.recordHistoryVisit, EnteredFile: p.takeReadingVisit(), Before: before, Requested: requested, Applied: applied, Retry: p.retryHistory, Queries: p.queries}
	p.recordHistoryVisit, p.retryHistory = false, nil
	if saved != nil {
		input.Saved = &history.SavedWindow{Range: p.savedHistoryRange(saved), Applied: saved.AppliedFilter, Loaded: saved.LoadedCount, Top: saved.TopCommit, Commit: saved.Commit, Selected: saved.Selected}
	}
	window := p.timeline.PrepareWindow(input, p.repo, s.refs, s.worktrees)
	intent := makeSearchRecord(s, p, window.Request.Query, false)
	r := p.repo
	window.SelectedID, window.RestoredCommit = p.CommitID(), p.Commit()
	if window.StopDetail() {
		stopHistoryDetailReads(p)
	}
	if window.Refresh {
		saved = nil
		p.clearPrimaryTarget()
	}
	return &historyReadPlan{owner: s, page: p, repo: r, guard: guard, execution: execution, saved: saved,
		window: window, recordValue: intent}, nil
}

func stopHistoryDetailReads(p *page) {
	p.stopDetailRead()
	p.stopStatsRead()
	p.stopFileRead()
	p.stopTreeRead()
	p.installPendingDetail(p.detail.Retarget(p.detail.Next().Selected))
}
func (a *App) readRestoredHistory(origin *pageRestoreRead) {
	if origin == nil || !a.pageRestoreContinuationCurrent(origin) {
		a.reportError("历史恢复缺少原快照读取合同")
		return
	}
	origin.page.awaitList(origin.snapshot)
	plan, err := a.prepareHistoryRead(origin.owner, origin.page, origin.execution, false, a.prefs.HistoryBatch == 0)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	plan.snapshot = origin.execution == nil
	plan.window = plan.window.Passive()
	plan.resources = origin.resources
	a.beginHistoryRead(plan, origin.task)
}
func (a *App) readRepositoryHistory(origin *repositorySnapshotRead, s *session, p *page) {
	if origin == nil || origin.resources.binding == nil || origin.generation == 0 || origin.generation != a.openJob.Seq || a.commands.active != nil || a.commands.activeTask != nil || a.taskBinding != origin.resources.binding || s == nil || s.pages.Len() == 0 || s.pages.At(0) != p || p.repo != s.repo || p.restorePending() {
		a.reportError("首屏历史缺少原仓库快照安装合同")
		return
	}
	plan, err := a.prepareHistoryRead(s, p, nil, false, a.prefs.HistoryBatch == 0)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	plan.snapshot = true
	plan.resources = origin.resources
	a.beginHistoryRead(plan, nil)
}
func (a *App) beginHistoryRead(plan *historyReadPlan, parent *cmdexec.Task) {
	if plan == nil || plan.owner == nil || plan.page == nil || plan.repo == nil || plan.guard.PageIncarnation == 0 || plan.guard.SourceEpoch == 0 || (plan.execution == nil) != plan.snapshot || plan.snapshot && parent != nil || plan.resources.binding == nil && plan.resources.err == nil {
		a.reportError("历史读取缺少执行或快照发布合同")
		return
	}
	if plan.snapshot {
		plan.window = plan.window.Passive()
	}
	p := plan.page
	p.enrich.task.Stop()
	p.invalidateLocateIndex()
	if plan.window.Expansion == nil {
		p.historyFindIntent++
	}
	start := plan.window.Dispatch(plan.saved != nil, plan.snapshot, p.primaryReady, plan.external != nil, p.externalDirty)
	if e := plan.execution; e != nil {
		start.Command = e.Result.CommandID
		if l := lifecycleOf(e); l != nil {
			start.HasLifecycle, start.Scope = true, l.referenceScope != nil
		}
	}
	work := start.WorkerPlan(plan.window.Request.Query, p.historyIndex, len(plan.owner.refs))
	p.filterRunning = work.FilterRunning
	var windows *historyread.BranchWindows
	if work.ShareWindows {
		if plan.owner.branchWindows == nil {
			if a.branchBudget == nil {
				a.branchBudget = &historyread.BranchBudget{}
			}
			plan.owner.branchWindows = a.branchBudget.NewSession()
		}
		windows = plan.owner.branchWindows
	} else if work.ReleaseWindows {
		plan.owner.releaseBranchWindows()
	}
	opts := work.Options
	opts.Binding, opts.Expansion, opts.Windows = plan.resources.binding, plan.window.Expansion, windows
	opts.Loaded, opts.Selected = p.loadedFilter, plan.window.SelectedID
	worker := p.timeline.PrepareRead(plan.repo, plan.window.Request, opts)
	plan.window.Request.Previous = worker.Previous()
	p.filterProgress = worker.Progress()

	previous := p.primaryJob.Seq
	a.runTask(plan.execution, parent, p.primaryReadSlot(), plan.repo.Location(), "load-history", plan.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		data, next, remembered, err := worker.Load(ctx)
		result := historyReadResult{data: data, failure: err, next: next, loadedFilter: remembered}
		return func() {
			var published bool
			if plan.snapshot {
				published = a.installSnapshotHistoryResult(plan, result)
			} else {
				published = a.publishCommandHistoryResult(plan, result)
			}
			p.endPrimary(plan.generation)
			if next != nil && published && plan.installed && err == nil {
				fill := *plan
				fill.installed, fill.saved, fill.queryAttempt = false, nil, history.QueryAttempt{}
				fill.window = plan.window.Expanded(next, windows != nil, plan.repo.Endpoint.Host != "", p.CommitID(), p.timeline.Selected().Revision())
				a.beginHistoryRead(&fill, plan.task)
			}
			if plan.queryAttempt != (history.QueryAttempt{}) && !plan.installed {
				var failure *string
				if e := plan.execution; e != nil && e.Result.Error != nil {
					failure = &e.Result.Error.Message
				}
				if reason := history.Unpublished(p.primaryJob.Result == "canceled", failure, err); reason != nil {
					settleQuery(p, plan.queryAttempt, reason)
				}
			}
		}, err
	})
	if p.primaryJob.Seq == previous {
		return // Not admitted: another read may still own the job.
	}
	plan.generation, plan.task = p.primaryJob.Seq, p.primaryJob.Command
	if start.TrackQuery(p.primaryJob.Busy, plan.window.Refresh) {
		plan.queryAttempt = beginQuery(p, QueryFailure{Scope: &plan.window.Requested, Kind: "history", Query: plan.window.Request.Query, All: plan.window.Request.All})
	}
	next := primaryTarget{}
	if plan.external == nil {
		next.saved = plan.saved
	}
	// Binding errors and explicit cancellation can finish without a publication.
	p.beginPrimary(next, func(err error) { settleQuery(p, plan.queryAttempt, err) })
}

// The query already owns its fixed OIDs. Dynamic scopes additionally depend on
// the resolved set of tips, including refs outside the current branch.
func (plan *historyReadPlan) sourceCurrent() bool {
	if !readtarget.SameRepository(plan.page.repo, plan.repo) {
		return false
	}
	check := plan.window.SourceCheck()
	return plan.page.timeline.AcceptsSource(check, plan.page.Kind(), plan.page.historyIndex, plan.page.repo, plan.owner.refs, plan.owner.worktrees)
}

func (a *App) historyReadCurrent(plan *historyReadPlan) bool {
	if plan == nil || plan.installed || a.closing || plan.owner == nil || plan.page == nil || plan.repo == nil || plan.resources.binding == nil || plan.generation == 0 {
		return false
	}
	p := plan.page
	return a.externalPageReadCurrent(plan.external, plan.owner, p) && plan.sourceCurrent() && plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p)) && p.primaryJob.Seq == plan.generation && p.primary.Owns(plan.generation) && a.commands.active == plan.execution && a.commands.activeTask == plan.task && a.taskBinding == plan.resources.binding
}
func (a *App) prepareHistoryInstallation(plan *historyReadPlan, result historyReadResult) historyInstallation {
	p := plan.page
	v := p.timeline.Arrival(plan.window.Request, result.data, history.ArrivalInput{Failed: result.failure != nil, More: plan.window.More, Replacing: plan.window.ReplaceWindow, Saved: plan.saved != nil, Staged: result.next != nil, Selected: plan.window.SelectedID, Position: p.historyViewportPosition()})
	result.data = v.Data
	return historyInstallation{result: result, position: v.Position, cursor: v.Cursor, top: v.Top, window: v.Window}
}
func (a *App) publishCommandHistoryResult(plan *historyReadPlan, result historyReadResult) bool {
	if !a.historyReadCurrent(plan) || plan.snapshot || plan.execution == nil || plan.task == nil {
		discardHistoryRead(plan)
		return false
	}
	e, p := plan.execution, plan.page
	if !history.ValidResult(result.failure, result.data.Index, plan.repo, plan.window.Request.Query) {
		p.invalidatePrimaryRead("failed")
		e.Fail("invalid_history_result", "历史结果与原请求不匹配")
		return false
	}
	next := a.prepareHistoryInstallation(plan, result)
	before := a.lifecycleValue(plan.owner, p, p.repo, "reading")
	guard := plan.task.Kernel.Guard
	publication := history.Publication{Command: e.Result.CommandID, More: plan.window.More, Failed: result.failure != nil, Count: len(result.data.Commits), Order: plan.window.Request.Query.Order}
	if l := lifecycleOf(e); l != nil {
		publication.Scope = l.referenceScope != nil
	}
	var current *UIHistoryWindow
	if !publication.Failed {
		current = historyWindow(p)
	}
	var configuration *feature.ConfigurationSummary
	if publication.Configures() {
		old := readingConfiguration(p)
		configuration = &old
	}
	after, effects := publication.Effects(guard.Owner, before, current, next.window, configuration)
	var forward *undoCommand
	if result.failure == nil && plan.window.RecordUndo {
		if undoProjectionOf(e) == nil || !history.ForUndo(plan.window.UndoKind) {
			e.Fail("missing_undo_contract", "缺少原历史撤销发布合同")
			return false
		}
		if applied, changed := history.ChangedFilter(plan.window.Before, plan.window.Requested, plan.window.Request.Query); changed {
			forward = &undoCommand{Stored: savedUndo{Kind: plan.window.UndoKind, PageID: p.ID(), Worktree: p.repo.Path, Before: plan.window.Before, After: applied}}
		}
	}
	var inverse func()
	if undoOf(e) != nil && !undoOf(e).applied && result.failure == nil {
		effect, move, err := a.prepareUndoHistoryPublication(e, p)
		if err != nil {
			e.Fail("undo_failed", err.Error())
			return false
		}
		effects, inverse = append(effects, effect), move
	}
	var follow historyFollowup
	err := plan.task.Kernel.Commit(guard, effects, func() cmdkernel.StateToken {
		if inverse != nil {
			installUndoHistoryState(undoOf(e))
		}
		follow = a.installHistoryResult(plan, next)
		if forward != nil {
			stageUndo(e, plan.owner, *forward)
		}
		if inverse != nil {
			inverse()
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
	if inverse != nil && a.persistUndoPublication(e) != nil {
		return false
	}
	if result.failure == nil {
		a.continueCommandHistoryResult(plan, follow)
	}
	return true
}
func (a *App) installSnapshotHistoryResult(plan *historyReadPlan, result historyReadResult) bool {
	if !a.historyReadCurrent(plan) || !plan.snapshot || plan.execution != nil || plan.task != nil || plan.window.RecordUndo {
		discardHistoryRead(plan)
		return false
	}
	step := history.SnapshotResult(result.failure, result.data.Index, plan.repo, plan.window.Request.Query, plan.external != nil)
	if step == history.InvalidSnapshot {
		plan.page.settlePrimaryRead("failed", false, "历史快照结果与原请求不匹配")
		return false
	}
	if step == history.RetryExternal {
		plan.owner.externalFailed(plan.repo, result.failure)
		plan.page.retryExternalRead()
		return false
	}
	next := a.prepareHistoryInstallation(plan, result)
	follow := a.installHistoryResult(plan, next)
	if step == history.InstallExternal {
		plan.owner.settleExternalRead(plan.page)
	} else {
		a.reconcileNavigationPage(plan.page, true)
	}
	if result.failure == nil {
		a.continueSnapshotHistoryResult(plan, follow)
	}
	return true
}

// Only the original history publication or a guarded location can replace
// the installed range. Keep drafts and failure/retry state separate.
// started is the draft when the read began.
func (p *page) installHistoryRange(q gitread.Query, index *gitread.HistoryIndex, scope filterState, started historyread.Draft) {
	applied := history.InstalledFilter(q, scope)
	p.timeline, p.historyIndex = p.timeline.Installed(q, applied, started), index
}

func (a *App) installHistoryResult(plan *historyReadPlan, next historyInstallation) (follow historyFollowup) {
	plan.installed = true
	if next.result.failure != nil {
		return
	}
	p := plan.page
	update := plan.window.Update(plan.external != nil, plan.saved != nil)
	if update.StopDetail() {
		stopHistoryDetailReads(p)
	}
	all, snapshot := next.result.data.Commits, next.result.data.Index
	step := update.Step(len(all))
	selectedID, restoredCommit := plan.window.SelectedID, plan.window.RestoredCommit
	position, top, cursor := next.position, next.top, next.cursor
	p.markPrimaryReady()
	saved := p.listTarget()
	p.clearPrimaryTarget()
	if saved != nil {
		defer func() { restoreHistoryReading(p, *saved) }()
	}
	q, start, replace := update.Start(plan.window.Request.Query, next.window, next.result.data.Start)
	if replace {
		p.timeline = p.timeline.WithStart(start)
	}
	p.installHistoryRange(q, snapshot, plan.window.Requested, plan.window.Draft)
	if update.ReplaceFilter(next.result.loadedFilter) {
		p.loadedFilter = next.result.loadedFilter
	}
	p.timeline = p.timeline.Published(next.result.data)
	settleQuery(p, plan.queryAttempt, nil)
	if update.External {
		// Only the list projection changes. Preserve file widgets and inputs.
		p.timeline = p.timeline.ExternalRow(plan.saved.Commit)
		if p.timeline.ReplaceSummary(p.CommitID(), p.SummaryOnly()) {
			p.installPageState(p.WithCommit(p.timeline.VisibleCommit(p.timeline.Row())))
		}
		if v := plan.saved.Reading; v != nil {
			restored, _ := p.timeline.PagedPosition(plan.saved.TopCommit, v.History)
			p.restoreHistoryPosition(restored)
		}
		if p.timeline.ParentNowAvailable(restoredCommit.Shallow, p.CommitShallow(), p.ParentCount(), p.Comparison().Old) {
			comparison := p.Comparison()
			comparison.Old = p.ParentAt(0)
			p.installPageState(p.WithComparison(comparison))
			follow.needsFiles = true
		}
		return
	}
	if update.More {
		remapHistoryGraphCursor(p, cursor)
		if at, ok := p.timeline.PagedPosition(top, position); ok {
			p.restoreHistoryPosition(at)
		}
		if step == history.FinishExpansion {
			follow.needsFiles = p.timeline.ExpandDetail(p.CommitID(), plan.window.SelectedID, plan.window.ExpansionSelection, p.detailJob.Busy || p.fileJob.Busy, func() bool { return detailMatchesSnapshot(p) })
			return
		}
	}
	if step == history.ResumeLive {
		if update.Record {
			// An explicit search resets horizontal graph reading without
			// discarding the file or the vertical history anchor.
			p.timeline = p.timeline.WithGraphX(0)
			p.historyGraphReadingVersion++
		}
		return a.installHistoryReading(p, next, plan.window.Refresh)
	}
	if step == history.ResetRows {
		if update.Live {
			stopHistoryDetailReads(p)
		}
		p.timeline = p.timeline.ResetWindow()
		p.historyGraphReadingVersion++
		p.revealHistoryRow(0, ui.Start)
		p.clearCommitDetailsState("选择提交查看详情")
	}
	if update.Advance {
		if i, ok := p.timeline.VisibleRow(selectedID); ok {
			p.timeline = p.timeline.WithRow(i)
		}
		return
	}
	if saved != nil {
		// Restore the detail and selection cleared above. Keep the query and
		// filter installed with the index: dynamic tips may have advanced
		// since the checkpoint, while fixed revisions already kept theirs.
		p.timeline = p.timeline.RestoredSelection(saved.Selected, saved.Commit)
		p.installPageState(p.WithComparison(saved.Comparison).WithPath(saved.CurrentPath))
		p.reopenAt(saved)
		if saved.CurrentPath == "" {
			p.installPendingDetail(p.detail.DropReading())
		}
		if saved.Commit != "" {
			p.installPageState(p.WithCommit(restoredCommit))
			if i, ok := p.timeline.VisibleRow(saved.Commit); ok {
				p.installPageState(p.WithCommit(p.timeline.VisibleCommit(i)))
				p.timeline = p.timeline.WithRow(i)
				p.revealHistoryRow(i, ui.Center)
			}
			if saved.TopCommit != "" {
				if i, ok := p.timeline.VisibleRow(saved.TopCommit); ok {
					p.revealHistoryRow(i, ui.Start)
				}
			}
			follow.needsFiles = true
			return
		}
	}
	if len(all) == 0 && p.CommitID() == "" {
		p.clearCommitDetailsState("选择提交查看详情")
	}
	if len(all) > 0 && p.CommitID() == "" {
		chosen := p.timeline.InitialCommit(selectedID)
		p.timeline = p.timeline.Adding(chosen.OID)
		if i, ok := p.timeline.VisibleRow(chosen.OID); ok {
			p.timeline = p.timeline.WithRow(i)
			p.revealHistoryRow(i, ui.Center)
		}
		a.applySelectedCommitState(p, chosen)
		follow.chosenRecent, follow.needsFiles = &chosen, history.NeedDetail(next.result.next != nil, chosen.SummaryOnly)
	}
	return
}

func (a *App) installHistoryReading(p *page, next historyInstallation, refresh bool) historyFollowup {
	chosen, selectedInWindow := p.timeline.Preferred(p.CommitID())
	ready := detailMatchesSnapshot(p) && !p.detail.Next().Selected && !p.files.Partial() &&
		(p.Kind() != pagekind.File || !p.timeline.Follow() || slices.Equal(p.timeline.Tips(), p.detail.shown.timeline.Tips()))
	context := history.ReadingContext{
		Refresh: refresh, ExplicitPair: refresh && p.comparison().Explicit(), SameParents: p.SameParents(chosen.Parents), Shallow: p.CommitShallow(), Summary: p.SummaryOnly(), Commit: p.CommitID(),
		SnapshotReady: ready, Busy: p.detailJob.Busy || p.fileJob.Busy || p.statsJob.Busy, Preservable: p.detail.shown != nil && detailFileBelongsToSelection(p) && !p.detail.Next().Selected,
	}
	change := p.timeline.ReadingChange(context, chosen, selectedInWindow)
	if change.KeepSelection {
		p.timeline = p.timeline.ResumeCursor(next.cursor, chosen.OID)
		restoreHistoryReadingAnchor(p, next)
		if change.Remember {
			saved := capturePage(p)
			rememberDetail(p)
			p.reopenAt(&saved)
		}
		// Freeze the last complete metadata before handing a summary to the
		// next read. A refresh must also reload same-OID, body-only changes.
		if change.ReplaceCommit {
			p.installPageState(p.WithCommit(chosen))
		}
		if change.KeepDetail {
			return historyFollowup{}
		}
		if change.ClearPair {
			p.installComparisonState(p.compare.WithEnds([2]gitread.Commit{}))
		}
		return historyFollowup{needsFiles: true}
	}
	if change.Remember {
		// Include the last live file filter, open directories and reader pose in
		// the frame that stays visible while the replacement selection is read.
		rememberDetail(p)
	}
	stopHistoryDetailReads(p)
	p.timeline = p.timeline.Selecting([]string{chosen.OID})
	p.endVisit()
	p.installComparisonState(p.compare.WithOnly(false))
	remapHistoryGraphCursor(p, chosen.OID)
	if p.timeline.Row() >= 0 {
		p.revealHistoryRow(p.timeline.Row(), ui.Center)
	}
	a.applySelectedCommitState(p, chosen)
	p.installPendingDetail(p.detail.Retarget(true))
	return historyFollowup{chosenRecent: &chosen, needsFiles: history.NeedDetail(next.result.next != nil, chosen.SummaryOnly)}
}

func restoreHistoryReadingAnchor(p *page, next historyInstallation) {
	anchor := p.timeline.ReadingAnchor(next.top, next.position)
	if anchor.Restore {
		p.restoreHistoryPosition(anchor.Position)
	} else if anchor.Reveal {
		p.revealHistoryRow(p.timeline.Row(), ui.Center)
	}
}

func discardHistoryRead(plan *historyReadPlan) {
	if plan != nil && !plan.installed && plan.page != nil && plan.page.primaryJob.Seq == plan.generation {
		plan.page.settlePrimaryRead("canceled", false, "")
		if plan.external != nil {
			plan.page.retryExternalRead()
		}
	}
}
