package app

import "xggit/internal/stdwidgets"

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
)

type historyReadPlan struct {
	external                                *externalPageRead
	owner                                   *session
	page                                    *page
	repo                                    *gitread.Repo
	guard                                   commandKernelGuard
	execution                               *uiCommandExecution
	task                                    *uiCommandTask
	resources                               taskResources
	generation                              uint64
	snapshot, installed                     bool
	saved                                   *savedPage
	read                                    historyread.WindowRequest
	more, replaceWindow, continuing         bool
	refresh, live                           bool
	record, recordPage, advance, recordUndo bool
	undoKind                                string
	requestedFilter                         filterState
	observedTips                            []string
	beforeFilter                            *filterState
	recordValue                             searchRecord
	selectedID                              string
	restoredCommit                          gitread.Commit
	queryAttempt                            *QueryFailure
	expansion                               *historyread.PendingWindow
	expansionSelection                      uint64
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

func (a *App) history(s *session, p *page, more bool) {
	a.historyMode(s, p, more, a.prefs.HistoryBatch == 0)
}
func (a *App) historyMode(s *session, p *page, more, all bool, applied ...gitread.Query) {
	execution := a.commands.active
	if execution == nil || execution.kernel == nil || execution.lifecycle == nil && execution.undo == nil || !a.taskOwnerAllowed(execution, a.commands.activeTask) {
		a.error = "历史读取缺少正式执行合同"
		if execution != nil && execution.kernel != nil {
			execution.fail("missing_history_contract", a.error)
		}
		return
	}
	plan, err := a.prepareHistoryRead(s, p, execution, more, all, applied...)
	if err != nil {
		execution.fail("missing_history_contract", err.Error())
		return
	}
	plan.resources = a.repositoryTaskResources(execution, &p.historyJob, p.repo)
	a.beginHistoryRead(plan, a.commands.activeTask)
}
func (a *App) prepareHistoryRead(s *session, p *page, execution *uiCommandExecution, more, all bool, applied ...gitread.Query) (*historyReadPlan, error) {
	h := p.historyState()
	if h == nil || s == nil || p.repo == nil {
		return nil, fmt.Errorf("历史读取缺少已安装原页面")
	}
	guard := a.liveOpenPageGuard(s, p)
	if guard.PageIncarnation == 0 {
		return nil, fmt.Errorf("历史读取缺少已安装原页面")
	}
	continuing := more && execution != nil && execution.lifecycle != nil && execution.lifecycle.load != nil
	recordUndo := !more && !s.undo.busy && execution != nil && (execution.operationKind == "filter" || execution.operationKind == "scope" || execution.operationKind == "search")
	undoKind := "filter"
	if execution != nil && execution.operationKind == "scope" {
		undoKind = "scope"
	}
	if e := execution; e != nil && e.lifecycle != nil && e.lifecycle.referenceScope != nil && e.lifecycle.referenceScope.onlyReferences {
		undoKind = "scope"
	}
	beforeFilter := filterBaseline(p, execution)
	recordUndo = recordUndo && beforeFilter != nil
	// Editing text, paths or the order is not a request to retry a branch
	// change. Only an explicit scope command supplies new reference names.
	edit := execution != nil && execution.lifecycle != nil && execution.lifecycle.origin == p && execution.lifecycle.referenceScope == nil
	var requestedFilter filterState
	if more || edit {
		requestedFilter = p.historyBaseline(s)
	} else {
		requestedFilter = currentFilter(s, p)
	}
	if e := execution; e != nil && e.undo != nil && e.undo.page == p && !e.undo.applied {
		if e.undo.command.kind == "filter" {
			requestedFilter = e.undo.target
		} else {
			requestedFilter.ReferenceMode = e.undo.target.ReferenceMode
			requestedFilter.Included, requestedFilter.Hidden = cloneFlags(e.undo.target.Included), cloneFlags(e.undo.target.Hidden)
		}
	}
	record := p.recordSearch
	p.recordSearch = false
	advance := p.searchAdvance
	p.searchAdvance = false
	if e := execution; e == nil || e.lifecycle == nil || s.current() == p {
		p.locationJob.stop()
		p.locationJob.err = ""
	}
	text, kind := historySearchInputs(p)
	q := gitread.Query{Exact: p.query.Exact, Regexp: historySearchRegexp(p), Filters: h.historyFilters, Order: p.query.Order, Tips: p.query.Tips, Text: text, Kind: kind, Path: p.queryPath, Since: p.since, Until: p.until, Limit: a.historyBatchSize(), Follow: p.follow}
	if execution != nil && execution.lifecycle != nil && execution.lifecycle.id == "history.search" && execution.lifecycle.inputs != nil {
		next := execution.lifecycle.inputs.after
		q.Text, q.Kind, q.Regexp = next.Text, next.Kind, next.Regexp
	}
	if execution != nil && execution.lifecycle != nil && execution.lifecycle.id == "history.filters.clear" {
		q.Text, q.Kind, q.Regexp = "", "提交", false
	}
	var anchors []string
	restoreCount := 0
	restoringQuery := p.restoreDetail != nil
	recordQuery := execution != nil && execution.operationKind != "refresh" && execution.operationKind != "navigate-history" && execution.operationKind != "undo" && execution.operationKind != "redo"
	recordPage := !more && !restoringQuery && !s.undo.busy && (p.kind == "revision" && (p.recordHistoryVisit || recordQuery) || p.kind == "file" && p.recordReadingVisit)
	p.recordReadingVisit = false
	p.recordHistoryVisit = false
	retry := p.retryHistory
	p.retryHistory = nil
	var observedTips []string
	switch {
	case more:
		// Page the installed index even if the session has refreshed since
		// it was built. Reject another ref change during this read.
		observedTips = p.appliedHistoryRange().resolve(s, p.repo).Tips
		q = p.query
		q.Skip = p.historyStart + len(p.commits)
		q.Limit = a.historyBatchSize()
	case len(applied) > 0:
		q = applied[0]
	case retry != nil:
		q = retry.Query
		if retry.Scope != nil {
			requestedFilter = *cloneFilterState(retry.Scope)
			q = p.historyRangeFor(q, retry.Scope).resolve(s, p.repo)
		}
	case p.restoreDetail != nil:
		q = restoreHistoryQuery(s, p, *p.restoreDetail, a.historyBatchSize())
		if p.restoreDetail.AppliedFilter != nil {
			requestedFilter = *cloneFilterState(p.restoreDetail.AppliedFilter)
		}
		restoreCount = p.restoreDetail.LoadedCount
		anchors = append([]string{p.restoreDetail.TopCommit, p.restoreDetail.Commit}, p.restoreDetail.Selected...)
	default:
		if edit && execution.lifecycle.id == "history.order" {
			q = p.query
			q.Order, q.Skip, q.Limit = execution.lifecycle.args.Sort, 0, a.historyBatchSize()
		}
		q = p.historyRangeFor(q, &requestedFilter).resolve(s, p.repo)
	}
	requestedFilter = installedFilterState(q, requestedFilter)
	intent := makeSearchRecord(s, p, q, false)
	r := p.repo
	snapshot := p.historyIndex
	autoLimit := 0
	if !more {
		autoLimit = a.prefs.AutoHistoryLimit
	}
	// Refresh/search starts a fresh traversal; only continuation reuses the snapshot.
	if !more {
		snapshot = nil
	}
	var previous []gitread.Commit
	// A located window can omit newer history. Load all covers that prefix too.
	replaceWindow := more && all && p.historyStart > 0
	if replaceWindow {
		q.Skip = 0
	}
	selectedID := p.commit.OID
	restoredCommit := p.commit
	folds := map[string]bool{}
	for k, v := range p.folds {
		folds[k] = v
	}
	if more && !replaceWindow {
		previous = slices.Clone(p.commits)
	}
	refresh := execution != nil && execution.result.CommandID == "page.refresh" && p.primaryReady && p.restoreDetail != nil && p.restore == nil && p.restoreIdentity == nil
	live := !more && !advance && p.primaryReady && p.restore == nil && p.restoreIdentity == nil && (p.restoreDetail == nil || refresh)
	if !continuing && !live {
		stopHistoryDetailReads(p)
	}
	if refresh {
		// The saved descriptor supplied the applied query and window anchors.
		// This page is already live and does not need cold detail restoration.
		p.restoreDetail = nil
	}
	return &historyReadPlan{owner: s, page: p, repo: r, guard: guard, execution: execution, saved: p.restoreDetail,
		read:         historyread.WindowRequest{WithinAutoLimit: !more && p.restoreDetail == nil && p.historyIndex.WithinAutoLimit(q, autoLimit), Query: cloneUIQuery(q), All: all, Index: snapshot, AutoLimit: autoLimit, Anchors: anchors, RestoreCount: restoreCount, Prefix: previous, Folds: folds},
		observedTips: observedTips,
		more:         more, replaceWindow: replaceWindow, continuing: continuing, refresh: refresh, live: live, record: record, recordPage: recordPage, advance: advance, recordUndo: recordUndo, undoKind: undoKind, requestedFilter: requestedFilter, beforeFilter: beforeFilter, recordValue: intent, selectedID: selectedID, restoredCommit: restoredCommit}, nil
}

func stopHistoryDetailReads(p *page) {
	p.detailJob.stop()
	p.statsJob.stop()
	p.pendingDetailMode = nil
	p.fileJob.stop()
	p.treeJob.stop()
}
func (a *App) readRestoredHistory(origin *pageRestoreRead) {
	if origin == nil || !a.pageRestoreContinuationCurrent(origin) {
		a.error = "历史恢复缺少原快照读取合同"
		return
	}
	origin.page.restoreDetail = origin.snapshot
	plan, err := a.prepareHistoryRead(origin.owner, origin.page, origin.execution, false, a.prefs.HistoryBatch == 0)
	if err != nil {
		a.error = err.Error()
		return
	}
	plan.snapshot = origin.execution == nil
	plan.advance, plan.record, plan.recordPage, plan.recordUndo = false, false, false, false
	plan.resources = origin.resources
	a.beginHistoryRead(plan, origin.task)
}
func (a *App) readRepositoryHistory(origin *repositorySnapshotRead, s *session, p *page) {
	if origin == nil || origin.resources.binding == nil || origin.generation == 0 || origin.generation != a.openJob.seq || a.commands.active != nil || a.commands.activeTask != nil || a.taskBinding != origin.resources.binding || s == nil || s.pages.Len() == 0 || s.pages.At(0) != p || p.repo != s.repo || p.restore != nil || p.restoreIdentity != nil {
		a.error = "首屏历史缺少原仓库快照安装合同"
		return
	}
	plan, err := a.prepareHistoryRead(s, p, nil, false, a.prefs.HistoryBatch == 0)
	if err != nil {
		a.error = err.Error()
		return
	}
	plan.snapshot = true
	plan.resources = origin.resources
	a.beginHistoryRead(plan, nil)
}
func (a *App) beginHistoryRead(plan *historyReadPlan, parent *uiCommandTask) {
	if plan == nil || plan.owner == nil || plan.page == nil || plan.repo == nil || plan.guard.PageIncarnation == 0 || plan.guard.SourceEpoch == 0 || (plan.execution == nil) != plan.snapshot || plan.snapshot && parent != nil || plan.resources.binding == nil && plan.resources.err == nil {
		a.error = "历史读取缺少执行或快照发布合同"
		return
	}
	if plan.snapshot {
		plan.record, plan.recordPage, plan.recordUndo, plan.advance = false, false, false, false
	}
	p := plan.page
	p.enrich.task.stop()
	// Cancel already dropped all work and results. Preserve its terms even
	// if this read replaces the index, fails, or is itself canceled.
	if !p.scan.stopped {
		p.resetScan()
	}
	if plan.expansion == nil {
		p.historyFindIntent++
	}
	p.filterRunning = plan.execution != nil && (plan.execution.result.CommandID == "history.search" || plan.execution.result.CommandID == "history.filters.clear" || plan.execution.result.CommandID == "page.query.retry")
	var windows *historyread.BranchWindows
	large := len(plan.owner.refs) >= 128 || p.historyIndex != nil && p.historyIndex.Len() >= historyread.LargeBranchCommits
	messageSearch := plan.execution != nil && plan.execution.result.CommandID == "history.search" && plan.read.Query.MessageTraversal()
	if e := plan.execution; e != nil && e.lifecycle != nil && (e.lifecycle.referenceScope != nil || messageSearch) && plan.saved == nil && plan.external == nil && !p.externalDirty && large {
		if plan.owner.branchWindows == nil {
			if a.branchBudget == nil {
				a.branchBudget = &historyread.BranchBudget{}
			}
			plan.owner.branchWindows = a.branchBudget.NewSession()
		}
		windows = plan.owner.branchWindows
	} else if !plan.more {
		plan.owner.releaseBranchWindows()
	}
	opening := plan.snapshot && !p.primaryReady || plan.execution != nil && plan.execution.result.CommandID == "repo.open"
	fresh := !plan.more && !plan.advance && plan.external == nil && plan.saved == nil
	plan.read.Compact = plan.repo.Endpoint.Host != "" || large
	// A newly opened repository can have a deep history with very few refs.
	// Let the first traversal decide while keeping small full-text windows.
	plan.read.CompactLarge = !plan.read.Compact && opening && !plan.more && plan.read.Query.BranchTraversal() && !plan.read.Query.Follow
	// Published history, including the navigation trail, is replaced as a unit.
	plan.read.ShareCommits = true
	if plan.read.Compact && plan.expansion == nil && p.historyIndex.CanReuseSummaries(plan.repo, plan.resources.binding) {
		plan.read.Previous = historyread.PreviousWindow{Commits: p.commits, Positions: p.graph.PublishedCommitIndex(p.commits)}
	}
	remoteFirst := !plan.more && !plan.advance && plan.external == nil && plan.read.CanStartRemote(plan.repo)
	first := remoteFirst || fresh && (large || plan.read.CompactLarge) && (windows != nil || opening) && plan.read.CanStage(plan.repo)
	var loaded *historyread.LoadedFilter
	if fresh && !p.externalDirty && plan.execution != nil && plan.execution.result.CommandID == "history.search" {
		loaded = p.loadedFilter
	}
	rememberLoaded := (fresh || plan.expansion != nil || plan.saved != nil && plan.external == nil) && plan.read.Query.BranchTraversal() && !plan.read.Query.Follow
	var paginationStamp string
	if plan.more && plan.expansion == nil && !p.externalDirty && p.historyStart == 0 {
		paginationStamp = p.loadedFilter.PaginationStamp(plan.repo, plan.read.Index)
	}
	progress := gitread.NewHistoryProgress(len(plan.read.Query.Terms()))
	p.filterProgress = progress
	a.runTask(plan.execution, parent, &p.historyJob, plan.repo.Location(), "load-history", plan.resources, discardCanceledRead, func(ctx context.Context) (func(), error) {
		ctx = progress.WithContext(ctx)
		var data historyread.WindowResult
		var err error
		var next *historyread.PendingWindow
		var remembered *historyread.LoadedFilter
		var stamp string
		if cached, ok := loaded.Read(ctx, plan.repo, plan.read); ok {
			data, remembered = cached, loaded
		} else {
			if rememberLoaded && !plan.read.Compact {
				stamp = plan.repo.LoadedHistoryStamp(ctx)
			}
			if plan.expansion != nil {
				data, next, err = plan.expansion.Advance(ctx, plan.repo, plan.read)
			} else if first {
				data, next, err = windows.First(ctx, plan.repo, plan.read, plan.selectedID)
			} else if windows != nil {
				data, err = windows.Read(ctx, plan.repo, plan.read)
			} else {
				data, err = historyread.ReadWindow(ctx, plan.repo, plan.read)
			}
			if err == nil && next == nil {
				if paginationStamp != "" {
					base := data
					base.Start = 0 // The new window already includes the installed prefix.
					remembered = historyread.RememberLoadedFilter(ctx, plan.repo, paginationStamp, plan.read, base)
				} else {
					remembered = historyread.RememberLoadedFilter(ctx, plan.repo, stamp, plan.read, data)
				}
			}
		}
		result := historyReadResult{data: data, failure: err, next: next, loadedFilter: remembered}
		return func() {
			var published bool
			if plan.snapshot {
				published = a.installSnapshotHistoryResult(plan, result)
			} else {
				published = a.publishCommandHistoryResult(plan, result)
			}
			if next != nil && published && plan.installed && err == nil {
				fill := *plan
				fill.installed, fill.more, fill.continuing, fill.replaceWindow = false, true, true, true
				fill.record, fill.recordPage, fill.recordUndo = false, false, false
				// A staged local scope can reuse the same immutable summaries
				// after the first page replaces p.commits. Git still determines
				// membership and order, and probes replacements on every read.
				if windows == nil || plan.repo.Endpoint.Host != "" || !plan.read.Query.BranchTraversal() {
					fill.read.Previous = historyread.PreviousWindow{}
				}
				fill.saved = nil
				fill.queryAttempt, fill.expansion = nil, next
				fill.selectedID, fill.expansionSelection = p.commit.OID, p.selected.revision
				a.beginHistoryRead(&fill, plan.task)
			}
			if plan.queryAttempt != nil && !plan.installed {
				if p.historyJob.result == "canceled" {
					settleQuery(p, plan.queryAttempt, context.Canceled)
				} else if plan.execution != nil && plan.execution.result.Error != nil {
					settleQuery(p, plan.queryAttempt, fmt.Errorf("%s", plan.execution.result.Error.Message))
				} else if err == nil {
					settleQuery(p, plan.queryAttempt, fmt.Errorf("历史结果未能发布"))
				}
			}
		}, err
	})
	plan.generation, plan.task = p.historyJob.seq, p.historyJob.command
	if p.historyJob.busy && !plan.more && plan.saved == nil && !plan.refresh {
		plan.queryAttempt = beginQuery(p, QueryFailure{Scope: &plan.requestedFilter, Kind: "history", Query: plan.read.Query, All: plan.read.All})
		// Binding errors and explicit cancellation can finish without a publication.
		p.historyJob.onResult = func(err error) {
			if err != nil {
				settleQuery(p, plan.queryAttempt, err)
			}
		}
	}
}

// The query already owns its fixed OIDs. Dynamic scopes additionally depend on
// the resolved set of tips, including refs outside the current branch.
func (plan *historyReadPlan) sourceCurrent() bool {
	if !sameReadRepository(plan.page.repo, plan.repo) {
		return false
	}
	tips := plan.read.Query.Tips
	if plan.more && plan.expansion == nil {
		if plan.page.historyIndex != plan.read.Index || !slices.Equal(plan.page.query.Tips, tips) {
			return false
		}
		tips = plan.observedTips
	}
	scope := plan.page.historyRangeFor(plan.read.Query, &plan.requestedFilter)
	if !scope.dynamic() {
		return true
	}
	current := scope.resolve(plan.owner, plan.page.repo).Tips
	if slices.Equal(tips, current) {
		return true
	}
	if len(current) != len(tips) {
		return false
	}
	// Discovery may list the same references in a different order.
	slices.Sort(current)
	sorted := slices.Clone(tips)
	slices.Sort(sorted)
	return slices.Equal(sorted, current)
}

func (a *App) historyReadCurrent(plan *historyReadPlan) bool {
	if plan == nil || plan.installed || a.closing || plan.owner == nil || plan.page == nil || plan.repo == nil || plan.resources.binding == nil || plan.generation == 0 {
		return false
	}
	p := plan.page
	return a.externalPageReadCurrent(plan.external, plan.owner, p) && plan.sourceCurrent() && plan.guard.matches(a.liveOpenPageGuard(plan.owner, p)) && p.historyJob.seq == plan.generation && (plan.external != nil && p.restoreDetail == nil || plan.external == nil && p.restoreDetail == plan.saved) && a.commands.active == plan.execution && a.commands.activeTask == plan.task && a.taskBinding == plan.resources.binding
}
func (a *App) prepareHistoryInstallation(plan *historyReadPlan, result historyReadResult) historyInstallation {
	p := plan.page
	if result.failure == nil && !maps.Equal(p.folds, plan.read.Folds) {
		result.data.Graph = graph.BuildIndexed(result.data.Commits, p.folds)
	}
	next := historyInstallation{result: result, position: p.historyViewportPosition(), cursor: plan.selectedID, window: UIHistoryWindow{Start: p.historyStart, Loaded: len(result.data.Commits), HasMore: result.data.More, TotalKnown: result.data.Index.TotalKnown()}}
	if plan.more || plan.saved == nil {
		if next.position.Row >= 0 && next.position.Row < len(p.graph.Rows) {
			next.top = p.graph.Rows[next.position.Row].Commit.OID
		}
		next.cursor = historyGraphCursor(p)
	}
	if !plan.more || plan.replaceWindow {
		next.window.Start = plan.read.Query.Skip
		if result.next != nil {
			next.window.Start = result.data.Start
		}
	}
	if result.data.Index.TotalKnown() {
		next.window.Total = result.data.Index.Len()
	}
	return next
}
func (a *App) publishCommandHistoryResult(plan *historyReadPlan, result historyReadResult) bool {
	if !a.historyReadCurrent(plan) || plan.snapshot || plan.execution == nil || plan.task == nil {
		discardHistoryRead(plan)
		return false
	}
	e, p := plan.execution, plan.page
	if result.failure == nil && !result.data.Index.Matches(plan.repo, plan.read.Query) {
		p.historyJob.result, p.historyJob.completed = "failed", false
		e.fail("invalid_history_result", "历史结果与原请求不匹配")
		return false
	}
	next := a.prepareHistoryInstallation(plan, result)
	before := a.lifecycleValue(plan.owner, p, p.repo, "reading")
	after := before
	status := "ready"
	if result.failure != nil {
		status = "failed"
	}
	before.Operation, after.Operation = e.result.CommandID, e.result.CommandID
	after.Phase, after.Revision, after.Path = "body-"+status, "", ""
	body := commandKernelBody{Kind: "history", Status: status, Count: len(result.data.Commits)}
	guard := plan.task.kernel.guard
	fact := commandKernelEffect{Kind: "page.body." + status, Before: commandKernelTarget{Owner: guard.Owner, Lifecycle: &before}, After: commandKernelTarget{Owner: guard.Owner, Lifecycle: &after, Body: &body}}
	if result.failure == nil {
		fact.Before.HistoryWindow = historyWindow(p)
		fact.After.HistoryWindow = &next.window
	}
	effects := []commandKernelEffect{fact}
	if result.failure == nil && !plan.more && e.result.CommandID == "history.order" {
		old := readingConfiguration(p)
		ordered := old
		ordered.Order = plan.read.Query.Order
		configured := before
		configured.Phase = "configured"
		effects = append(effects, commandKernelEffect{Kind: "reading.configuration.applied",
			Before: commandKernelTarget{Owner: guard.Owner, Lifecycle: &before, Configuration: &old},
			After:  commandKernelTarget{Owner: guard.Owner, Lifecycle: &configured, Configuration: &ordered}})
	}
	var forward *undoCommand
	if result.failure == nil && plan.recordUndo {
		if e.undoProjection == nil || plan.beforeFilter == nil || plan.undoKind != "filter" && plan.undoKind != "scope" {
			e.fail("missing_undo_contract", "缺少原历史撤销发布合同")
			return false
		}
		applied := installedFilterState(plan.read.Query, plan.requestedFilter)
		if !sameFilterState(*plan.beforeFilter, applied) {
			forward = &undoCommand{kind: plan.undoKind, pageID: p.id, worktree: p.repo.Path, before: *plan.beforeFilter, after: applied}
		}
	}
	var inverse func()
	if e.undo != nil && !e.undo.applied && result.failure == nil {
		effect, move, err := a.prepareUndoHistoryPublication(e, p)
		if err != nil {
			e.fail("undo_failed", err.Error())
			return false
		}
		effects, inverse = append(effects, effect), move
	}
	var follow historyFollowup
	err := plan.task.kernel.commit(guard, effects, func() UIStateToken {
		if inverse != nil {
			installUndoHistoryState(e.undo)
		}
		follow = a.installHistoryResult(plan, next)
		if forward != nil {
			e.stageUndo(plan.owner, *forward)
		}
		if inverse != nil {
			inverse()
		}
		if e.lifecycle != nil {
			e.lifecycle.state = after
		}
		return a.uiStateToken()
	})
	if err != nil {
		e.fail("publication_failed", err.Error())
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
	if !a.historyReadCurrent(plan) || !plan.snapshot || plan.execution != nil || plan.task != nil || plan.recordUndo {
		discardHistoryRead(plan)
		return false
	}
	if result.failure == nil && !result.data.Index.Matches(plan.repo, plan.read.Query) {
		plan.page.historyJob.err = "历史快照结果与原请求不匹配"
		plan.page.historyJob.result, plan.page.historyJob.completed = "failed", false
		return false
	}
	if plan.external != nil && result.failure != nil {
		plan.owner.external.failed(plan.repo, result.failure)
		plan.page.externalDirty = true
		plan.page.restoreDetail = nil
		return false
	}
	next := a.prepareHistoryInstallation(plan, result)
	follow := a.installHistoryResult(plan, next)
	if plan.external != nil {
		plan.owner.external.failures = 0
		plan.page.externalDirty = false
	}
	if plan.external == nil {
		a.reconcileNavigationPage(plan.page, true)
	}
	if result.failure == nil {
		a.continueSnapshotHistoryResult(plan, follow)
	}
	return true
}

// Only the original history publication or a guarded location can replace
// the installed range. Keep drafts and failure/retry state separate.
func (p *page) installHistoryRange(q gitread.Query, index *gitread.HistoryIndex, scope filterState) {
	applied := installedFilterState(q, scope)
	p.query, p.historyIndex, p.appliedFilter = q, index, &applied
}

func (a *App) installHistoryResult(plan *historyReadPlan, next historyInstallation) (follow historyFollowup) {
	plan.installed = true
	if next.result.failure != nil {
		return
	}
	p := plan.page
	if !plan.continuing && !plan.live && plan.external == nil {
		stopHistoryDetailReads(p)
	}
	all, layout, can, snapshot, hasMore := next.result.data.Commits, next.result.data.Graph, next.result.data.Foldable, next.result.data.Index, next.result.data.More
	q, more, replaceWindow, advance := plan.read.Query, plan.more, plan.replaceWindow, plan.advance
	selectedID, restoredCommit := plan.selectedID, plan.restoredCommit
	position, top, cursor := next.position, next.top, next.cursor
	p.primaryReady = true
	if saved := p.restoreDetail; saved != nil {
		defer func() { restoreHistoryReading(p, *saved) }()
	}
	if !more || replaceWindow {
		p.historyStart = next.window.Start
		if plan.external != nil {
			p.historyStart = next.result.data.Start
			q.Skip = p.historyStart
		}
	}
	p.installHistoryRange(q, snapshot, plan.requestedFilter)
	if !plan.more || plan.replaceWindow || next.result.loadedFilter != nil {
		p.loadedFilter = next.result.loadedFilter
	}
	p.commits = all
	p.graph = layout
	p.canFold = can
	p.more = hasMore
	settleQuery(p, plan.queryAttempt, nil)
	if plan.external != nil {
		// Only replace the history projection. Installed file widgets, filtered tree
		// expansion, presentation and live inputs remain the exact same instances.
		p.row = -1
		for i, row := range p.graph.Rows {
			if row.Commit.OID == plan.saved.Commit {
				p.row = i
				if !row.Commit.SummaryOnly || p.commit.SummaryOnly || p.commit.OID != row.Commit.OID {
					p.commit = *row.Commit
				}
				break
			}
		}
		if v := plan.saved.Reading; v != nil {
			position := v.History
			for i, row := range p.graph.Rows {
				if row.Commit.OID == plan.saved.TopCommit {
					position.Row = i
					break
				}
			}
			p.restoreHistoryPosition(position)
		}
		if restoredCommit.Shallow && !p.commit.Shallow && p.selected.Len() == 1 && len(p.commit.Parents) > 0 && p.comparison.Old == "" {
			p.comparison.Old = p.commit.Parents[0]
			follow.needsFiles = true
		}
		return
	}
	if more {
		remapHistoryGraphCursor(p, cursor)

		for i, row := range p.graph.Rows {
			if row.Commit.OID == top {
				position.Row = i
				p.restoreHistoryPosition(position)
				break
			}
		}
		if plan.expansion != nil {
			follow.needsFiles = p.commit.OID != "" && p.commit.OID == plan.selectedID && p.selected.revision == plan.expansionSelection && !p.detailJob.busy && !p.fileJob.busy && !detailMatchesSnapshot(p)
			return
		}
	}
	if !more && !advance && plan.saved == nil && len(all) > 0 {
		if plan.record {
			// An explicit search resets horizontal graph reading without
			// discarding the file or the vertical history anchor.
			p.graphX = 0
			p.historyGraphReadingVersion++
		}
		return a.installHistoryReading(p, next, plan.refresh)
	}
	if !more {
		if plan.live {
			stopHistoryDetailReads(p)
		}
		p.graphX = 0
		p.historyGraphReadingVersion++
		p.selected.Clear()
		p.row, p.hiddenGraphCursor = -1, ""
		p.revealHistoryRow(0, ui.Start)
		if plan.external == nil {
			p.clearCommitDetailsState("选择提交查看详情")
		}
	}
	if advance {
		for i, row := range p.graph.Rows {
			if row.Commit.OID == selectedID {
				p.row = i
				break
			}
		}
		return
	}
	if p.restoreDetail != nil {
		saved := *p.restoreDetail
		p.restoreDetail = nil
		// Restore the detail and selection cleared above. Keep the query and
		// filter installed with the index: dynamic tips may have advanced
		// since the checkpoint, while fixed revisions already kept theirs.
		p.historyPageState.selected.replace(saved.Selected)
		p.comparison, p.currentPath = saved.Comparison, saved.CurrentPath
		p.restoreFile = saved.CurrentPath
		p.restoreReading = nil
		if saved.CurrentPath != "" {
			p.restoreReading = &saved
		}
		if saved.Commit != "" {
			p.commit = restoredCommit
			if len(saved.Selected) == 0 {
				p.selected.Add(saved.Commit)
			}
			for i, row := range p.graph.Rows {
				if row.Commit.OID == saved.Commit {
					p.commit = *row.Commit
					p.row = i
					p.revealHistoryRow(i, ui.Center)
					break
				}
			}
			if saved.TopCommit != "" {
				for i, row := range p.graph.Rows {
					if row.Commit.OID == saved.TopCommit {
						p.revealHistoryRow(i, ui.Start)
						break
					}
				}
			}
			follow.needsFiles = true
			return
		}
	}
	if len(all) == 0 && p.commit.OID == "" {
		p.clearCommitDetailsState("选择提交查看详情")
	}
	if len(all) > 0 && p.commit.OID == "" {
		chosen := all[0]
		for _, c := range all {
			if c.OID == selectedID {
				chosen = c
				break
			}
		}
		p.selected.Add(chosen.OID)
		for i, row := range p.graph.Rows {
			if row.Commit.OID == chosen.OID {
				p.row = i
				p.revealHistoryRow(i, ui.Center)
				break
			}
		}
		a.applySelectedCommitState(p, chosen)
		follow.chosenRecent, follow.needsFiles = &chosen, next.result.next == nil || chosen.SummaryOnly
	}
	return
}

func (a *App) installHistoryReading(p *page, next historyInstallation, refresh bool) historyFollowup {
	chosen := p.commits[0]
	selectedInWindow := 0
	for _, commit := range p.commits {
		if p.selected.Has(commit.OID) {
			selectedInWindow++
		}
		if commit.OID == p.commit.OID {
			chosen = commit
		}
	}
	sameTarget := chosen.OID == p.commit.OID && chosen.Shallow == p.commit.Shallow && slices.Equal(chosen.Parents, p.commit.Parents)
	ready := detailMatchesSnapshot(p) && !p.selectionPending && !p.fileListPartial &&
		(p.kind != "file" || !p.follow || slices.Equal(p.query.Tips, p.detailSnapshot.query.Tips))
	pair := refresh && chosen.OID == p.commit.OID && p.selected.Len() == 2 && p.explicitCommitComparison()
	if (sameTarget || pair) && p.selected.Has(chosen.OID) && p.selected.Len() <= 2 && selectedInWindow == p.selected.Len() {
		remapHistoryGraphCursor(p, next.cursor)
		if historyGraphCursor(p) == "" {
			remapHistoryGraphCursor(p, chosen.OID)
		}
		restoreHistoryReadingAnchor(p, next)
		keepDetail := !refresh && (ready || p.detailJob.busy || p.fileJob.busy || p.statsJob.busy)
		if !keepDetail && p.detailSnapshot != nil && detailFileBelongsToSelection(p) && !p.selectionPending {
			saved := capturePage(p)
			rememberDetail(p)
			p.restoreFile, p.restoreReading = saved.CurrentPath, &saved
		}
		// Freeze the last complete metadata before handing a summary to the
		// next read. A refresh must also reload same-OID, body-only changes.
		if refresh || !chosen.SummaryOnly || p.commit.SummaryOnly {
			p.commit = chosen
		}
		if keepDetail {
			return historyFollowup{}
		}
		if pair {
			p.comparisonEndpoints = [2]gitread.Commit{}
		}
		return historyFollowup{needsFiles: true}
	}
	if p.detailSnapshot != nil && detailFileBelongsToSelection(p) && !p.selectionPending {
		// Include the last live file filter, open directories and reader pose in
		// the frame that stays visible while the replacement selection is read.
		rememberDetail(p)
	}
	stopHistoryDetailReads(p)
	p.selected.replace([]string{chosen.OID})
	p.comparisonOnly = false
	p.comparisonInspection = nil
	remapHistoryGraphCursor(p, chosen.OID)
	if p.row >= 0 {
		p.revealHistoryRow(p.row, ui.Center)
	}
	a.applySelectedCommitState(p, chosen)
	p.selectionPending = true
	return historyFollowup{chosenRecent: &chosen, needsFiles: next.result.next == nil || chosen.SummaryOnly}
}

func restoreHistoryReadingAnchor(p *page, next historyInstallation) {
	for i, row := range p.graph.Rows {
		if row.Commit.OID == next.top {
			if i != next.position.Row {
				next.position.Row = i
				p.restoreHistoryPosition(next.position)
			}
			return
		}
	}
	if p.row >= 0 {
		p.revealHistoryRow(p.row, ui.Center)
	}
}

func (a *App) continueCommandHistoryResult(plan *historyReadPlan, follow historyFollowup) {
	if !plan.installed || plan.snapshot || plan.execution == nil || a.commands.active != plan.execution {
		return
	}
	s, p := plan.owner, plan.page
	if plan.record && !plan.more {
		a.rememberSearch(plan.repo, plan.recordValue)
	}
	if plan.recordPage {
		a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: p, Common: plan.repo.Identity(), Worktree: plan.repo.Path, Title: p.title})
	}
	if plan.advance {
		if err := a.stepHistory(plan.execution, s, p, 1); err != nil {
			plan.execution.fail("history_navigation_failed", err.Error())
		}
		return
	}
	if follow.chosenRecent != nil {
		a.recent(s, Bookmark{Kind: "commit", Target: follow.chosenRecent.OID, Label: follow.chosenRecent.Subject()})
	}
	if follow.needsFiles {
		a.readCommandDetail(plan.execution, p)
	}
}
func (a *App) continueSnapshotHistoryResult(plan *historyReadPlan, follow historyFollowup) {
	if plan.installed && plan.snapshot && plan.execution == nil && follow.needsFiles {
		a.readSnapshotHistoryDetail(plan)
	}
}
func discardHistoryRead(plan *historyReadPlan) {
	if plan != nil && !plan.installed && plan.page != nil && plan.page.historyJob.seq == plan.generation {
		plan.page.historyJob.result, plan.page.historyJob.completed, plan.page.historyJob.err = "canceled", false, ""
		if plan.external != nil {
			plan.page.externalDirty = true
			if plan.page.restoreDetail == plan.saved {
				plan.page.restoreDetail = nil
			}
		}
	}
}
