package app

// Cross-feature coordination. Check source and page identity before refreshing a view
// affected by external changes.

import (
	"context"
	"maps"
	"slices"
	"time"
	"xggit/internal/feature/history"
	"xggit/internal/preferences"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature/external"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

// externalWatch is the page whose repository is being checked.
type externalWatch struct {
	owner   *session
	display external.Display
	path    string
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
	return p != nil && (p.Kind() == pagekind.Working || p.Comparison().Scope != "" || p.Comparison().New == "WORKTREE")
}

// Called by application lifecycle maintenance, never by a view projection.
// Only the current repository is polled; inactive pages retain their dirty bit.
func (a *App) maintainExternalReads() {
	if !a.externalWindow.Foreground() || a.closing || a.win == nil && a.uiPost == nil || a.commands.active != nil || a.openJob.Busy {
		return
	}
	if a.externalCommandPending() {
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
	if watch.owner != s || watch.display != display || p != nil && watch.path != p.CurrentPath() {
		if watch.owner != nil {
			watch.owner.externalJob.Stop()
		}
		watch.owner, watch.display = s, display
		if p != nil {
			watch.path = p.CurrentPath()
		}
		s.external = s.external.Soon()
	}
	if p == nil || p.restorePending() || p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy || p.treeJob.Busy {
		return
	}
	observedRepo := p.repo
	if location := observedRepo.Location(); s.external.Location() != location {
		if s.externalJob.Busy {
			return
		}
		s.external = s.external.At(location)
	}
	// A saved list that could not be read keeps its target for a refresh.
	if p.externalDirty && !p.listWaiting() && !p.refreshPending && !s.externalJob.Busy && s.external.Issue() == "" {
		// A blocked body remains dirty, but must not start another Git read on
		// every frame while the same native input still prevents publication.
		if input, ok := a.captureCollaborationInput(s, p); ok {
			_, pending := a.collaboration.local.Pending(input.Request.DraftID)
			if input.Composing || input.Queued || input.Modified || pending {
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
	s.external = s.external.CheckAt(now.Add(external.Interval(observedRepo)))
	path := p.CurrentPath()
	if p.File().Mode == "160000" || p.File().Status == "submodule" || p.fileBody.Module() != nil {
		path = "" // gitlink changes are covered by Git status, not file reads
	}
	read := &externalRead{display: display, manual: p.refreshPending, working: working, owner: s, ownerRepo: s.repo, page: p, repo: observedRepo, epoch: s.commandEpoch, path: p.CurrentPath(), check: s.external.Check(observedRepo, working, path, p.refreshPending), resources: a.snapshotReadResources(observedRepo.Location())}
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
	slices.Sort(saved.Selected)
	slices.Sort(saved.OpenDirs)
	return cmdkernel.Key([]any{saved, p.timeline.Included(), p.timeline.Hidden()})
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
	if hasHistory(p) {
		q := restoreHistoryQuery(s, p, saved, preferences.HistoryPageSize(a.prefs.HistoryBatch))
		plan := &historyReadPlan{owner: s, page: p, repo: p.repo, guard: a.liveOpenPageGuard(s, p), saved: &saved,
			window: history.PreparedWindow{
				Request:    historyread.WindowRequest{Query: q, All: a.prefs.HistoryBatch == 0, RestoreCount: saved.LoadedCount, AutoLimit: a.prefs.AutoHistoryLimit, Folds: maps.Clone(p.timeline.Folds()), Anchors: append(append([]string{saved.TopCommit, saved.Commit}, saved.Selected...), externalHistoryBoundary(p)...)},
				SelectedID: p.CommitID(), RestoredCommit: p.Commit(), Requested: p.historyBaseline(s)}}
		plan.snapshot, plan.resources = true, resources
		plan.external = &externalPageRead{display: a.externalDisplay(), key: externalPageKey(s, p)}
		a.beginHistoryRead(plan, nil)
		return
	}
	if externalWorkingPage(p) {
		p.installPendingDetail(p.detail.ReopenFile(p.CurrentPath()))
		// A worktree directory cache is not immutable across external edits.
		p.installFilesState(p.files.WithoutKept())
		plan, err := a.prepareDetailRead(p, nil)
		if err != nil {
			s.externalFailed(p.repo, err)
			return
		}
		plan.snapshot, plan.PreserveOnFileError, plan.resources = true, true, resources
		if p.Kind() == pagekind.Compare && p.ReadingTarget().StandaloneWorktreeFile(p.CurrentPath()) {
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

func externalHistoryBoundary(p *page) []string {
	if p.timeline.Len() == 0 {
		return nil
	}
	return []string{p.timeline.ID(0), p.timeline.ID(p.timeline.Len() - 1)}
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
