package app

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"path/filepath"
	"xggit/internal/blameread"
	"xggit/internal/blamestate"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/versionfiles"
)

type fixedFileNavigationIntent struct {
	owner                  *session
	origin                 *page
	fence                  readingFence
	target                 navVisit
	request                historyread.FixedFileRequest
	recentID               string
	picker                 *versionFilesSummary
	published              bool
	cached                 *page
	steering               uint64
	cachedPrimaryPublished bool
}

func primaryPageReady(p *page) bool {
	if p == nil || p.restoreUnfinished() {
		return false
	}
	switch p.kind {
	case "history", "file", "revision":
		return p.primaryReady || len(p.commits) > 0 || p.historyIndex != nil
	case "blame":
		return p.blame.Shown()
	case "tag":
		return tagPayloadReady(p)
	case "search":
		return p.listTarget() == nil && p.searchReading.index != nil
	}
	return false
}

func (a *App) beginCachedFixedFileRestore(e *cmdexec.Execution, cached *page) error {
	v := lifecycleOf(e).fixedFile
	if !a.fixedFileFence(v) {
		return fmt.Errorf("版本文件上下文已变化，请重新加载")
	}
	if readingJob(cached) != nil {
		a.whenReadingReady(lifecycleOf(e), cached, func() {
			if !primaryPageReady(cached) || recentPageMatch(v.owner, v.target) != cached {
				e.Fail("target_changed", a.tr("页面目标已变化，请重新选择"))
				return
			}
			if err := a.publishFixedFileNavigation(e, cached, false); err != nil {
				a.commandContentFailure(err)
			}
		})
		return nil
	}
	if !a.allowCommentPublication(v.owner, cached) {
		return fmt.Errorf("评论输入尚未交接")
	}
	v.cached = cached
	v.cachedPrimaryPublished = false
	if cached.parkedReading() == nil {
		saved := pageSnapshot(cached)
		if v := cached.primary.next.saved; v != nil {
			saved = *v
		}
		cached.awaitRestore(&saved)
	}
	cached.detailJob.Stop()
	cached.statsJob.Stop()
	cached.fileJob.Stop()
	cached.treeJob.Stop()
	a.restoreCommandPage(e, a.commands.activeTask, v.owner, cached)
	return nil
}

func (a *App) resolveFixedFileNavigation(id string, args cmdexec.Args, target navVisit, s *session) (*readLifecycleIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if s == nil || s != a.current() || s.current() == nil || s.unavailable != nil {
		return nil, fmt.Errorf("当前仓库已变化，请重新选择")
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	var binding *gitread.Binding
	cached := recentPageMatch(s, target)
	if cached == nil || !primaryPageReady(cached) {
		var err error
		binding, err = a.bindingForTask(a.executionForLocation(s.repo.Location()))
		if err != nil {
			return nil, err
		}
	}
	p := s.current()
	if cached != p || !primaryPageReady(cached) {
		if err := a.handoffCollaborationInput(s, p); err != nil {
			return nil, err
		}
	}
	guard := a.historyOwnerGuard(s, p)
	f := &fixedFileNavigationIntent{fence: a.readingFence(s, p), steering: s.recentJob.Seq, owner: s, origin: p, target: target, request: historyread.FixedFileRequest{Location: s.repo.Location(), Common: target.Common, Revision: target.Target, Path: target.Path, Kind: target.PageKind, Batch: a.historyBatchSize(), AutoLimit: a.prefs.AutoHistoryLimit, All: a.prefs.HistoryBatch == 0}}
	if id == "navigation.files.activate" {
		v := a.versionFilesFact()
		f.picker = &v
	} else {
		f.recentID = args.Target
	}
	return &readLifecycleIntent{id: id, route: id, args: args, location: s.repo.Location(), owner: s, origin: p, guard: guard, originGuard: guard, binding: binding, fixedFile: f, state: lifecycleSummary{Operation: id, Phase: "requested", Location: s.repo.Location(), Revision: target.Target, Path: target.Path}}, nil
}

func (a *App) resolveVersionFileActivation(args cmdexec.Args) (*readLifecycleIntent, error) {
	if reason := a.versionFileCommandDisabled("navigation.files.activate"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.versionFilesToken() {
		return nil, fmt.Errorf("版本文件选择已变化，请重新查询")
	}
	v := &a.versionFiles
	name := args.Path
	if !args.Present["path"] {
		name = v.Selected
	}
	c, err := a.versionFileCandidate(name)
	if err != nil {
		return nil, err
	}
	kind := v.Kind
	if args.Kind != "" {
		kind = args.Kind
	}
	if kind != "history" && kind != "blame" {
		return nil, fmt.Errorf("文件跳转方式无效")
	}
	pageKind := "file"
	if kind == "blame" {
		pageKind = "blame"
	}
	target := navVisit{Common: v.Common, Worktree: v.Worktree, SourceID: v.Source, Kind: "page", PageKind: pageKind, Target: v.Revision, Path: c.Path}
	return a.resolveFixedFileNavigation("navigation.files.activate", args, target, v.owner)
}

func (a *App) fixedFileFence(v *fixedFileNavigationIntent) bool {
	if v == nil || !v.fence.current(a, v.owner, v.origin) || v.owner.recentJob.Seq != v.steering {
		return false
	}
	if v.picker != nil {
		return a.versionFileContext(v.owner) && a.versionFiles.Open && a.versionFiles.Loaded && a.versionFiles.epoch == v.picker.Epoch && a.versionFiles.Snapshot == v.picker.Snapshot && a.versionFiles.Revision == v.target.Target
	}
	target, err := a.recentPageVisit(v.owner, v.recentID)
	return err == nil && recentPageID(target) == recentPageID(v.target)
}

func (a *App) fixedFileReadGuard(v *fixedFileNavigationIntent, generation uint64) cmdkernel.Guard {
	if !a.fixedFileFence(v) || v.owner.recentJob.Seq != generation {
		return invalidLifecycleGuard()
	}
	g := a.liveOpenPageGuard(v.owner, v.origin)
	g.Requests = []cmdkernel.RequestFence{{Lane: "fixed-file-read", Generation: generation}}
	if v.picker != nil {
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "version-files-choice", Generation: a.versionFiles.epoch})
	}
	return g
}

func (a *App) applyFixedFileNavigation(e *cmdexec.Execution) error {
	v := lifecycleOf(e).fixedFile
	if !a.fixedFileFence(v) {
		return fmt.Errorf("版本文件上下文已变化，请重新加载")
	}
	s := v.owner
	// Only this repository's competing navigation is retired. Other sources'
	// reads and workspace Undo remain owned by their original executions.
	cancelResultOpen(s)
	v.steering = s.recentJob.Seq
	a.retireFixedFileSource(s, e)
	s.locateJob.Stop()
	s.workJob.Stop()
	if cached := recentPageMatch(s, v.target); cached != nil {
		if !primaryPageReady(cached) {
			return a.beginCachedFixedFileRestore(e, cached)
		}
		return a.publishFixedFileNavigation(e, cached, false)
	}
	r, request := s.repo, v.request
	v.steering = s.recentJob.Seq + 1
	a.taskRepo(&s.recentJob, r, "open-fixed-file-page", func(ctx context.Context) (func(), error) {
		prepared, err := historyread.FixedFile(ctx, request)
		if err != nil {
			return nil, err
		}
		var tokens [][]editor.Token
		if request.Kind == "blame" {
			tokens = blameread.Tokens(request.Path, prepared.Lines)
		}
		return func() {
			if !a.fixedFileFence(v) {
				if task := a.commands.activeTask; task != nil {
					task.Override = "canceled"
				}
				return
			}
			if cached := recentPageMatch(s, v.target); cached != nil {
				if !primaryPageReady(cached) {
					if err := a.beginCachedFixedFileRestore(e, cached); err != nil {
						a.commandContentFailure(err)
					}
					return
				}
				if err := a.publishFixedFileNavigation(e, cached, false); err != nil {
					a.commandContentFailure(err)
				}
				return
			}
			p := newPage(prepared.Repo, request.Kind+" · "+filepath.Base(request.Path), request.Kind)
			p.primaryReady = true
			p.sourceRev, p.currentPath = request.Revision, request.Path
			p.query = prepared.Query
			if request.Kind == "blame" {
				p.showBlame(blamestate.Target{Location: prepared.Repo.Location(), Revision: request.Revision, Path: request.Path, Row: -1}, blamestate.Content{Lines: prepared.Lines, Tokens: tokens})
			}
			p.commits, p.historyIndex, p.graph, p.more, p.canFold = prepared.Commits, prepared.Index, prepared.Layout, prepared.More, prepared.CanFold
			if len(p.commits) > 0 {
				p.row = 0
				p.selected.Add(p.commits[0].OID)
				a.applySelectedCommitState(p, p.commits[0])
				p.revealHistoryRow(0, ui.Start)
			}
			if err := a.publishFixedFileNavigation(e, p, true); err != nil {
				a.commandContentFailure(err)
				return
			}
			if len(p.commits) > 0 {
				a.readCommandDetail(a.commands.active, p)
			}
		}, nil
	})
	return nil
}

func (a *App) publishFixedFileNavigation(e *cmdexec.Execution, p *page, created bool) error {
	v := lifecycleOf(e).fixedFile
	if !a.fixedFileFence(v) {
		return fmt.Errorf("版本文件上下文已变化，请重新加载")
	}
	s, origin := v.owner, v.origin
	live := a.liveOpenPageGuard(s, origin)
	if task := a.commands.activeTask; task != nil {
		if task.Execution != e || task.Slot == nil || task.Slot.Seq != task.Generation {
			return fmt.Errorf("原执行任务已变化")
		}
		live = a.typedTaskGuard(e, task.Slot, task.Generation)
	}
	before := a.lifecycleValue(s, origin, origin.repo, "reading")
	after := a.lifecycleValue(s, p, p.repo, "activated")
	before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
	kind := "page.activated"
	if created {
		kind = "page.rebuilt"
		after.Phase = "rebuilt"
	}
	base := cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Owner: live.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: live.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&after)}, Revision: v.target.Target, Path: v.target.Path}}
	if created {
		bodyKind := "history"
		count := len(p.commits)
		if p.kind == "blame" {
			bodyKind = "blame"
			count = len(p.blame.Lines())
		}
		bodyFact.Set(&base.After, &bodySummary{Kind: bodyKind, Status: "ready", Revision: v.target.Target, Path: v.target.Path, Count: count})
		if len(p.commits) > 0 {
			base.After.ObjectIDs = []string{p.commits[0].OID}
		}
	}
	effects := []cmdkernel.Effect{}
	if p != origin || created {
		effects = append(effects, base)
	}
	var pickerPlan *versionfiles.Plan
	var pickerAfter versionFilesSummary
	if v.picker != nil {
		plan, err := versionfiles.Prepare(a.versionFiles.State, versionfiles.Environment{}, versionfiles.Request{ID: "navigation.files.close"})
		if err != nil {
			return err
		}
		plan.State.Kind = "history"
		if p.kind == "blame" {
			plan.State.Kind = "blame"
		}
		pickerPlan = &plan
		b := a.versionFilesFact()
		pickerAfter = versionFilesDataFact(versionFileState{State: plan.State, restoreList: a.versionFiles.restoreList, epoch: a.versionFiles.epoch + 1, readEpoch: a.versionFiles.readEpoch + 1})
		effects = append(effects, cmdkernel.Effect{Kind: "version-files.activated", Before: cmdkernel.Target{Owner: live.Owner, Facts: cmdkernel.Facts{versionFilesFact.Of(&b)}, Path: v.target.Path, Revision: v.target.Target}, After: cmdkernel.Target{Owner: live.Owner, Facts: cmdkernel.Facts{versionFilesFact.Of(&pickerAfter)}, Path: v.target.Path, Revision: v.target.Target}})
	}
	if len(effects) == 0 {
		return nil
	}
	opening, err := a.preparePageOpen(s, origin, pageOpenPlan{destination: p, create: created, activate: true})
	if err != nil {
		return err
	}
	swap := func() cmdkernel.StateToken {
		opening.install()
		v.published = true
		if pickerPlan != nil {
			a.captureFilePickerReading()
			a.versionFiles.State = pickerPlan.State
			a.versionFiles.epoch, a.versionFiles.readEpoch = pickerAfter.Epoch, pickerAfter.ReadEpoch
			a.versionFiles.focusQuery, a.versionFiles.focusRevision = false, false
		}
		lifecycleOf(e).state = after
		return a.uiStateToken()
	}
	if task := a.commands.activeTask; task != nil {
		err = task.Kernel.Commit(live, effects, swap)
	} else {
		err = e.Kernel.Commit(live, effects, swap)
	}
	if err == nil {
		a.coordinatePanelClose(e, "commands")
	}
	return err
}
