package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/detailread"
	"xggit/internal/feature"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

type detailReadKind uint8

const (
	detailChanges detailReadKind = iota + 1
	detailTree
	detailSide
	detailShallow
)

type detailReadPlan struct {
	external                 *externalPageRead
	reading                  *savedPage
	owner                    *session
	page                     *page
	repo                     *gitread.Repo
	guard                    cmdkernel.Guard
	execution                *cmdexec.Execution
	task                     *cmdexec.Task
	resources                taskResources
	job                      *cmdexec.Slot
	generation, selection    uint64
	snapshot, installed      bool
	kind                     detailReadKind
	sourceKey                string
	pendingMode, pendingSide *int
	readtarget.ReadingTarget
	mode, preview       int
	full                bool
	preserveOnFileError bool
	pair                bool
	files               detailread.FilesRequest
	treeRequest         detailread.TreeRequest
	mergeCache          *gitread.MergeChanges
	mergeStats          *gitread.PendingMerge
	treeKey             string
	whole               bool
	file                gitread.File
	endpoints           [2]gitread.Commit
}
type detailReadResult struct {
	workingBase           *workingReadingBase
	workingCounts         map[string]int
	complete              gitread.Commit
	firstOnly             bool
	statisticsError       string
	files                 []gitread.File
	directory             *directoryTree
	chosen                gitread.File
	content               *filecontent.Content
	failure, contentError error
	endpoints             [2]gitread.Commit
}

func (a *App) prepareDetailRead(p *page, e *cmdexec.Execution) (*detailReadPlan, error) {
	s := a.sessionForPage(p)
	if s == nil || p == nil || p.repo == nil {
		return nil, fmt.Errorf("详情读取缺少原页面")
	}
	guard := a.liveOpenPageGuard(s, p)
	if guard.PageIncarnation == 0 {
		return nil, fmt.Errorf("详情读取缺少已安装原页面")
	}
	// Admission has already selected this page. Retire earlier reading work
	// before freezing the applied target; its cleanup may consume only its own
	// pending mode/side pointer, never the newly admitted request.
	p.detailJob.Stop()
	p.statsJob.Stop()
	p.fileJob.Stop()
	p.treeJob.Stop()
	p.expandAllPending = false
	p.directoryLoading = ""
	modeChange := p.detail.next.mode != nil
	plan := &detailReadPlan{owner: s, page: p, repo: p.repo, guard: guard, execution: e, job: &p.detailJob, kind: detailChanges, sourceKey: fileBodyPoseKey(p), selection: p.selected.Revision(), pendingMode: p.detail.next.mode, pendingSide: p.detail.next.side, ReadingTarget: p.ReadingTarget, mode: requestedDetailMode(p), preview: p.preview, full: p.fullContext, preserveOnFileError: modeChange}
	plan.pair = p.explicitCommitComparison()
	if plan.pair {
		plan.endpoints = p.comparisonCommitPair()
	}
	path := p.detail.next.path
	if modeChange && path == "" {
		if other := p.savedOtherFilesMode(plan.mode); other != nil {
			path = other.Path
		}
	}
	plan.files = plan.ReadingTarget.ListRequest(plan.mode)
	plan.files.RestorePath, plan.files.ExactPath = path, modeChange
	if plan.SinglePath == "" {
		plan.files.FilterPath, plan.files.OnlyFile, plan.files.Follow = p.query.Path, p.kind == pagekind.File && p.onlyFile, p.follow
		plan.files.Tips = append([]string(nil), p.query.Tips...)
	}
	if missingShallowParent(p) {
		plan.kind = detailShallow
		return plan, nil
	}
	if plan.mode == 1 && !(plan.files.OnlyFile && plan.files.FilterPath != "") {
		plan.kind = detailTree
		plan.treeKey = treeKey(p)
		model := p.directoryCache[plan.treeKey]
		if model == nil {
			model = newDirectoryTree(plan.treeKey)
		}
		model = model.copy()
		chosen := path
		if chosen == "" {
			chosen = p.currentPath
		}
		plan.whole = p.fileOptions.Whole() || p.fileOptions.Flat()
		plan.treeRequest = detailread.TreeRequest{Revision: plan.Comparison.New, Path: chosen, Dirs: model.dirs, Full: model.full, FullLoaded: model.fullLoaded, Whole: plan.whole, ExactPath: modeChange}
		if plan.Comparison.Old != "" || plan.Comparison.Scope != "" {
			comparison := plan.Comparison
			plan.treeRequest.Comparison = &comparison
			if comparison.Scope == "" && model.comparison == comparison && model.statisticsError == "" {
				// Successful Changes requires immutable full OIDs for this scope.
				plan.treeRequest.CachedChanges = model.changes
			}
		}
	}
	return plan, nil
}
func (a *App) readCommandDetail(e *cmdexec.Execution, p *page) {
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil && selectionOf(e) == nil && undoOf(e) == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		a.error = "详情读取缺少正式执行合同"
		if e != nil && e.Kernel != nil {
			e.Fail("missing_detail_contract", a.error)
		}
		return
	}
	plan, err := a.prepareDetailRead(p, e)
	if err != nil {
		e.Fail("missing_detail_contract", err.Error())
		return
	}
	if _, live := plan.HeadScopedTarget(); live && e.Result.CommandID == "page.refresh" {
		saved := capturePage(p)
		plan.reading = &saved
	}
	plan.resources = a.repositoryTaskResources(e, &p.detailJob, p.repo)
	a.beginDetailRead(plan, a.commands.activeTask)
}
func (a *App) readRestoredDetail(origin *pageRestoreRead) {
	if origin == nil || !a.pageRestoreContinuationCurrent(origin) {
		a.error = "详情恢复缺少原快照读取合同"
		return
	}
	plan, err := a.prepareDetailRead(origin.page, origin.execution)
	if err != nil {
		a.error = err.Error()
		return
	}
	plan.snapshot = origin.execution == nil
	plan.resources = origin.resources
	a.beginDetailRead(plan, origin.task)
}
func (a *App) readSnapshotHistoryDetail(origin *historyReadPlan) {
	if origin == nil || origin.page == nil || origin.owner == nil || origin.resources.binding == nil || !origin.snapshot || !origin.installed || origin.execution != nil || origin.task != nil || a.commands.active != nil || a.commands.activeTask != nil || !origin.sourceCurrent() || origin.page.primaryJob.Seq != origin.generation || !origin.guard.Matches(a.liveOpenPageGuard(origin.owner, origin.page)) || a.taskBinding != origin.resources.binding {
		a.error = "历史详情缺少原快照安装合同"
		return
	}
	plan, err := a.prepareDetailRead(origin.page, nil)
	if err != nil {
		a.error = err.Error()
		return
	}
	plan.snapshot = true
	if origin.external != nil {
		plan.external = &externalPageRead{display: origin.external.display, key: externalPageKey(plan.owner, plan.page)}
	}
	plan.resources = origin.resources
	a.beginDetailRead(plan, nil)
}
func (a *App) readFileSide(e *cmdexec.Execution, p *page, v *readingTransitionIntent) {
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil || v == nil || lifecycleOf(e).reading != v || lifecycleOf(e).origin != p || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) || !v.matches(p) {
		if e != nil {
			e.Fail("missing_detail_contract", "文件版本缺少原阅读执行")
		}
		return
	}
	plan, err := a.prepareDetailRead(p, e)
	if err != nil {
		e.Fail("missing_detail_contract", err.Error())
		return
	}
	plan.kind, plan.job, plan.mode, plan.Side, plan.file, plan.preserveOnFileError = detailSide, &p.fileJob, v.mode, v.nextSide, p.file, true
	if plan.file.Path == "" {
		e.Fail("missing_detail_contract", "文件版本缺少实际文件目标")
		return
	}
	plan.resources = a.repositoryTaskResources(e, &p.fileJob, p.repo)
	a.beginDetailRead(plan, a.commands.activeTask)
}
func (a *App) beginDetailRead(plan *detailReadPlan, parent *cmdexec.Task) {
	if plan == nil || plan.owner == nil || plan.page == nil || plan.repo == nil || plan.job == nil || plan.guard.PageIncarnation == 0 || plan.guard.SourceEpoch == 0 || plan.sourceKey == "" || (plan.execution == nil) != plan.snapshot || plan.snapshot && parent != nil || plan.kind < detailChanges || plan.kind > detailShallow || plan.resources.binding == nil && plan.resources.err == nil && (plan.snapshot || plan.kind != detailShallow) {
		a.error = "详情读取缺少明确发布合同"
		return
	}
	p := plan.page
	stageMerge := plan.execution != nil && selectionOf(plan.execution) != nil && selectionOf(plan.execution).page == p
	localMerge := plan.kind == detailChanges && p.kind == pagekind.History && len(p.commit.Parents) > 1 &&
		p.selected.Len() == 1 && plan.mode == 0 && plan.Scope == "" && plan.files.RestorePath == "" && plan.repo.Endpoint.Host == ""
	if plan.mergeStats == nil && localMerge {
		if stageMerge && plan.owner.mergeChanges == nil {
			plan.owner.mergeChanges = &gitread.MergeChanges{}
		}
		plan.mergeCache = plan.owner.mergeChanges
	}
	if plan.kind != detailSide {
		if plan.kind == detailTree {
			p.directoryReadPaused = false
		}
	}
	selected := p.commit
	if plan.kind == detailShallow && !selected.SummaryOnly {
		plan.generation, plan.task = p.detailJob.Seq, parent
		p.detail.begin(p.detail.next, plan.generation)
		result := detailReadResult{}
		if plan.snapshot {
			a.installSnapshotDetailResult(plan, result)
		} else {
			a.publishCommandDetailResult(plan, result)
		}
		p.detail.stop(plan.generation)
		return
	}
	operation := "load-commit"
	if plan.mergeStats != nil {
		operation = "file-statistics"
	} else if plan.kind == detailTree {
		operation = "load-tree"
	} else if plan.kind == detailSide {
		operation = "select-file"
	}
	selection := detailread.Selection{File: plan.file}
	switch plan.kind {
	case detailChanges:
		files := plan.files
		selection.Changes = &files
	case detailTree:
		tree := plan.treeRequest
		selection.Tree = &tree
	}
	var mergeSelection context.Context
	if stageMerge {
		mergeSelection = plan.execution.Kernel.Ctx
	}
	reader, repo := a.fileReader(), plan.repo
	file := plan.FileRequest(plan.mode, plan.kind == detailSide)
	preserveOnFileError, key := plan.preserveOnFileError, plan.treeKey
	previous := plan.job.Seq
	a.runTask(plan.execution, parent, plan.job, plan.repo.Location(), operation, plan.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		readTarget := plan.ReadingTarget
		var base *workingReadingBase
		if plan.kind == detailSide {
			if err := readTarget.CheckWorkingFileBase(ctx, repo); err != nil {
				return nil, err
			}
		} else {
			var err error
			base, err = readWorkingBase(ctx, repo, readTarget, selected)
			if err != nil {
				return nil, err
			}
			if base != nil {
				readTarget = base.target
				file.Comparison, file.Scope = readTarget.Comparison, readTarget.Scope
				if selection.Changes != nil {
					selection.Changes.Comparison, selection.Changes.Scope = file.Comparison, file.Scope
				}
				if selection.Tree != nil {
					selection.Tree.Comparison = &file.Comparison
					selection.Tree.Revision = file.Comparison.New
				}
			}
		}
		var full gitread.Commit
		var read filecontent.Selected
		if selected.SummaryOnly && !plan.pair && base == nil {
			var err error
			full, err = repo.CompleteCommit(ctx, selected)
			if err == nil && (!slices.Equal(full.Parents, selected.Parents) || full.Shallow != selected.Shallow) {
				// The comparison was admitted against these exact parents. Never
				// publish a new commit next to a diff prepared for the old graph.
				err = fmt.Errorf("提交父关系已变化，请刷新历史")
				full = gitread.Commit{}
			}
			if err != nil {
				read.Failure = err
			}
		}
		var pending *gitread.PendingMerge
		switch {
		case read.Failure != nil || plan.kind == detailShallow:
		case plan.mergeStats.NeedsPaths():
			read.Selection.Files, pending, read.Failure = plan.mergeStats.Expand(ctx, repo, file.Comparison)
		case plan.mergeStats != nil:
			read.Selection.Files, read.Failure = plan.mergeCache.Complete(ctx, repo, file.Comparison, plan.mergeStats)
		case plan.mergeCache != nil:
			read, pending = reader.SelectMerge(ctx, repo, plan.mergeCache, selection, file, mergeSelection)
		default:
			read = reader.Select(ctx, repo, selection, file)
		}
		data := read.Selection
		result := detailReadResult{workingBase: base, complete: full, firstOnly: pending.NeedsPaths(), failure: read.Failure, contentError: read.ContentError, content: read.Content, files: data.Files, chosen: data.File, statisticsError: data.StatisticsError}
		if plan.kind == detailChanges && readTarget.Comparison.Scope != "" && readTarget.Scope != "" && read.Failure == nil {
			countsFor := readTarget.Comparison
			countsFor.Scope = readTarget.Scope
			result.workingCounts = detailread.WorkingCounts(ctx, repo, countsFor, data.Files)
		}
		if plan.pair && read.Failure == nil {
			result.endpoints = readComparisonCommitPair(ctx, repo, plan.Comparison, plan.endpoints)
		}
		if tree := data.Tree; tree != nil {
			result.directory = &directoryTree{key: key, comparison: file.Comparison, changes: tree.Changes, statisticsError: tree.StatisticsError, dirs: tree.Dirs, failed: map[string]string{}, full: tree.Full, fullLoaded: tree.FullLoaded}
		}
		if preserveOnFileError && result.contentError != nil {
			result.failure = result.contentError
		}
		if _, live := readTarget.HeadScopedTarget(); live {
			if err := repo.CheckReadHead(ctx); err != nil {
				return nil, err
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return func() {
			if plan.snapshot {
				a.installSnapshotDetailResult(plan, result)
			} else if published := a.publishCommandDetailResult(plan, result); published && pending != nil && result.failure == nil && result.contentError == nil {
				fill := *plan
				fill.installed = false
				fill.mergeStats = pending
				fill.job = &p.statsJob
				a.beginDetailRead(&fill, plan.task)
			}
			if plan.job == &p.detailJob {
				p.detail.stop(plan.generation)
			}
		}, result.failure
	})
	if plan.job.Seq == previous {
		return // Not admitted: another read may still own the job.
	}
	plan.generation, plan.task = plan.job.Seq, plan.job.Command
	if plan.job == &p.detailJob {
		p.detail.begin(p.detail.next, plan.generation)
		if !plan.job.Busy {
			p.detail.stop(plan.generation)
			return
		}
		plan.job.OnResult = func(err error) {
			if err != nil {
				p.detail.stop(plan.generation)
			}
			if plan.external != nil && errors.Is(err, gitread.ErrReadHeadChanged) && a.detailReadCurrent(plan) {
				p.externalDirty, p.refreshPending = false, true
			}
		}
	}
	if plan.mergeStats != nil && plan.job.Busy {
		plan.job.OnResult = func(err error) {
			if err != nil && plan.job.Seq == plan.generation && p.Comparison == plan.Comparison && p.selected.Revision() == plan.selection {
				p.fileStatisticsError = err.Error()
			}
		}
	}
}
func (a *App) detailReadCurrent(plan *detailReadPlan) bool {
	if plan == nil || plan.installed || a.closing || plan.owner == nil || plan.page == nil || plan.job == nil || plan.generation == 0 || (plan.kind != detailShallow || plan.snapshot) && plan.resources.binding == nil {
		return false
	}
	p := plan.page
	// A shallow-boundary notice is a synchronous root publication with no
	// executor or scheduler callback. Task and snapshot ports still require the
	// exact binding installed by their original completion.
	direct := plan.kind == detailShallow && !plan.snapshot && plan.task == nil
	poseCurrent := fileBodyPoseKey(p) == plan.sourceKey && p.detail.next.mode == plan.pendingMode && p.detail.next.side == plan.pendingSide && p.fullContext == plan.full
	if plan.mergeStats != nil {
		poseCurrent = plan.mode == p.mode && p.detail.next.mode == nil && plan.execution != nil && selectionOf(plan.execution) != nil && plan.job == &p.statsJob
	}
	owned := plan.job != &p.detailJob || p.detail.owns(plan.generation)
	return owned && a.externalPageReadCurrent(plan.external, plan.owner, p) && readtarget.SameComparison(p.repo, plan.repo, plan.Comparison, plan.Scope) && plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p)) && plan.job.Seq == plan.generation && poseCurrent && p.selected.Revision() == plan.selection && a.commands.active == plan.execution && a.commands.activeTask == plan.task && (direct || a.taskBinding == plan.resources.binding)
}
func (a *App) detailResultMatches(plan *detailReadPlan, result detailReadResult) bool {
	if result.failure != nil {
		return true
	}
	if plan.kind == detailTree && (result.directory == nil || result.directory.key != plan.treeKey) {
		return false
	}
	if plan.kind == detailSide && result.chosen != plan.file {
		return false
	}
	target := plan.ReadingTarget
	if base := result.workingBase; base != nil {
		if !target.SameHeadScopedTarget(base.target) || base.target.Comparison.Old != plan.repo.WorkingBase() || base.commit.OID != plan.repo.Head {
			return false
		}
		target = base.target
	}
	if result.content != nil {
		revision, path := fileSource(plan.repo, target.Comparison, result.chosen, target.Scope, plan.Side)
		if result.content.Repo != plan.repo || result.content.Binding != plan.resources.binding || result.content.Revision != revision || result.content.Path != path {
			return false
		}
	}
	return result.chosen.Path == "" || result.content != nil || result.contentError != nil
}
func (a *App) publishCommandDetailResult(plan *detailReadPlan, result detailReadResult) bool {
	if !a.detailReadCurrent(plan) || plan.snapshot || plan.execution == nil {
		discardDetailRead(plan)
		return false
	}
	e, p := plan.execution, plan.page
	if !a.detailResultMatches(plan, result) {
		plan.job.Result, plan.job.Completed = "failed", false
		e.Fail("invalid_detail_result", "详情结果与原请求不匹配")
		return false
	}
	if plan.mergeStats == nil && (result.failure == nil || plan.kind != detailSide && plan.pendingMode == nil) && !a.allowCommentPublication(plan.owner, p) {
		if lifecycleOf(e) != nil && lifecycleOf(e).reading != nil {
			lifecycleOf(e).reading.clearPending(p)
		}
		return false
	}
	status, kind := "ready", "history.detail.ready"
	if result.failure != nil {
		status, kind = "failed", "history.detail.failed"
	} else if result.contentError != nil {
		status, kind = "content-failed", "history.detail.content-failed"
	}
	guard := e.Kernel.Guard
	if plan.task != nil {
		guard = plan.task.Kernel.Guard
	}
	var fact cmdkernel.Effect
	var lifecycle *feature.LifecycleSummary
	if lifecycleOf(e) != nil && lifecycleOf(e).reading != nil && lifecycleOf(e).origin == p {
		before := readingValue(p)
		after := before
		name := "reading.failed"
		if result.failure == nil {
			name = "reading.applied"
			after = readingSummary{Mode: detailModeName(plan.mode), Side: fileSideName(plan.Scope, plan.Side), Path: result.chosen.Path}
			if result.chosen.Path != "" {
				after.SourceRevision, after.SourcePath = fileSource(plan.repo, plan.Comparison, result.chosen, plan.Scope, plan.Side)
			}
		} else {
			after.PendingMode, after.PendingSide = "", ""
		}
		fact = cmdkernel.Effect{Kind: name, Before: cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{readingFact.Of(&before)}}, After: cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{readingFact.Of(&after)}}}
	} else if selectionOf(e) != nil && selectionOf(e).page == p {
		before := a.historyTarget(selectionOf(e).owner, p)
		before.Path = p.currentPath
		after := selectionOf(e).target.Clone()
		after.Path = result.chosen.Path
		if plan.mergeStats != nil {
			after.Path = p.currentPath
			kind = "history.detail.statistics." + status
			if plan.mergeStats.NeedsPaths() {
				kind = "history.detail.paths." + status
			}
		}
		fact = cmdkernel.Effect{Kind: kind, Before: before, After: after}
	} else {
		if lifecycleOf(e) == nil && undoOf(e) == nil {
			e.Fail("missing_detail_contract", "详情缺少业务发布合同")
			return false
		}
		before := a.lifecycleValue(plan.owner, p, plan.repo, "reading")
		after := before
		before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
		after.Phase, after.Revision, after.Path = "body-"+status, plan.Comparison.New, result.chosen.Path
		body := bodySummary{Kind: "detail", Status: status, Revision: plan.Comparison.New, Path: result.chosen.Path}
		fact = cmdkernel.Effect{Kind: "page.body." + status, Before: cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after), bodyFact.Of(&body)}}}
		lifecycle = &after
	}
	swap := func() cmdkernel.StateToken {
		a.installDetailResult(plan, result)
		if lifecycle != nil && lifecycleOf(e) != nil {
			lifecycleOf(e).state = *lifecycle
		}
		return a.uiStateToken()
	}
	var err error
	if plan.task != nil {
		err = plan.task.Kernel.Commit(guard, []cmdkernel.Effect{fact}, swap)
	} else {
		// The concrete plan already checks the original page incarnation.
		// Application roots (for example Back across pages/worktrees) retain
		// their admitted root guard rather than being rebound to that page.
		err = e.Kernel.Commit(guard, []cmdkernel.Effect{fact}, swap)
	}
	if err != nil {
		e.Fail("publication_failed", err.Error())
		return false
	}
	if result.failure == nil && result.contentError != nil {
		a.commandContentFailure(result.contentError)
	}
	if result.failure == nil && result.contentError == nil && selectionOf(e) == nil && plan.kind == detailChanges {
		a.rememberExplicitComparison(p)
	}
	return true
}
func (a *App) installSnapshotDetailResult(plan *detailReadPlan, result detailReadResult) bool {
	if !a.detailReadCurrent(plan) || !plan.snapshot || plan.execution != nil || plan.task != nil {
		discardDetailRead(plan)
		return false
	}
	if !a.detailResultMatches(plan, result) {
		plan.job.Result, plan.job.Completed, plan.job.Err = "failed", false, "详情快照结果与请求不匹配"
		return false
	}
	if plan.external != nil && result.failure != nil {
		plan.owner.externalFailed(plan.repo, result.failure)
		plan.page.externalDirty = true
		return false
	}
	if !a.allowCommentPublication(plan.owner, plan.page) {
		plan.job.Result, plan.job.Completed = "input_blocked", false
		if plan.external != nil {
			plan.page.externalDirty = true
		}
		return false
	}
	a.installDetailResult(plan, result)
	if plan.external != nil {
		plan.owner.external = plan.owner.external.Settled()
		plan.page.externalDirty = false
		if v := plan.reading; v != nil && v.Reading != nil {
			plan.page.restoreFilesPosition(v.Reading.Files, v.Reading.FilesAnchor)
		}
		plan.page.dropReading()
	}
	if plan.external == nil {
		a.reconcileNavigationPage(plan.page, true)
	}
	return true
}
func (a *App) installDetailResult(plan *detailReadPlan, result detailReadResult) {
	plan.installed = true
	p := plan.page
	if p.commit.SummaryOnly {
		if result.complete.OID == p.commit.OID {
			p.pageState = p.withCommit(result.complete)
		}
		for _, co := range result.endpoints {
			if co.OID == p.commit.OID && !co.SummaryOnly {
				p.pageState = p.withCommit(co)
			}
		}
	}
	if plan.mergeStats != nil {
		if result.failure != nil {
			p.fileStatisticsError = result.failure.Error()
			return
		}
		if plan.mergeStats.NeedsPaths() {
			p.files, p.fileListPartial = result.files, false
			if len(p.files) > 0 && p.files[0].Path == p.currentPath {
				p.files[0].Stats = p.file.Stats
			}
			p.buildTree()
			rememberDetail(p)
			return
		}
		// Keep the active file, tree filter, reading pose and any later file selection.
		p.files = slices.Clone(p.files)
		p.fileMap = maps.Clone(p.fileMap)
		for i, f := range result.files {
			if i >= len(p.files) || p.files[i].Path != f.Path {
				continue
			}
			if p.files[i].Stats != nil {
				continue
			}
			p.files[i].Stats = f.Stats
			if shown, ok := p.fileMap[f.Path]; ok {
				shown.Stats = f.Stats
				p.fileMap[f.Path] = shown
			}
			if p.currentPath == f.Path {
				file := p.file
				file.Stats = f.Stats
				p.pageState = p.withFile(file)
			}
		}
		p.fileStatsProjection++
		p.fileStatisticsError = ""
		rememberDetail(p)
		return
	}
	if result.failure != nil {
		if plan.kind == detailSide {
			p.detail.next.side = nil
		} else if plan.pendingMode != nil {
			p.detail.clear()
		} else if plan.kind != detailSide {
			if plan.kind == detailTree {
				p.directory = nil
			}
			p.fileListPartial = false
			p.files, p.roots, p.children, p.fileMap, p.treeLabels = nil, nil, nil, nil, nil
			if plan.kind != detailTree {
				p.resetFilesReading()
			}
			p.detail.shown = nil
			p.retargetDetail(false)
			setFileIdentity(p, gitread.File{})
		}
		p.detail.next.selected = false
		return
	}
	if plan.kind != detailSide {
		p.fileListPartial = result.firstOnly
	}
	if base := result.workingBase; base != nil {
		// Install the applied comparison and both projected identities in the
		// same publication that installs the renamed file list and its body.
		p.installTarget(base.target)
		p.pageState = p.withCommit(base.commit)
	}
	if plan.reading != nil {
		p.detail.next.reading = plan.reading
		defer p.dropReading()
	}
	p.installComparisonEndpoints(result.endpoints)
	installIdentity := setFileIdentity
	if plan.pendingMode != nil {
		if saved := p.changeFilesMode(plan.mode); saved != nil {
			installIdentity = func(p *page, f gitread.File) {
				p.restoreFilesPosition(decodeUiListPosition(saved.Position), saved.Anchor)
				installFileIdentity(p, f)
			}
		}
	}
	waiting := p.detail.next
	if plan.job == &p.detailJob {
		p.detail.clear()
		if plan.kind == detailShallow || result.chosen.Path != "" {
			p.detail.next.reading = waiting.reading // Used once the file is shown.
		}
	}
	switch plan.kind {
	case detailShallow:
		p.detail.next.path = waiting.path // No file was read; keep it for a later one.
		p.pageState = p.withMode(plan.mode)
		p.detailJob.Err, p.fileJob.Err, p.treeJob.Err = "", "", ""
		p.directory, p.files, p.roots, p.children, p.fileMap = nil, nil, nil, nil, nil
		setFileIdentity(p, gitread.File{})
		p.message = "浅克隆边界：父提交不在本地，无法计算此提交的变更；可查看文件树"
	case detailChanges:
		p.pageState, p.directory = p.withMode(plan.mode), nil
		p.workingCounts = result.workingCounts
		p.fileStatisticsError = result.statisticsError
		p.resetFilesReading()
		p.installReadingList(result.files)
		p.fileJob.Err = ""
		installIdentity(p, result.chosen)
		if result.content != nil {
			a.installFileContent(p, result.content)
		}
		if result.contentError != nil {
			p.fileJob.Err = result.contentError.Error()
		}
		if len(result.files) == 0 {
			p.message = "此范围没有文件改动"
		} else if result.chosen.Path == "" {
			p.message = "当前文件在此视图中不可见"
		}
	case detailTree:
		p.pageState = p.withMode(1).withSide(plan.Side)
		p.fileOptions = p.fileOptions.WithWhole(plan.whole)
		p.publishDirectory(result.directory)
		installIdentity(p, result.chosen)
		if result.chosen.Path == "" {
			p.pageState = p.withPreview(1)
			p.message = "选择文件查看内容"
			if plan.pendingMode != nil && plan.treeRequest.Path != "" {
				p.message = "当前文件在此视图中不可见"
			}
		}
		p.fileJob.Err = ""
		if result.content != nil {
			a.installFileContent(p, result.content)
		}
		if result.contentError != nil {
			p.fileJob.Err = result.contentError.Error()
		}
	case detailSide:
		p.pageState, p.detail.next.side = p.withSide(plan.Side), nil
		setFileIdentity(p, result.chosen)
		a.installFileContent(p, result.content)
		if plan.preview == 1 && p.hasSource() {
			p.pageState = p.withPreview(1)
		}
		if plan.preview == 2 && renderedPreviewAvailable(p) {
			p.pageState = p.withPreview(2)
		}
	}
	rememberDetail(p)
}
func discardDetailRead(plan *detailReadPlan) {
	if plan != nil && !plan.installed && plan.job != nil && plan.job.Seq == plan.generation {
		plan.job.Result, plan.job.Completed, plan.job.Err = "canceled", false, ""
		if plan.external != nil {
			plan.page.externalDirty = true
		}
	}
}
