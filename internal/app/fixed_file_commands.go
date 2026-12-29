package app

// Cross-feature coordination. Coordinate restoration of a fixed file with its primary page
// and cached read.

import (
	"context"
	"fmt"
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
	if saved := navigator.RecoverFile(cached.parkedReading() != nil, func() savedPage { return pageSnapshot(cached) }, func() *savedPage { return cached.primary.Next().saved }); saved != nil {
		cached.awaitRestore(saved)
	}
	cached.stopDetailRead()
	cached.stopStatsRead()
	cached.fileJob.Stop()
	cached.stopTreeRead()
	a.restoreCommandPage(e, a.commands.activeTask, v.owner, cached)
	return nil
}

func (a *App) resolveFixedFileNavigation(id, recentID string, target navVisit, s *session, chosen *versions.Choice) (*readLifecycleIntent, error) {
	current := s != nil && s == a.current() && s.current() != nil && !s.unavailable.Present()
	if err := navigator.AdmitFixedFile(a.closing, current, a.win != nil || a.uiPost != nil); err != nil {
		return nil, err
	}
	var binding *gitread.Binding
	cached := recentPageMatch(s, target)
	reuse := navigator.ReuseFile(cached != nil, primaryPageReady(cached), cached == s.current())
	if reuse.NeedsBinding {
		var err error
		binding, err = a.bindingForTask(a.executionForLocation(s.repo.Location()))
		if err != nil {
			return nil, err
		}
	}
	p := s.current()
	if reuse.Handoff {
		if err := a.handoffCollaborationInput(s, p); err != nil {
			return nil, err
		}
	}
	guard := a.historyOwnerGuard(s, p)
	request, state := target.FixedRequest(id, s.repo.Location(), a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit)
	f := &fixedFileNavigationIntent{fence: a.readingFence(s, p), steering: s.recentJob.Seq, owner: s, origin: p, target: target, chosen: chosen, request: request}
	if chosen == nil {
		f.recentID = recentID
	}
	return &readLifecycleIntent{operation: (*App).applyFixedFileNavigation, id: id, route: id, location: s.repo.Location(), owner: s, origin: p, guard: guard, originGuard: guard, binding: binding, fixedFile: f, state: state}, nil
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

// Recheck the cache both before dispatch and after the worker returns.
func (a *App) reuseFixedFile(e *cmdexec.Execution, v *fixedFileNavigationIntent) (bool, error) {
	cached := recentPageMatch(v.owner, v.target)
	if cached == nil {
		return false, nil
	}
	if navigator.ReuseFile(true, primaryPageReady(cached), cached == v.origin).Restore {
		return true, a.beginCachedFixedFileRestore(e, cached)
	}
	return true, a.publishFixedFileNavigation(e, cached, false)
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
	if found, err := a.reuseFixedFile(e, v); found {
		return err
	}
	r, request := s.repo, v.request
	v.steering = s.recentJob.Seq + 1
	a.taskRepo(s.recentReadSlot(), r, "open-fixed-file-page", func(ctx context.Context) (func(), error) {
		prepared, err := historyread.FixedFile(ctx, request)
		if err != nil {
			return nil, err
		}
		target, lines, isBlame := blame.TakeFixed(request, &prepared)
		return func() {
			if !a.fixedFileFence(v) {
				if task := a.commands.activeTask; task != nil {
					task.Override = "canceled"
				}
				return
			}
			if found, err := a.reuseFixedFile(e, v); found {
				if err != nil {
					a.commandContentFailure(err)
				}
				return
			}
			p := newPage(prepared.Repo, v.target.FileTitle(), v.target.PageKind)
			p.markPrimaryReady()
			p.installPageState(p.WithRevision(request.Revision).WithPath(request.Path))
			p.installTimeline(p.timeline.WithQuery(prepared.Query))
			if isBlame {
				p.showBlame(target, lines)
			}
			p.installTimeline(p.timeline.FixedWindow(prepared))
			p.installHistoryIndex(prepared.Index)
			if p.timeline.Len() > 0 {
				a.applySelectedCommitState(p, p.timeline.Commit(p.timeline.Row()))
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
	after, effects := v.target.FileActivation(live.Owner, e.Result.CommandID, before, after, navigator.FixedPublication{Created: created, Same: p == origin, Blame: p.Kind() == pagekind.Blame, Rows: p.timeline.Len(), Lines: p.blame.Count(), First: func() string { return p.timeline.ID(0) }})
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
	a.retireFileNavigations(nil, current)
}

func (a *App) retireFixedFileSource(owner *session, current *cmdexec.Execution) {
	if owner != nil {
		a.retireFileNavigations(owner, current)
	}
}

func (a *App) retireFileNavigations(owner *session, current *cmdexec.Execution) {
	for _, e := range a.commands.All() {
		if e == current || lifecycleOf(e) == nil || lifecycleOf(e).fixedFile == nil || !e.Kernel.Running() {
			continue
		}
		v := lifecycleOf(e).fixedFile
		reason := navigator.RetireFile(v.published, owner != nil, v.owner == owner, func() bool { return a.fixedFileFence(v) })
		if reason == "" {
			continue
		}
		e.Kernel.Cancel("superseded", reason)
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
