package app

// Cross-feature coordination. Publish a detail read only for the original repository,
// selection and task.

import (
	"context"
	"errors"
	"fmt"
	"xggit/internal/feature/detail"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"

	"xggit/internal/feature"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/files"

	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

const (
	detailChanges = detail.Changes
	detailTree    = detail.Tree
	detailSide    = detail.Side
	detailShallow = detail.Shallow
)

type detailReadPlan struct {
	external              *externalPageRead
	reading               *savedPage
	owner                 *session
	page                  *page
	repo                  *gitread.Repo
	guard                 cmdkernel.Guard
	execution             *cmdexec.Execution
	task                  *cmdexec.Task
	resources             taskResources
	job                   *cmdexec.Slot
	generation, selection uint64
	snapshot, installed   bool

	sourceKey                string
	pendingMode, pendingSide *int
	detail.Read
}
type detailReadResult struct {
	detail.Result
	directory *files.Directory
	endpoints [2]gitread.Commit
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
	p.stopFileRead()
	p.stopTreeRead()
	p.installFilesState(p.files.Stopped())
	modeChange := p.detail.Next().Mode != nil
	plan := &detailReadPlan{owner: s, page: p, repo: p.repo, guard: guard, execution: e, job: &p.detailJob, sourceKey: fileBodyPoseKey(p), selection: p.timeline.Selected().Revision(), pendingMode: p.detail.Next().Mode, pendingSide: p.detail.Next().Side, Read: detail.Read{Kind: detail.Changes, ReadingTarget: p.ReadingTarget(), Mode: requestedDetailMode(p), Preview: p.Preview(), Full: p.fileBody.Full(), PreserveOnFileError: modeChange}}
	plan.Pair = p.comparison().Explicit()
	if plan.Pair {
		plan.Endpoints = p.comparison().Commits()
	}
	path := p.detail.Next().Path
	if modeChange && path == "" {
		if other := p.files.Left(plan.Mode, p.Comparison()); other != nil {
			path = other.Path
		}
	}
	plan.Read = plan.Read.ForList(detail.List{Path: path, Changing: modeChange, Filter: p.timeline.Criteria().Path, Only: p.Kind() == pagekind.File && p.OnlyFile(), Follow: p.timeline.Follow(), Tips: p.timeline.Tips(), Shallow: missingShallowParent(p)})
	if plan.Kind == detailTree {
		key := treeKey(p)
		known := p.files.Kept(key).Read()
		plan.Read = plan.Read.ForTree(key, p.CurrentPath(), p.files.Options().Whole() || p.files.Options().Flat(), detail.TreeCache(known))
	}
	return plan, nil
}

func (a *App) readRestoredDetail(origin *pageRestoreRead) {
	if origin == nil || !a.pageRestoreContinuationCurrent(origin) {
		a.reportError("详情恢复缺少原快照读取合同")
		return
	}
	plan, err := a.prepareDetailRead(origin.page, origin.execution)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	plan.snapshot = origin.execution == nil
	plan.resources = origin.resources
	a.beginDetailRead(plan, origin.task)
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
	plan.job, plan.Read = p.fileReadSlot(), plan.Read.ForSide(v.change.Mode(), v.nextSide, p.File())
	if plan.File.Path == "" {
		e.Fail("missing_detail_contract", "文件版本缺少实际文件目标")
		return
	}
	plan.resources = a.repositoryTaskResources(e, p.fileReadSlot(), p.repo)
	a.beginDetailRead(plan, a.commands.activeTask)
}
func (a *App) beginDetailRead(plan *detailReadPlan, parent *cmdexec.Task) {
	if plan == nil || plan.owner == nil || plan.page == nil || plan.repo == nil || plan.job == nil || plan.guard.PageIncarnation == 0 || plan.guard.SourceEpoch == 0 || plan.sourceKey == "" || (plan.execution == nil) != plan.snapshot || plan.snapshot && parent != nil || plan.Kind < detailChanges || plan.Kind > detailShallow || plan.resources.binding == nil && plan.resources.err == nil && (plan.snapshot || plan.Kind != detailShallow) {
		a.reportError("详情读取缺少明确发布合同")
		return
	}
	p := plan.page
	stageMerge := plan.execution != nil && selectedPage(plan.execution) == p
	localMerge := plan.Kind == detailChanges && p.Kind() == pagekind.History && p.ParentCount() > 1 &&
		p.timeline.Selected().Len() == 1 && plan.Mode == 0 && plan.Scope == "" && plan.ListRequest.RestorePath == "" && plan.repo.Endpoint.Host == ""
	if plan.MergeStats == nil && localMerge {
		if stageMerge && plan.owner.mergeChanges == nil {
			plan.owner.mergeChanges = &gitread.MergeChanges{}
		}
		plan.MergeCache = plan.owner.mergeChanges
	}
	if plan.Kind != detailSide {
		if plan.Kind == detailTree {
			p.installFilesState(p.files.Resumed())
		}
	}
	selected := p.Commit()
	if plan.Kind == detailShallow && !selected.SummaryOnly {
		plan.generation, plan.task = p.detailJob.Seq, parent
		p.installPendingDetail(p.detail.Begin(p.detail.Next(), plan.generation))
		result := detailReadResult{}
		if plan.snapshot {
			a.installSnapshotDetailResult(plan, result)
		} else {
			a.publishCommandDetailResult(plan, result)
		}
		p.installPendingDetail(p.detail.Stop(plan.generation))
		return
	}
	input := plan.Read
	operation := input.Operation()
	var mergeSelection context.Context
	if stageMerge {
		mergeSelection = plan.execution.Kernel.Ctx
	}
	reader, repo := a.fileReader(), plan.repo
	previous := plan.job.Seq
	a.runTask(plan.execution, parent, plan.job, plan.repo.Location(), operation, plan.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		data, pending, err := input.Load(ctx, repo, reader, selected, mergeSelection)
		if err != nil {
			return nil, err
		}
		result := detailReadResult{Result: data}
		if input.Pair && result.Failure == nil {
			result.endpoints = compare.ReadEnds(ctx, repo, input.Comparison, input.Endpoints)
		}
		if tree := result.Tree; tree != nil {
			result.directory = files.NewDirectory(files.Read{Key: input.TreeKey, Comparison: result.Applied.Comparison, Changes: tree.Changes, StatisticsError: tree.StatisticsError, Folders: tree.Dirs, All: tree.Full, Whole: tree.FullLoaded})
		}
		result.Result = input.KeepPrior(result.Result)
		if err := result.Verified(ctx, repo); err != nil {
			return nil, err
		}
		return func() {
			if plan.snapshot {
				a.installSnapshotDetailResult(plan, result)
			} else if published := a.publishCommandDetailResult(plan, result); published && pending != nil && result.Failure == nil && result.ContentError == nil {
				fill := *plan
				fill.installed = false
				fill.MergeStats = pending
				fill.job = &p.statsJob
				a.beginDetailRead(&fill, plan.task)
			}
			if plan.job == &p.detailJob {
				p.installPendingDetail(p.detail.Stop(plan.generation))
			}
		}, result.Failure
	})
	if plan.job.Seq == previous {
		return // Not admitted: another read may still own the job.
	}
	plan.generation, plan.task = plan.job.Seq, plan.job.Command
	if plan.job == &p.detailJob {
		p.installPendingDetail(p.detail.Begin(p.detail.Next(), plan.generation))
		if !plan.job.Busy {
			p.installPendingDetail(p.detail.Stop(plan.generation))
			return
		}
		plan.job.Observe(func(err error) {
			if err != nil {
				p.installPendingDetail(p.detail.Stop(plan.generation))
			}
			if plan.external != nil && errors.Is(err, gitread.ErrReadHeadChanged) && a.detailReadCurrent(plan) {
				p.retryChangedHead()
			}
		})
	}
	if plan.MergeStats != nil && plan.job.Busy {
		plan.job.Observe(func(err error) {
			if err != nil && plan.job.Seq == plan.generation && p.Comparison() == plan.Comparison && p.timeline.Selected().Revision() == plan.selection {
				p.installFilesState(p.files.WithStatisticsError(err.Error()))
			}
		})
	}
}
func (a *App) detailReadCurrent(plan *detailReadPlan) bool {
	if plan == nil || plan.installed || a.closing || plan.owner == nil || plan.page == nil || plan.job == nil || plan.generation == 0 || (plan.Kind != detailShallow || plan.snapshot) && plan.resources.binding == nil {
		return false
	}
	p := plan.page
	// A shallow-boundary notice is a synchronous root publication with no
	// executor or scheduler callback. Task and snapshot ports still require the
	// exact binding installed by their original completion.
	direct := plan.Kind == detailShallow && !plan.snapshot && plan.task == nil
	poseCurrent := fileBodyPoseKey(p) == plan.sourceKey && p.detail.Next().Mode == plan.pendingMode && p.detail.Next().Side == plan.pendingSide && p.fileBody.Full() == plan.Full
	if plan.MergeStats != nil {
		poseCurrent = plan.Mode == p.Mode() && p.detail.Next().Mode == nil && plan.execution != nil && selectsHistory(plan.execution) && plan.job == &p.statsJob
	}
	owned := plan.job != &p.detailJob || p.detail.Owns(plan.generation)
	return owned && a.externalPageReadCurrent(plan.external, plan.owner, p) && readtarget.SameComparison(p.repo, plan.repo, plan.Comparison, plan.Scope) && plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p)) && plan.job.Seq == plan.generation && poseCurrent && p.timeline.Selected().Revision() == plan.selection && a.commands.active == plan.execution && a.commands.activeTask == plan.task && (direct || a.taskBinding == plan.resources.binding)
}
func (a *App) detailResultMatches(plan *detailReadPlan, result detailReadResult) bool {
	return plan.Read.Matches(plan.repo, plan.resources.binding, result.Result, result.directory != nil && result.directory.Key() == plan.TreeKey)
}

func (a *App) publishCommandDetailResult(plan *detailReadPlan, result detailReadResult) bool {
	if !a.detailReadCurrent(plan) || plan.snapshot || plan.execution == nil {
		discardDetailRead(plan)
		return false
	}
	e, p := plan.execution, plan.page
	if !a.detailResultMatches(plan, result) {
		plan.job.Invalidate("failed")
		e.Fail("invalid_detail_result", "详情结果与原请求不匹配")
		return false
	}
	if plan.MergeStats == nil && (result.Failure == nil || plan.Kind != detailSide && plan.pendingMode == nil) && !a.allowCommentPublication(plan.owner, p) {
		if lifecycleOf(e) != nil && lifecycleOf(e).reading != nil {
			lifecycleOf(e).reading.clearPending(p)
		}
		return false
	}
	status := result.Status()
	kind := "history.detail." + status
	guard := e.Kernel.Guard
	if plan.task != nil {
		guard = plan.task.Kernel.Guard
	}
	var fact cmdkernel.Effect
	var lifecycle *feature.LifecycleSummary
	if lifecycleOf(e) != nil && lifecycleOf(e).reading != nil && lifecycleOf(e).origin == p {
		fact = plan.Read.Effect(plan.repo, guard.Owner, readingValue(p), result.Result)
	} else if selectedPage(e) == p {
		before, after := a.selectionTargets(e)
		before.Path = p.CurrentPath()
		after.Path = result.SelectedFile.Path
		if plan.MergeStats != nil {
			after.Path = p.CurrentPath()
			kind = "history.detail.statistics." + status
			if plan.MergeStats.NeedsPaths() {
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
		after.Phase, after.Revision, after.Path = "body-"+status, plan.Comparison.New, result.SelectedFile.Path
		body := bodySummary{Kind: "detail", Status: status, Revision: plan.Comparison.New, Path: result.SelectedFile.Path}
		fact = cmdkernel.Effect{Kind: "page.body." + status, Before: cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after), feature.BodyFact.Of(&body)}}}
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
	if result.Failure == nil && result.ContentError != nil {
		a.commandContentFailure(result.ContentError)
	}
	if result.Failure == nil && result.ContentError == nil && !selectsHistory(e) && plan.Kind == detailChanges {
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
		plan.job.SetOutcome("failed", false, "详情快照结果与请求不匹配")
		return false
	}
	if plan.external != nil && result.Failure != nil {
		plan.owner.externalFailed(plan.repo, result.Failure)
		plan.page.retryExternalRead()
		return false
	}
	if !a.allowCommentPublication(plan.owner, plan.page) {
		plan.job.Invalidate("input_blocked")
		if plan.external != nil {
			plan.page.retryExternalRead()
		}
		return false
	}
	a.installDetailResult(plan, result)
	if plan.external != nil {
		plan.owner.settleExternalRead(plan.page)
		if v := plan.reading; v != nil && v.Reading != nil {
			plan.page.installFilesState(plan.page.files.MovedTo(v.Reading.Files, v.Reading.FilesAnchor))
		}
		plan.page.installPendingDetail(plan.page.detail.DropReading())
	}
	if plan.external == nil {
		a.reconcileNavigationPage(plan.page, true)
	}
	return true
}
func (a *App) installDetailResult(plan *detailReadPlan, result detailReadResult) {
	plan.installed = true
	p := plan.page
	if p.SummaryOnly() {
		if result.Complete.OID == p.CommitID() {
			p.installPageState(p.WithCommit(result.Complete))
		}
		for _, co := range result.endpoints {
			if co.OID == p.CommitID() && !co.SummaryOnly {
				p.installPageState(p.WithCommit(co))
			}
		}
	}
	if plan.MergeStats != nil {
		if result.Failure != nil {
			p.installFilesState(p.files.WithStatisticsError(result.Failure.Error()))
			return
		}
		if plan.MergeStats.NeedsPaths() {
			if len(result.Files) > 0 && result.Files[0].Path == p.CurrentPath() {
				result.Files[0].Stats = p.File().Stats
			}
			p.installFilesState(p.listedFiles().WithPartial(false).WithFiles(result.Files, p.Mode() == 1))
			rememberDetail(p)
			return
		}
		// Keep the active file, tree filter, reading pose and any later file selection.
		list, stats := p.files.WithCounts(result.Files, p.CurrentPath())
		p.installFilesState(list)
		if stats != nil {
			file := p.File()
			file.Stats = stats
			p.installPageState(p.WithFile(file))
		}
		rememberDetail(p)
		return
	}
	if result.Failure != nil {
		if plan.Kind == detailSide {
			p.installPendingDetail(p.detail.ClearSide())
		} else if plan.pendingMode != nil {
			p.installPendingDetail(p.detail.Clear())
		} else if plan.Kind != detailSide {
			list := p.files.WithPartial(false).Emptied()
			if plan.Kind == detailTree {
				list = list.WithoutDirectory()
			} else {
				list = list.Reset()
			}
			p.installFilesState(list)
			p.detail.shown = nil
			p.installPendingDetail(p.detail.Retarget(false))
			setFileIdentity(p, gitread.File{})
		}
		p.installPendingDetail(p.detail.ExpectSelection(false))
		return
	}
	if plan.Kind != detailSide {
		p.installFilesState(p.files.WithPartial(result.FirstOnly))
	}
	if base := result.WorkingBase; base != nil {
		// Install the applied comparison and both projected identities in the
		// same publication that installs the renamed file list and its body.
		p.installTarget(base.Target)
		p.installPageState(p.WithCommit(base.Commit))
	}
	if plan.reading != nil {
		p.installPendingDetail(p.detail.KeepReading(plan.reading))
		defer func() { p.installPendingDetail(p.detail.DropReading()) }()
	}
	p.installComparisonEnds(result.endpoints)
	installIdentity := setFileIdentity
	if plan.pendingMode != nil {
		if saved := p.leaveFilesMode(plan.Mode); saved != nil {
			installIdentity = func(p *page, f gitread.File) {
				p.installFilesState(p.files.MovedTo(files.Position(saved.Position), saved.Anchor))
				installFileIdentity(p, f)
			}
		}
	}
	waiting := p.detail.Next()
	if plan.job == &p.detailJob {
		p.installPendingDetail(p.detail.Clear())
		if plan.Kind == detailShallow || result.SelectedFile.Path != "" {
			p.installPendingDetail(p.detail.KeepReading(waiting.Reading)) // Used once the file is shown.
		}
	}
	switch plan.Kind {
	case detailShallow:
		p.installPendingDetail(p.detail.KeepPath(waiting.Path)) // No file was read; keep it for a later one.
		p.installPageState(p.WithMode(plan.Mode))
		p.detailJob.ReportError("")
		p.reportFileReadError("")
		p.reportTreeReadError("")
		p.installFilesState(p.files.WithoutDirectory().Emptied())
		setFileIdentity(p, gitread.File{})
		p.info = p.info.WithNotice(plan.Read.Notice(result.Result))
	case detailChanges:
		p.installPageState(p.WithMode(plan.Mode))
		p.info = p.info.WithCounts(result.WorkingCounts)
		p.installFilesState(p.files.WithoutDirectory().WithStatisticsError(result.StatisticsError).Reset())
		p.installReadingList(result.Files)
		p.reportFileReadError("")
		installIdentity(p, result.SelectedFile)
		if result.Content != nil {
			a.installFileContent(p, result.Content)
		}
		if result.ContentError != nil {
			p.reportFileReadError(result.ContentError.Error())
		}
		if text := plan.Read.Notice(result.Result); text != "" {
			p.info = p.info.WithNotice(text)
		}
	case detailTree:
		p.installPageState(p.WithMode(1).WithSide(plan.Side))
		list := p.listedFiles()
		p.installFilesState(list.WithOptions(list.Options().WithWhole(plan.Whole)).WithDirectory(result.directory, true))
		installIdentity(p, result.SelectedFile)
		if result.SelectedFile.Path == "" {
			p.installPreview(1)
			p.info = p.info.WithNotice(plan.Read.Notice(result.Result))
		}
		p.reportFileReadError("")
		if result.Content != nil {
			a.installFileContent(p, result.Content)
		}
		if result.ContentError != nil {
			p.reportFileReadError(result.ContentError.Error())
		}
	case detailSide:
		p.installPageState(p.WithSide(plan.Side))
		p.installPendingDetail(p.detail.ClearSide())
		setFileIdentity(p, result.SelectedFile)
		a.installFileContent(p, result.Content)
		if plan.Preview == 1 && p.hasSource() {
			p.installPreview(1)
		}
		if plan.Preview == 2 && p.fileBody.CanPreview(p.CurrentPath(), p.md != nil) {
			p.installPreview(2)
		}
	}
	rememberDetail(p)
}
func discardDetailRead(plan *detailReadPlan) {
	if plan != nil && !plan.installed && plan.job != nil && plan.job.Seq == plan.generation {
		plan.job.SetOutcome("canceled", false, "")
		if plan.external != nil {
			plan.page.retryExternalRead()
		}
	}
}
