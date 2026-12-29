package app

// Cross-feature coordination. Check source and page identity before refreshing a view
// affected by external changes.

import (
	"context"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature/external"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
)

// externalWatch is the page whose repository is being checked.
type externalWatch struct {
	owner  *session
	target external.Watch
}

func (a *App) externalDisplay() external.Display {
	focus := a.navigationFocus()
	return a.externalWindow.Display(focus.repository, focus.page)
}

// externalPageRead marks an automatic read of a page. A read the user asked for
// has its own owner and can finish while the page is hidden.
type externalPageRead struct {
	display external.Display
	key     string
}

func (a *App) externalPageReadCurrent(read *externalPageRead, s *session, p *page) bool {
	return read == nil || a.externalWindow.Foreground() && a.foregroundPage(s, p) && read.display == a.externalDisplay() && !a.externalCommandPending() && read.key == externalPageKey(s, p)
}

// A suspended monitor, or one with no active repository, may never reach
// the next poll. Drop the obsolete owner when the workspace is installed.
func (a *App) releaseRemovedExternalOwner() {
	owner := a.externalWatch.owner
	if owner == nil || a.sessions.Contains(owner) {
		return
	}
	if owner.externalJob.Busy {
		owner.externalJob.Stop()
	}
	a.externalWatch = externalWatch{}
}

type externalRead struct {
	display           external.Display
	manual, working   bool
	owner             *session
	repo, ownerRepo   *gitread.Repo
	page              *page
	resources         taskResources
	epoch, generation uint64
	path              string
	check             external.Check
}

func (a *App) repositoryFreshness(s *session) external.Freshness {
	pending := false
	for _, p := range s.pages.All() {
		pending = pending || p.externalDirty || p.refreshPending
	}
	return s.external.Freshness(!s.unavailable.Present(), !a.externalWindow.Foreground() || a.current() != s, s.externalJob.Busy, pending)
}

func externalWorkingPage(p *page) bool {
	return p != nil && external.Working(p.Kind(), p.Comparison())
}

// Called by application lifecycle maintenance, never by a view projection.
// Only the current repository is polled; inactive pages retain their dirty bit.
func (a *App) maintainExternalReads() {
	if !a.externalWindow.MayMaintain(a.closing, a.win != nil || a.uiPost != nil, a.commands.active != nil, a.openJob.Busy, a.externalCommandPending) {
		return
	}
	s := a.current()
	if s == nil || s.unavailable.Present() {
		return
	}
	p := s.current()
	a.maintainCollaborationIndex(s, p)
	a.maintainWorkingCommentLocations(s, p)
	display, watch := a.externalDisplay(), &a.externalWatch
	var path string
	if p != nil {
		path = p.CurrentPath()
	}
	if next, changed := watch.target.Retarget(display, watch.owner == s, p != nil, path); changed {
		if watch.owner != nil {
			watch.owner.externalJob.Stop()
		}
		watch.owner, watch.target = s, next
		s.external = s.external.Soon()
	}
	if p == nil || !(external.Activity{Restoring: p.restorePending(), Primary: p.primaryJob.Busy, Detail: p.detailJob.Busy, File: p.fileJob.Busy, Tree: p.treeJob.Busy}).Ready() {
		return
	}
	observedRepo := p.repo
	next, ready := s.external.Follow(observedRepo.Location(), s.externalJob.Busy)
	if !ready {
		return
	}
	s.external = next
	if s.external.NeedsRead(p.externalDirty, p.externalDirty && p.listWaiting(), p.refreshPending, s.externalJob.Busy) {
		// A blocked body remains dirty, but must not start another Git read on
		// every frame while the same native input still prevents publication.
		if input, ok := a.captureCollaborationInput(s, p); ok {
			_, pending := a.collaboration.local.Pending(input.Request.DraftID)
			if external.InputBlocked(input.Composing, input.Queued, input.Modified, pending) {
				return
			}
		}
		a.readExternalPage(s, p)
		return
	}
	working := externalWorkingPage(p)
	now := time.Now()
	if s.externalJob.Busy || !s.external.Due(now, working, p.refreshPending) {
		return
	}
	var check external.Check
	s.external, check = s.external.Poll(now, observedRepo, working, p.refreshPending, path, p.File(), p.fileBody.HasModule())
	read := &externalRead{display: display, manual: p.refreshPending, working: working, owner: s, ownerRepo: s.repo, page: p, repo: observedRepo, epoch: s.commandEpoch, path: path, check: check, resources: a.snapshotReadResources(observedRepo.Location())}
	if read.resources.err != nil {
		s.externalFailed(observedRepo, read.resources.err)
		return
	}
	a.runTask(nil, nil, &s.externalJob, s.repo.Location(), "observe-repository", read.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		found, err := read.check.Run(ctx)
		return func() { a.installExternalObservation(read, found, err) }, err
	})
	read.generation = s.externalJob.Seq
}

func (s *session) externalFailed(repo *gitread.Repo, err error) {
	s.external = s.external.Failed(time.Now(), external.Interval(repo), err)
}

func (a *App) installExternalObservation(read *externalRead, found external.Found, err error) {
	s := read.owner
	if !a.externalWindow.Foreground() || a.closing || !a.foregroundPage(s, read.page) || a.externalDisplay() != read.display || s.repo != read.ownerRepo || read.working && read.page.CurrentPath() != read.path || s.commandEpoch != read.epoch || s.externalJob.Seq != read.generation || a.taskBinding != read.resources.binding || a.commands.active != nil || a.commands.activeTask != nil || a.externalCommandPending() {
		return
	}
	state, change := s.external.Observed(time.Now(), read.check, found, err, s.refs)
	s.external = state
	if err == nil && read.manual {
		read.page.finishRefreshRequest()
		read.page.externalDirty = true
	}
	if state.Issue() != "" {
		return
	}
	if fresh := change.Fresh; fresh != nil {
		s.updateWorktreeRepository(fresh.Repo)
		s.installReferences(*fresh)
		for _, p := range s.pages.All() {
			p.invalidateMembership()
		}
	}
	pages := s.pages.Snapshot()
	for _, p := range s.workPages {
		pages = append(pages, p)
	}
	for _, p := range pages {
		if change.Affects(hasHistory(p), externalWorkingPage(p), p.repo.Location() == read.repo.Location()) {
			p.externalDirty = true
		}
	}
	if !read.page.externalDirty {
		s.external = s.external.Settled()
	}
}

// Includes unsubmitted input and live reading to reject a late result after
// typing, scrolling, changing scope/selection or replacing the original page.
func externalPageKey(s *session, p *page) string {
	saved := capturePage(p)
	return external.PageKey(saved, saved.Selected, saved.OpenDirs, p.timeline.Included(), p.timeline.Hidden())
}

func (a *App) readExternalPage(s *session, p *page) {
	resources := a.snapshotReadResources(p.repo.Location())
	if resources.err != nil {
		s.externalFailed(p.repo, resources.err)
		return
	}
	saved := capturePage(p)
	if p.repo.Path == s.repo.Path {
		p.bindPageRepository(s.repo)
	}
	kind := external.Refresh(hasHistory(p), p.Kind(), p.ReadingTarget(), p.CurrentPath())
	if kind == external.ReadHistory {
		q := restoreHistoryQuery(s, p, saved, preferences.HistoryPageSize(a.prefs.HistoryBatch))
		plan := &historyReadPlan{owner: s, page: p, repo: p.repo, guard: a.liveOpenPageGuard(s, p), saved: &saved,
			window: history.PreparedWindow{
				Request:    external.HistoryWindow(q, a.prefs.HistoryBatch, saved.LoadedCount, a.prefs.AutoHistoryLimit, p.timeline.Folds(), saved.TopCommit, saved.Commit, saved.Selected, p.timeline.Len(), p.timeline.ID),
				SelectedID: p.CommitID(), RestoredCommit: p.Commit(), Requested: p.historyBaseline(s)}}
		plan.snapshot, plan.resources = true, resources
		plan.external = &externalPageRead{display: a.externalDisplay(), key: externalPageKey(s, p)}
		a.beginHistoryRead(plan, nil)
		return
	}
	if kind == external.ReadChanges || kind == external.ReadFile {
		p.installPendingDetail(p.detail.ReopenFile(p.CurrentPath()))
		// A worktree directory cache is not immutable across external edits.
		p.installFilesState(p.files.WithoutKept())
		plan, err := a.prepareDetailRead(p, nil)
		if err != nil {
			s.externalFailed(p.repo, err)
			return
		}
		plan.snapshot, plan.PreserveOnFileError, plan.resources = true, true, resources
		if kind == external.ReadFile {
			plan.Kind = detailSide
			plan.File = p.File()
		}
		saved.liveViewport = true
		plan.external = &externalPageRead{display: a.externalDisplay(), key: externalPageKey(s, p)}
		plan.reading = &saved
		a.beginDetailRead(plan, nil)
		return
	}
	p.externalDirty = false
}

func (a *App) externalCommandPending() bool {
	for _, e := range a.commands.All() {
		if e.Kernel != nil && e.Kernel.Running() {
			return true
		}
	}
	return false
}

func (s *session) stopExternalRead() { s.externalJob.Stop() }

// A stale or blocked publication is still dirty. A moved HEAD instead
// needs a new discovery before retrying the page.
func (p *page) retryExternalRead() { p.externalDirty = true }
func (p *page) retryChangedHead()  { p.externalDirty = false; p.deferRefreshRequest() }
func (s *session) settleExternalRead(p *page) {
	s.external = s.external.Settled()
	p.externalDirty = false
}
