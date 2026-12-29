package app

// Cross-feature coordination. Coordinate page refresh and detail selection through the
// registered page behaviors.

import (
	"context"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"

	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func (a *App) refreshPage(e *cmdexec.Execution, s *session, p *page) {
	switch p.RefreshStep(p.primaryJob.Busy) {
	case pages.RefreshLocal:
		p.behavior().refresh(a, s, p)
		return
	case pages.DeferRefresh:
		before := a.lifecycleValue(s, p, p.repo, "reading")
		after := pages.DeferredRefresh(before)
		a.publishReadLifecycle(e, "page.refresh.deferred", before, after, func() { p.deferRefreshRequest() })
		return
	}
	a.clearFileCache()
	s.forgetMergeChanges()
	if a.current() == s && s.current() == p {
		cancelResultOpen(s)
	}
	switch pages.RepositoryRefresh(s.unavailable.Present(), p.restorePending) {
	case pages.ReopenRepository:
		a.openConfigured(e, s.repo.Location(), nil)
		return
	case pages.ResumeSnapshot:
		if !a.allowCommentPublication(s, p) {
			return
		}
		a.restoreCommandPage(e, a.commands.activeTask, s, p)
		return
	}
	r := p.repo
	a.taskNamed(&p.sourceJob, r.Location(), "refresh-repository", func(ctx context.Context) (func(), error) {
		prepared, err := historyread.Discover(ctx, r.Location(), r.Identity())
		if err != nil {
			return nil, err
		}
		fresh := prepared.Repo
		return func() {
			if !a.allowCommentPublication(s, p) {
				return
			}
			a.syncCatalog(fresh)
			before := a.lifecycleValue(s, p, p.repo, "open")
			after := pages.Refreshed(a.lifecycleValue(s, p, fresh, "refreshed"), prepared)
			if !a.publishReadLifecycle(a.commands.active, "repository.refreshed", before, after, func() {
				s.installPageMetadata(p, prepared)
			}) {
				return
			}
			if prepared.SameWorktree(s.repo) {
				a.loadModules(s)
			}
			p.behavior().refresh(a, s, p)
		}, nil
	})
}

func (a *App) refreshHistoryPage(s *session, p *page) {
	prepareHistoryRefresh(p)
	a.history(s, p, false)
}
func (a *App) refreshTagPage(_ *session, p *page)      { a.loadTag(p) }
func (a *App) refreshBlamePage(_ *session, p *page)    { a.loadBlame(p) }
func (a *App) refreshArtifactPage(_ *session, p *page) { a.loadArtifact(p) }
func (a *App) refreshSearchPage(_ *session, p *page)   { a.search(p, false) }
func (a *App) refreshDetailPage(_ *session, p *page) {
	next := p.RefreshDetail(p.fileBody.HasModule())
	if next.Single {
		a.loadFile(p, next.File)
		return
	}
	if next.Reopen != "" {
		p.installPendingDetail(p.detail.ReopenFile(next.Reopen))
	}
	a.readCommandDetail(a.commands.active, p)
}

func (a *App) refreshTodoPage(s *session, p *page) {
	p.invalidateDiscussionIndex()
	a.maintainCollaborationIndex(s, p)
}

// Return true only when the caller needs to start a new page's initial read.
func (a *App) addReadingPage(s *session, candidate *page) bool {
	if existing := a.matchingReadingPage(s, candidate, nil); existing != nil {
		v := lifecycleOf(a.commands.active)
		a.whenReadingReady(v, existing, func() {
			if !sameReadingTarget(existing, candidate, nil) {
				a.commands.active.Fail("target_changed", a.tr("页面目标已变化，请重新选择"))
				return
			}
			a.activateLifecyclePage(s, existing)
		})
		return false
	}
	return a.addPage(s, candidate)
}

func (a *App) filePage(s *session, source *page, rev, path string, kind pagekind.Kind) {
	open, ok := pages.OpenFile(rev, path, kind)
	if !ok {
		return
	}
	p := newPage(source.repo, open.Title, kind)
	p.installTimeline(p.timeline.WithQuery(open.Query(p.timeline.Query())))
	p.installPageState(p.WithRevision(rev).WithPath(path))
	p.requestReadingVisit()
	if !a.addReadingPage(s, p) {
		return
	}
	a.recent(s, open.Recent)
	if open.History {
		a.history(s, p, false)
	} else {
		a.loadBlame(p)
	}
}

func (a *App) codeSearch(s *session, source *page, query string, regexp bool) {
	open := pages.OpenSearch(codeSearchRevision(s, source), query, regexp)
	p := newPage(source.repo, open.Title, pagekind.Search)
	p.installTimeline(p.timeline.WithDraft(open.Draft))
	p.installPageState(p.WithRevision(open.Revision))
	if a.addPage(s, p) {
		a.search(p)
	}
}

func (a *App) stashPage(s *session, source *page, target string) {

	r := source.repo
	a.taskRepo(&source.sourceJob, r, "load-commit", func(ctx context.Context) (func(), error) {
		commit, parts, err := r.StashComparisons(ctx, target)
		if err != nil {
			return nil, err
		}
		return func() {
			open := pages.OpenStash(commit.OID, parts, a.short)
			p := newPage(r, open.Title, pagekind.Stash)
			p.installPageState(p.WithCommit(commit).WithComparison(open.Initial))
			p.installDetailState(p.info.WithParts(parts))
			if !a.addReadingPage(s, p) {
				return
			}
			a.readCommandDetail(a.commands.active, p)
		}, nil
	})
}

func (s *session) stop() {
	s.releaseBranchWindows()
	s.stopExternalRead()
	s.stopVersionFilesRead()
	s.stopRecentRead()
	s.stopLocateRead()
	s.stopWorktreeRead()
	s.stopModuleRead()
	seen := map[*page]bool{}
	stop := func(p *page) {
		if p == nil || seen[p] {
			return
		}
		seen[p] = true
		p.sourceJob.Stop()
		p.stopLocationRead()
		p.stopMetadataRead()
		p.stopHistoryWorkers()
		p.stopReferenceRead()
		stopPreviewResources(p)
		p.primaryJob.Stop()
		p.stopDetailRead()
		p.stopStatsRead()
		p.stopFileRead()
		p.stopTreeRead()
		p.stopSearchRead()
		p.stopAvatarRead()
	}
	for _, p := range s.pages.All() {
		stop(p)
	}
	for _, p := range s.workPages {
		stop(p)
	}
}

func (a *App) retireRepository(target *session) {
	active := a.current()
	a.clearFileCache()
	a.rememberCatalogSession(target)
	if active == target {
		a.discardPendingOpens()
		a.stopRepositoryOpen()
	} else if target.unavailable.Present() && a.openJob.Location == target.repo.Location() {
		// A retry is application-scoped, but closing its retained placeholder
		// still owns cancellation even after the user has switched tabs.
		a.stopRepositoryOpen()
	}
	target.stop()
}

// Capture reading intent now. The read plan resolves saved names once.
func prepareHistoryRefresh(p *page) {
	p.awaitList(checkpoints.page.CaptureReading(p, coveredPage))
}

func (p *page) deferRefreshRequest()  { p.refreshPending = true }
func (p *page) finishRefreshRequest() { p.refreshPending = false }
