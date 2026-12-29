package app

// Cross-feature coordination. Publish a detail read only for the original repository,
// selection and task.

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/files"
	"xggit/internal/feature/pages"
	"xggit/internal/gitread"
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
	next := p.detail.Next()
	plan := &detailReadPlan{owner: s, page: p, repo: p.repo, guard: guard, execution: e, job: &p.detailJob, sourceKey: fileBodyPoseKey(p), selection: p.timeline.Selected().Revision(), pendingMode: next.Mode, pendingSide: next.Side, Read: detail.Read{Kind: detail.Changes, ReadingTarget: p.ReadingTarget(), Mode: next.ModeFor(p.Mode()), Preview: p.Preview(), Full: p.fileBody.Full()}}
	plan.Endpoints, plan.Pair = p.comparison().ExplicitCommits()
	plan.Read = plan.Read.PrepareList(detail.List{Path: next.Path, Changing: next.Mode != nil, Filter: p.timeline.Criteria().Path, Follow: p.timeline.Follow(), Tips: p.timeline.Tips()}, p.Kind(), p.OnlyFile(), p.CommitShallow(), func() string {
		if other := p.files.Left(plan.Mode, p.Comparison()); other != nil {
			return other.Path
		}
		return ""
	})
	if plan.Kind == detailTree {
		key := treeKey(p)
		known := p.files.Kept(key).Read()
		plan.Read = plan.Read.ForTree(key, p.CurrentPath(), p.files.NeedsWholeTree(), detail.TreeCache(known))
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
	plan.job = p.fileReadSlot()
	plan.Read, err = plan.Read.SideRequest(v.change.Mode(), v.nextSide, p.File())
	if err != nil {
		e.Fail("missing_detail_contract", err.Error())
		return
	}
	plan.resources = a.repositoryTaskResources(e, p.fileReadSlot(), p.repo)
	a.beginDetailRead(plan, a.commands.activeTask)
}
func (a *App) beginDetailRead(plan *detailReadPlan, parent *cmdexec.Task) {
	if plan == nil || plan.owner == nil || plan.page == nil || plan.repo == nil || plan.job == nil || plan.sourceKey == "" || !pages.ReadAuthority(plan.guard, plan.snapshot, plan.execution != nil, parent != nil) || !plan.Read.CanBegin(plan.snapshot, plan.resources.binding != nil, plan.resources.err) {
		a.reportError("详情读取缺少明确发布合同")
		return
	}
	p := plan.page
	stageMerge := plan.execution != nil && selectedPage(plan.execution) == p
	if plan.Read.LocalMerge(p.Kind(), p.ParentCount(), p.timeline.Selected().Len(), plan.repo.Endpoint.Host != "") {
		if stageMerge && plan.owner.mergeChanges == nil {
			plan.owner.mergeChanges = &gitread.MergeChanges{}
		}
		plan.MergeCache = plan.owner.mergeChanges
	}
	if plan.Kind == detailTree {
		p.installFilesState(p.files.Resumed())
	}
	selected := p.Commit()
	if plan.Read.Immediate(selected) {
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
		if input.NeedsEndpoints(result.Result) {
			result.endpoints = compare.ReadEnds(ctx, repo, input.Comparison, input.Endpoints)
		}
		result.directory = files.ReadDirectory(input.TreeKey, result.Applied.Comparison, result.Tree)
		result.Result = input.KeepPrior(result.Result)
		if err := result.Verified(ctx, repo); err != nil {
			return nil, err
		}
		return func() {
			if plan.snapshot {
				a.installSnapshotDetailResult(plan, result)
			} else if published := a.publishCommandDetailResult(plan, result); result.ContinueMerge(published, pending) {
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
			if detail.RetryHead(plan.external != nil, err, func() bool { return a.detailReadCurrent(plan) }) {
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
	return plan.Read.Matches(plan.repo, plan.resources.binding, result.Result, result.directory.MatchesKey(plan.TreeKey))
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
	if plan.Read.NeedsInputHandoff(result.Result, plan.pendingMode != nil) && !a.allowCommentPublication(plan.owner, p) {
		if lifecycleOf(e) != nil && lifecycleOf(e).reading != nil {
			lifecycleOf(e).reading.clearPending(p)
		}
		return false
	}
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
		fact = plan.Read.SelectionEffect(result.Result, p.CurrentPath(), before, after)
	} else {
		if lifecycleOf(e) == nil && undoOf(e) == nil {
			e.Fail("missing_detail_contract", "详情缺少业务发布合同")
			return false
		}
		before := a.lifecycleValue(plan.owner, p, plan.repo, "reading")
		fact, lifecycle = plan.Read.PageEffect(result.Result, e.Result.CommandID, guard.Owner, before)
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
	if plan.Read.RememberComparison(result.Result, selectsHistory(e)) {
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
	disposition := result.Snapshot(plan.external != nil)
	if disposition == detail.RetryRefresh {
		plan.owner.externalFailed(plan.repo, result.Failure)
		plan.page.retryExternalRead()
		return false
	}
	if !a.allowCommentPublication(plan.owner, plan.page) {
		plan.job.Invalidate("input_blocked")
		if disposition == detail.RefreshPage {
			plan.page.retryExternalRead()
		}
		return false
	}
	a.installDetailResult(plan, result)
	if disposition == detail.RefreshPage {
		plan.owner.settleExternalRead(plan.page)
		if v := plan.reading; v != nil && v.Reading != nil {
			plan.page.installFilesState(plan.page.files.MovedTo(v.Reading.Files, v.Reading.FilesAnchor))
		}
		plan.page.installPendingDetail(plan.page.detail.DropReading())
	}
	if disposition == detail.RestorePage {
		a.reconcileNavigationPage(plan.page, true)
	}
	return true
}
func (a *App) installDetailResult(plan *detailReadPlan, result detailReadResult) {
	plan.installed = true
	p := plan.page
	if p.SummaryOnly() {
		if co, ok := result.Completion(p.CommitID(), result.endpoints); ok {
			p.installPageState(p.WithCommit(co))
		}
	}
	delivery := plan.Read.Delivery(result.Result, plan.pendingMode != nil)
	switch delivery {
	case detail.StatisticsError:
		p.installFilesState(p.files.WithStatisticsError(result.Failure.Error()))
		return
	case detail.MergePaths:
		p.installFilesState(p.listedFiles().MergePaths(result.Files, p.CurrentPath(), p.File(), p.Mode() == 1))
		rememberDetail(p)
		return
	case detail.MergeCounts:
		list, stats := p.files.WithCounts(result.Files, p.CurrentPath())
		p.installFilesState(list)
		if stats != nil {
			file := p.File()
			file.Stats = stats
			p.installPageState(p.WithFile(file))
		}
		rememberDetail(p)
		return
	case detail.KeepDisplay, detail.RemoveDisplay:
		if delivery == detail.RemoveDisplay {
			p.installFilesState(p.files.FailedRead(plan.Kind == detailTree))
			p.detail.shown = nil
		}
		p.installPendingDetail(p.detail.FailedRequest(plan.Kind == detailSide, plan.pendingMode != nil))
		if delivery == detail.RemoveDisplay {
			setFileIdentity(p, gitread.File{})
		}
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
	primary := plan.job == &p.detailJob
	update := plan.Read.ContentUpdate(&result.Result, primary)
	if update.CompleteSelection {
		p.installPendingDetail(p.detail.ReceivedDetail(primary, update.Shallow, update.HasFile))
	}
	installContent := func() {
		if result.Content != nil {
			a.installFileContent(p, result.Content)
		}
		if result.ContentError != nil {
			p.reportFileReadError(result.ContentError.Error())
		}
	}
	switch plan.Kind {
	case detailShallow:
		p.installPageState(p.WithMode(update.Mode))
		p.detailJob.ReportError("")
		p.reportFileReadError("")
		p.reportTreeReadError("")
		p.installFilesState(p.files.WithoutDirectory().Emptied())
		setFileIdentity(p, gitread.File{})
		p.installDetailState(p.info.WithNotice(update.Notice))
	case detailChanges:
		p.installPageState(p.WithMode(update.Mode))
		p.installDetailState(p.info.WithCounts(result.WorkingCounts))
		p.installFilesState(p.files.BeginChanges(result.StatisticsError))
		p.installReadingList(result.Files)
		p.reportFileReadError("")
		installIdentity(p, result.SelectedFile)
		installContent()
		if update.Notice != "" {
			p.installDetailState(p.info.WithNotice(update.Notice))
		}
	case detailTree:
		p.installPageState(p.WithMode(update.Mode).WithSide(plan.Side))
		list := p.listedFiles()
		p.installFilesState(list.LoadedTree(result.directory, plan.Whole))
		installIdentity(p, result.SelectedFile)
		if update.EmptyTree {
			p.installPreview(1)
			p.installDetailState(p.info.WithNotice(update.Notice))
		}
		p.reportFileReadError("")
		installContent()
	case detailSide:
		p.installPageState(p.WithSide(plan.Side))
		p.installPendingDetail(p.detail.ClearSide())
		setFileIdentity(p, result.SelectedFile)
		a.installFileContent(p, result.Content)
		if p.fileBody.SidePreview(plan.Preview, p.CurrentPath(), p.md != nil) {
			p.installPreview(plan.Preview)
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
