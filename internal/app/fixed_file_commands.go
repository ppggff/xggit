package app

// Cross-feature coordination. Coordinate restoration of a fixed file with its primary page
// and cached read.

import (
	"context"
	"fmt"
	"path/filepath"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/versions"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
)

type fixedFileNavigationIntent struct {
	owner                  *session
	origin                 *page
	fence                  readingFence
	target                 navVisit
	request                historyread.FixedFileRequest
	recentID               string
	chosen                 *versions.Choice // in the window of a version
	published              bool
	cached                 *page
	steering               uint64
	cachedPrimaryPublished bool
}

func primaryPageReady(p *page) bool {
	if p == nil || p.restoreUnfinished() {
		return false
	}
	ready := p.behavior().ready
	return ready != nil && ready(p)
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
		if v := cached.primary.Next().saved; v != nil {
			saved = *v
		}
		cached.awaitRestore(&saved)
	}
	cached.stopDetailRead()
	cached.stopStatsRead()
	cached.fileJob.Stop()
	cached.stopTreeRead()
	a.restoreCommandPage(e, a.commands.activeTask, v.owner, cached)
	return nil
}

func (a *App) resolveFixedFileNavigation(id, recentID string, target navVisit, s *session, chosen *versions.Choice) (*readLifecycleIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if s == nil || s != a.current() || s.current() == nil || s.unavailable.Present() {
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
	f := &fixedFileNavigationIntent{fence: a.readingFence(s, p), steering: s.recentJob.Seq, owner: s, origin: p, target: target, chosen: chosen, request: historyread.FixedFileRequest{Location: s.repo.Location(), Common: target.Common, Revision: target.Target, Path: target.Path, Kind: string(target.PageKind), Batch: preferences.HistoryPageSize(a.prefs.HistoryBatch), AutoLimit: a.prefs.AutoHistoryLimit, All: a.prefs.HistoryBatch == 0}}
	if chosen == nil {
		f.recentID = recentID
	}
	return &readLifecycleIntent{operation: (*App).applyFixedFileNavigation, id: id, route: id, location: s.repo.Location(), owner: s, origin: p, guard: guard, originGuard: guard, binding: binding, fixedFile: f, state: feature.LifecycleSummary{Operation: id, Phase: "requested", Location: s.repo.Location(), Revision: target.Target, Path: target.Path}}, nil
}

// OpenFile joins the version picker to the fixed-file reader. An omitted
// path still means the selection validated by the picker.
func (r versionsRepository) OpenFile(request versions.OpenRequest, chosen *versions.Choice) (feature.Intent[versions.Host], error) {
	a := r.a
	kind := pagekind.File
	if chosen.Blame {
		kind = pagekind.Blame
	}
	source := chosen.Source
	target := navVisit{Common: source.Common, Worktree: source.Worktree, SourceID: source.Catalog, Kind: "page", PageKind: kind, Target: chosen.Revision, Path: chosen.Path}
	v, err := a.resolveFixedFileNavigation(versions.ActivateCommand, "", target, r.s, chosen)
	if err != nil {
		return nil, err
	}
	return coordinateRead[versions.Host](a, v), nil
}

func (a *App) fixedFileFence(v *fixedFileNavigationIntent) bool {
	if v == nil || !v.fence.current(a, v.owner, v.origin) || v.owner.recentJob.Seq != v.steering {
		return false
	}
	if v.chosen != nil {
		return a.versions.Holds(a.versionsHost(), v.chosen)
	}
	target, err := a.recentPageVisit(v.owner, v.recentID)
	return err == nil && navigator.RecordID(target) == navigator.RecordID(v.target)
}

func (a *App) fixedFileReadGuard(v *fixedFileNavigationIntent, generation uint64) cmdkernel.Guard {
	if !a.fixedFileFence(v) || v.owner.recentJob.Seq != generation {
		return pages.InvalidGuard()
	}
	g := a.liveOpenPageGuard(v.owner, v.origin)
	g.Requests = []cmdkernel.RequestFence{{Lane: "fixed-file-read", Generation: generation}}
	if v.chosen != nil {
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "version-files-choice", Generation: a.versions.State.Epoch()})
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
	s.stopLocateRead()
	s.stopWorktreeRead()
	if cached := recentPageMatch(s, v.target); cached != nil {
		if !primaryPageReady(cached) {
			return a.beginCachedFixedFileRestore(e, cached)
		}
		return a.publishFixedFileNavigation(e, cached, false)
	}
	r, request := s.repo, v.request
	v.steering = s.recentJob.Seq + 1
	a.taskRepo(s.recentReadSlot(), r, "open-fixed-file-page", func(ctx context.Context) (func(), error) {
		prepared, err := historyread.FixedFile(ctx, request)
		if err != nil {
			return nil, err
		}
		var lines blame.Content
		if request.Kind == "blame" {
			lines = blame.ContentOf(request.Path, prepared.Lines)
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
			p := newPage(prepared.Repo, request.Kind+" · "+filepath.Base(request.Path), pagekind.Kind(request.Kind))
			p.markPrimaryReady()
			p.installPageState(p.WithRevision(request.Revision).WithPath(request.Path))
			p.installTimeline(p.timeline.WithQuery(prepared.Query))
			if request.Kind == "blame" {
				p.showBlame(blame.Target{Location: prepared.Repo.Location(), Revision: request.Revision, Path: request.Path, Row: -1}, lines)
			}
			p.installTimeline(p.timeline.Accept(prepared.Commits, prepared.Layout).WithMore(prepared.More).WithCanFold(prepared.CanFold))
			p.installHistoryIndex(prepared.Index)
			if p.timeline.Len() > 0 {
				p.installTimeline(p.timeline.WithRow(0))
				p.installTimeline(p.timeline.Adding(p.timeline.ID(0)))
				a.applySelectedCommitState(p, p.timeline.Commit(0))
				p.revealFirstCommit()
			}
			if err := a.publishFixedFileNavigation(e, p, true); err != nil {
				a.commandContentFailure(err)
				return
			}
			if p.timeline.Len() > 0 {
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
	base := cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Owner: live.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: live.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after)}, Revision: v.target.Target, Path: v.target.Path}}
	if created {
		bodyKind := "history"
		count := p.timeline.Len()
		if p.Kind() == pagekind.Blame {
			bodyKind = "blame"
			count = p.blame.Count()
		}
		feature.BodyFact.Set(&base.After, &bodySummary{Kind: bodyKind, Status: "ready", Revision: v.target.Target, Path: v.target.Path, Count: count})
		if p.timeline.Len() > 0 {
			base.After.ObjectIDs = []string{p.timeline.ID(0)}
		}
	}
	effects := []cmdkernel.Effect{}
	if p != origin || created {
		effects = append(effects, base)
	}
	leave := func() {}
	if v.chosen != nil {
		var left cmdkernel.Effect
		left, leave = a.versions.Leave(a.versionsHost(), v.chosen, live.Owner, p.Kind() == pagekind.Blame)
		effects = append(effects, left)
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
		leave()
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

// retireFileChoices ends the commands that open a file which is no longer there
// to choose.
func (a *App) retireFileChoices(current *cmdexec.Execution) {
	for _, e := range a.commands.All() {
		if e == current || lifecycleOf(e) == nil || lifecycleOf(e).fixedFile == nil || !e.Kernel.Running() {
			continue
		}
		v := lifecycleOf(e).fixedFile
		if v.published || a.fixedFileFence(v) {
			continue
		}
		e.Kernel.Cancel("superseded", "版本文件选择已变化")
		for _, ref := range a.commandJobRefs() {
			if ref.job.Command != nil && ref.job.Command.Execution == e {
				ref.job.Stop()
			}
		}
	}
}

func (a *App) retireFixedFileSource(owner *session, current *cmdexec.Execution) {
	if owner == nil {
		return
	}
	for _, e := range a.commands.All() {
		if e == current || !e.Kernel.Running() || lifecycleOf(e) == nil || lifecycleOf(e).fixedFile == nil {
			continue
		}
		v := lifecycleOf(e).fixedFile
		if v.owner != owner || v.published {
			continue
		}
		e.Kernel.Cancel("superseded", "后续导航已替换固定文件打开请求")
		for _, ref := range a.commandJobRefs() {
			if ref.job.Command != nil && ref.job.Command.Execution == e {
				ref.job.Stop()
			}
		}
	}
}

// A reused lazy page is not navigation success until its snapshot-owned read
// has restored actual content. The explicit activation owns that continuation;
// no public command is replayed and no additional user root is created.
func (a *App) coordinateFixedFileRestore(e *cmdexec.Execution) {
	if lifecycleOf(e) == nil || lifecycleOf(e).fixedFile == nil || e.Kernel.Result.Error != nil {
		return
	}
	v := lifecycleOf(e).fixedFile
	p := v.cached
	if p == nil || v.published || !a.fixedFileFence(v) {
		return
	}
	if !v.cachedPrimaryPublished && len(e.Kernel.Result.Receipts) > 0 {
		last := e.Kernel.Result.Receipts[len(e.Kernel.Result.Receipts)-1]
		for _, effect := range last.Effects {
			if feature.LifecycleFact.In(effect.After) == nil || feature.LifecycleFact.In(effect.After).PageID != p.ID() || feature.BodyFact.In(effect.After) == nil {
				continue
			}
			body := feature.BodyFact.In(effect.After)
			if body.Status == "ready" && (body.Kind == "history" || body.Kind == "blame") {
				v.cachedPrimaryPublished = true
			}
		}
	}
	if !v.cachedPrimaryPublished || !primaryPageReady(p) {
		return
	}
	if err := a.publishFixedFileNavigation(e, p, false); err != nil {
		a.commandContentFailure(err)
	}
}
