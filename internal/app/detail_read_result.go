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
	pageRead
	detailReadTarget
	external            *externalPageRead
	reading             *savedPage
	snapshot, installed bool
}

// Paths and the later merge statistics belong to the same selection.
// The target survives that handoff, the task and installation do not.
type detailReadTarget struct {
	selection                uint64
	sourceKey                string
	pendingMode, pendingSide *int
	detail.Read
}
type detailReadResult struct {
	detail.Result
	directory *files.Directory
	endpoints [2]gitread.Commit
}

func (a *App) prepareDetailRead(p *page, e *cmdexec.Execution, side *readingTransitionIntent) (*detailReadPlan, error) {
	s := a.sessionForPage(p)
	if s == nil || p == nil || p.repo == nil {
		return nil, fmt.Errorf("详情读取缺少原页面")
	}
	slot := &p.detailJob
	if side != nil {
		slot = p.fileReadSlot()
	}
	read := a.newPageRead(s, p, slot, e)
	if read.guard.PageIncarnation == 0 {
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
	plan := &detailReadPlan{
		pageRead: read,
		detailReadTarget: detailReadTarget{
			sourceKey: fileBodyPoseKey(p), selection: p.timeline.Selected().Revision(),
			pendingMode: next.Mode, pendingSide: next.Side,
			Read: detail.Read{Kind: detail.Changes, ReadingTarget: p.ReadingTarget(), Mode: next.ModeFor(p.Mode()), Preview: p.Preview(), Full: p.fileBody.Full()},
		},
	}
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
	if side != nil {
		request, err := plan.Read.SideRequest(side.change.Mode(), side.nextSide, p.File())
		if err != nil {
			return nil, err
		}
		plan.Read = request
	}
	return plan, nil
}

func (a *App) readRestoredDetail(origin *pageRestoreRead) {
	if origin == nil || !a.pageRestoreContinuationCurrent(origin) {
		a.reportError("详情恢复缺少原快照读取合同")
		return
	}
	plan, err := a.prepareDetailRead(origin.page, origin.execution, nil)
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
	plan, err := a.prepareDetailRead(p, e, v)
	if err != nil {
		e.Fail("missing_detail_contract", err.Error())
		return
	}
	plan.bindCommand(a)
	a.beginDetailRead(plan, a.commands.activeTask)
}
func (a *App) beginDetailRead(plan *detailReadPlan, parent *cmdexec.Task) {
	if plan == nil || !plan.authorized(a, plan.snapshot, parent) || plan.sourceKey == "" || !plan.Read.CanBegin(plan.snapshot, plan.resources.binding != nil, plan.resources.err) {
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
		plan.inlineDetail(parent)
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
	if !plan.start(a, parent, plan.repo.Location(), operation, func(ctx context.Context) (func(), error) {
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
			} else if published := a.publishCommandDetailResult(plan, result); result.ContinueMerge(published, pending) && plan.current(a) {
				fill := detailReadPlan{pageRead: plan.nextPageRead(&p.statsJob), detailReadTarget: plan.detailReadTarget, reading: plan.reading}
				fill.MergeStats = pending
				a.beginDetailRead(&fill, plan.task)
			}
			if plan.slot == &p.detailJob {
				p.installPendingDetail(p.detail.Stop(plan.generation))
			}
		}, result.Failure
	}) {
		return
	}
	if plan.slot == &p.detailJob {
		p.installPendingDetail(p.detail.Begin(p.detail.Next(), plan.generation))
		if !plan.slot.Busy {
			p.installPendingDetail(p.detail.Stop(plan.generation))
			return
		}
		plan.slot.Observe(func(err error) {
			if err != nil {
				p.installPendingDetail(p.detail.Stop(plan.generation))
			}
			if detail.RetryHead(plan.external != nil, err, func() bool { return a.detailReadCurrent(plan) }) {
				p.retryChangedHead()
			}
		})
	}
	if plan.MergeStats != nil && plan.slot.Busy {
		plan.slot.Observe(func(err error) {
			if err != nil && plan.ownsSlot() && p.Comparison() == plan.Comparison && p.timeline.Selected().Revision() == plan.selection {
				p.installFilesState(p.files.WithStatisticsError(err.Error()))
			}
		})
	}
}
func (a *App) detailReadCurrent(plan *detailReadPlan) bool {
	if plan == nil || plan.installed || !plan.ownsPage(a) {
		return false
	}
	p := plan.page
	// Only an immediate command at the root is outside a worker callback.
	direct := plan.execution != nil && plan.task == nil && !plan.snapshot && plan.Read.Immediate(p.Commit())
	return (direct || plan.bound(a)) && (plan.slot != &p.detailJob || p.detail.Owns(plan.generation)) &&
		p.timeline.Selected().Revision() == plan.selection && plan.poseCurrent() &&
		a.externalPageReadCurrent(plan.external, plan.owner, p) &&
		readtarget.SameComparison(p.repo, plan.repo, plan.Comparison, plan.Scope)
}

// Statistics follow the accepted path list. They no longer depend on the
// previous file position, but still belong to that selection and mode.
func (plan *detailReadPlan) poseCurrent() bool {
	p := plan.page
	if plan.MergeStats != nil {
		return plan.Mode == p.Mode() && p.detail.Next().Mode == nil && plan.execution != nil && selectsHistory(plan.execution) && plan.slot == &p.statsJob
	}
	return fileBodyPoseKey(p) == plan.sourceKey && p.detail.Next().Mode == plan.pendingMode &&
		p.detail.Next().Side == plan.pendingSide && p.fileBody.Full() == plan.Full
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
		plan.slot.Invalidate("failed")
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
		plan.slot.SetOutcome("failed", false, "详情快照结果与请求不匹配")
		return false
	}
	disposition := result.Snapshot(plan.external != nil)
	if disposition == detail.RetryRefresh {
		plan.owner.externalFailed(plan.repo, result.Failure)
		plan.page.retryExternalRead()
		return false
	}
	if !a.allowCommentPublication(plan.owner, plan.page) {
		plan.slot.Invalidate("input_blocked")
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
	primary := plan.slot == &p.detailJob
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
	if plan != nil && !plan.installed && plan.ownsSlot() {
		plan.slot.SetOutcome("canceled", false, "")
		if plan.external != nil {
			plan.page.retryExternalRead()
		}
	}
}
