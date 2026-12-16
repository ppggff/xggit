package app

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"path/filepath"
	"xggit/internal/blameread"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/versionfiles"
)

type fixedFileNavigationIntent struct {
	owner                  *session
	origin                 *page
	guard                  commandKernelGuard
	target                 navVisit
	request                historyread.FixedFileRequest
	recentID               string
	picker                 *commandKernelVersionFiles
	published              bool
	cached                 *page
	steering               uint64
	focus                  navigationFocus
	cachedPrimaryPublished bool
}

func primaryPageReady(p *page) bool {
	if p == nil || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil {
		return false
	}
	switch p.kind {
	case "history", "file", "revision":
		return p.primaryReady || len(p.commits) > 0 || p.historyIndex != nil
	case "blame":
		return p.primaryReady || len(p.blame) > 0
	case "tag":
		return tagPayloadReady(p)
	case "search":
		return p.restoreSearch == nil && p.searchReading.index != nil
	}
	return false
}

func (a *App) beginCachedFixedFileRestore(e *uiCommandExecution, cached *page) error {
	v := e.lifecycle.fixedFile
	if !a.fixedFileFence(v) {
		return fmt.Errorf("版本文件上下文已变化，请重新加载")
	}
	if readingJob(cached) != nil {
		a.whenReadingReady(e.lifecycle, cached, func() {
			if !primaryPageReady(cached) || recentPageMatch(v.owner, v.target) != cached {
				e.fail("target_changed", a.tr("页面目标已变化，请重新选择"))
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
	if cached.restore == nil {
		saved := pageSnapshot(cached)
		if cached.restoreIdentity != nil {
			saved = *cached.restoreIdentity
			cached.restoreIdentity = nil
		} else if cached.restoreDetail != nil {
			saved = *cached.restoreDetail
			cached.restoreDetail = nil
		}
		cached.restore = &saved
	}
	cached.detailJob.stop()
	cached.statsJob.stop()
	cached.fileJob.stop()
	cached.treeJob.stop()
	a.restoreCommandPage(e, a.commands.activeTask, v.owner, cached)
	return nil
}

func (a *App) resolveFixedFileNavigation(id string, args uiCommandArgs, target navVisit, s *session) (*readLifecycleIntent, error) {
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
	f := &fixedFileNavigationIntent{focus: a.navigationFocus(), steering: s.recentJob.seq, owner: s, origin: p, guard: guard, target: target, request: historyread.FixedFileRequest{Location: s.repo.Location(), Common: target.Common, Revision: target.Target, Path: target.Path, Kind: target.PageKind, Batch: a.historyBatchSize(), AutoLimit: a.prefs.AutoHistoryLimit, All: a.prefs.HistoryBatch == 0}}
	if id == "navigation.files.activate" {
		v := a.versionFilesFact()
		f.picker = &v
	} else {
		f.recentID = args.Target
	}
	return &readLifecycleIntent{id: id, route: id, args: args, location: s.repo.Location(), owner: s, origin: p, guard: guard, originGuard: guard, binding: binding, fixedFile: f, state: commandKernelReadLifecycle{Operation: id, Phase: "requested", Location: s.repo.Location(), Revision: target.Target, Path: target.Path}}, nil
}

func (a *App) resolveVersionFileActivation(args uiCommandArgs) (*readLifecycleIntent, error) {
	if reason := a.versionFileCommandDisabled("navigation.files.activate"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.versionFilesToken() {
		return nil, fmt.Errorf("版本文件选择已变化，请重新查询")
	}
	v := &a.versionFiles
	name := args.Path
	if !args.present["path"] {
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
	if v == nil || v.owner == nil || v.origin == nil || a.closing || a.navigationFocus() != v.focus || a.current() != v.owner || v.owner.current() != v.origin || v.owner.recentJob.seq != v.steering || !v.guard.matches(a.liveOpenPageGuard(v.owner, v.origin)) {
		return false
	}
	if v.picker != nil {
		return a.versionFileContext(v.owner) && a.versionFiles.Open && a.versionFiles.Loaded && a.versionFiles.epoch == v.picker.Epoch && a.versionFiles.Snapshot == v.picker.Snapshot && a.versionFiles.Revision == v.target.Target
	}
	target, err := a.recentPageVisit(v.owner, v.recentID)
	return err == nil && recentPageID(target) == recentPageID(v.target)
}

func (a *App) fixedFileReadGuard(v *fixedFileNavigationIntent, generation uint64) commandKernelGuard {
	if !a.fixedFileFence(v) || v.owner.recentJob.seq != generation {
		return invalidLifecycleGuard()
	}
	g := a.liveOpenPageGuard(v.owner, v.origin)
	g.Requests = []commandKernelRequestFence{{Lane: "fixed-file-read", Generation: generation}}
	if v.picker != nil {
		g.Requests = append(g.Requests, commandKernelRequestFence{Lane: "version-files-choice", Generation: a.versionFiles.epoch})
	}
	return g
}

func (a *App) applyFixedFileNavigation(e *uiCommandExecution) error {
	v := e.lifecycle.fixedFile
	if !a.fixedFileFence(v) {
		return fmt.Errorf("版本文件上下文已变化，请重新加载")
	}
	s := v.owner
	// Only this repository's competing navigation is retired. Other sources'
	// reads and workspace Undo remain owned by their original executions.
	cancelResultOpen(s)
	v.steering = s.recentJob.seq
	a.retireFixedFileSource(s, e)
	s.locateJob.stop()
	s.workJob.stop()
	if cached := recentPageMatch(s, v.target); cached != nil {
		if !primaryPageReady(cached) {
			return a.beginCachedFixedFileRestore(e, cached)
		}
		return a.publishFixedFileNavigation(e, cached, false)
	}
	r, request := s.repo, v.request
	v.steering = s.recentJob.seq + 1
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
					task.override = "canceled"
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
			p.sourceRev, p.currentPath, p.queryPath = request.Revision, request.Path, request.Path
			p.query = prepared.Query
			if request.Kind == "blame" {
				installBlameData(p, prepared.Lines, tokens, savedPage{BlameRow: p.blameRow})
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

func (a *App) publishFixedFileNavigation(e *uiCommandExecution, p *page, created bool) error {
	v := e.lifecycle.fixedFile
	if !a.fixedFileFence(v) {
		return fmt.Errorf("版本文件上下文已变化，请重新加载")
	}
	s, origin := v.owner, v.origin
	live := a.liveOpenPageGuard(s, origin)
	if task := a.commands.activeTask; task != nil {
		if task.execution != e || task.slot == nil || task.slot.seq != task.generation {
			return fmt.Errorf("原执行任务已变化")
		}
		live = a.typedTaskGuard(e, task.slot, task.generation)
	}
	before := a.lifecycleValue(s, origin, origin.repo, "reading")
	after := a.lifecycleValue(s, p, p.repo, "activated")
	before.Operation, after.Operation = e.result.CommandID, e.result.CommandID
	kind := "page.activated"
	if created {
		kind = "page.rebuilt"
		after.Phase = "rebuilt"
	}
	base := commandKernelEffect{Kind: kind, Before: commandKernelTarget{Owner: live.Owner, Lifecycle: &before}, After: commandKernelTarget{Owner: live.Owner, Lifecycle: &after, Revision: v.target.Target, Path: v.target.Path}}
	if created {
		bodyKind := "history"
		count := len(p.commits)
		if p.kind == "blame" {
			bodyKind = "blame"
			count = len(p.blame)
		}
		base.After.Body = &commandKernelBody{Kind: bodyKind, Status: "ready", Revision: v.target.Target, Path: v.target.Path, Count: count}
		if len(p.commits) > 0 {
			base.After.ObjectIDs = []string{p.commits[0].OID}
		}
	}
	effects := []commandKernelEffect{}
	if p != origin || created {
		effects = append(effects, base)
	}
	var pickerPlan *versionfiles.Plan
	var pickerAfter commandKernelVersionFiles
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
		effects = append(effects, commandKernelEffect{Kind: "version-files.activated", Before: commandKernelTarget{Owner: live.Owner, VersionFiles: &b, Path: v.target.Path, Revision: v.target.Target}, After: commandKernelTarget{Owner: live.Owner, VersionFiles: &pickerAfter, Path: v.target.Path, Revision: v.target.Target}})
	}
	if len(effects) == 0 {
		return nil
	}
	opening, err := a.preparePageOpen(s, origin, pageOpenPlan{destination: p, create: created, activate: true})
	if err != nil {
		return err
	}
	swap := func() UIStateToken {
		opening.install()
		v.published = true
		if pickerPlan != nil {
			a.captureFilePickerReading()
			a.versionFiles.State = pickerPlan.State
			a.versionFiles.epoch, a.versionFiles.readEpoch = pickerAfter.Epoch, pickerAfter.ReadEpoch
			a.versionFiles.focusQuery, a.versionFiles.focusRevision = false, false
		}
		e.lifecycle.state = after
		return a.uiStateToken()
	}
	if task := a.commands.activeTask; task != nil {
		err = task.kernel.commit(live, effects, swap)
	} else {
		err = e.kernel.commit(live, effects, swap)
	}
	if err == nil {
		a.coordinatePanelClose(e, "commands")
	}
	return err
}
