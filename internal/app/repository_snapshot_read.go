package app

// Cross-feature coordination. Match a repository snapshot to the session and page still
// waiting for that read.

import (
	"context"
	"errors"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/repocatalog"
)

// Startup content discovery is independent of user commands. The saved values
// are data; this plan cannot submit an action or an arbitrary apply callback.
type repositorySnapshotRead struct {
	location   string
	source     catalog.StartupSource
	store      *repocatalog.Store
	saved      *savedSession
	focus      navigationFocus
	foreground *session
	page       *page
	resources  taskResources
	generation uint64
}

func (a *App) readRepositorySnapshot(location string) {
	if a.closing {
		return
	}
	v := &repositorySnapshotRead{location: location, focus: a.navigationFocus(), foreground: a.current(), store: a.catalog.Store()}
	if v.foreground != nil {
		v.page = v.foreground.current()
	}
	v.source = catalog.StartupTarget(v.store, location, a.catalogLookup)
	saved, err := catalog.StartupReading(v.source, location, a.startup.First, a.catalogReading, cloneCatalogReading)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	v.saved = saved
	v.resources = a.snapshotReadResources(location)
	v.resources.err = v.source.Ready(v.resources.err)
	a.runTask(nil, nil, &a.openJob, location, "restore-repository", v.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		prepared, err := historyread.Discover(ctx, v.location, v.source.Expected)
		if err != nil {
			return nil, err
		}
		return func() {
			a.publishRepositorySnapshotRead(v, prepared, nil)
		}, nil
	})
	v.generation = a.openJob.Seq
	a.openJob.Observe(func(err error) {
		if err != nil {
			a.publishRepositorySnapshotRead(v, historyread.Repository{}, err)
		}
	})
}

func (a *App) repositorySnapshotReadCurrent(v *repositorySnapshotRead) bool {
	if v == nil || v.generation == 0 || a.closing || v.generation != a.openJob.Seq || a.catalog.Store() != v.store || a.commands.active != nil || a.commands.activeTask != nil || a.taskBinding != v.resources.binding {
		return false
	}
	return v.source.Current(a.catalog.Store())
}

func (a *App) publishRepositorySnapshotRead(v *repositorySnapshotRead, result historyread.Repository, readErr error) bool {
	if !a.repositorySnapshotReadCurrent(v) {
		if v != nil && v.generation == a.openJob.Seq {
			a.openJob.Invalidate("canceled")
		}
		return false
	}
	if readErr != nil {
		if errors.Is(readErr, context.Canceled) {
			return false
		}
		if v.saved != nil {
			previous := a.current()
			activate := workspace.StartupFocus(a.startup.Navigated(), a.navigationFocus() == v.focus, v.foreground, previous, v.page, (*session).current)
			a.addUnavailable(*v.saved, readErr, activate)
			a.openJob.ReportError("")
		}
		return false
	}
	if !v.source.Accept(v.resources.binding != nil, v.location, result.Location, result.Repo) {
		a.openJob.SetOutcome("failed", false, "仓库恢复结果与原目标不匹配")
		return false
	}
	r := result.Repo
	previous := a.current()
	activate := workspace.StartupFocus(a.startup.Navigated(), a.navigationFocus() == v.focus, v.foreground, previous, v.page, (*session).current)
	a.syncCatalog(r, v.location)
	discovery := workspace.Discovery[*session]{Repo: r, Restoring: v.saved != nil, Foreground: v.foreground, Describe: func(s *session) (*gitread.Repo, bool) { return s.repo, s.unavailable.Present() }}
	plan := discovery.ArrivalFor(activate, a.current(), a.sessions.All(), func(s *session) bool { return s.current() == s.pages.At(0) })
	if plan.Blocked {
		return false
	}
	if old := plan.Existing; old != nil {
		p := old.current()
		if plan.SwitchWorktree {
			p = a.worktreeMain(old, r)
			old.installWorktreeMain(r, p, activate)
		} else {
			old.updateWorktreeRepository(r)
		}
		old.refs, old.worktrees, old.stashes = result.Refs, result.Worktrees, result.Stashes
		if activate {
			a.selectRepository(old)
		}
		a.loadModules(old)
		if plan.SwitchWorktree && hasHistory(p) && p.timeline.Len() == 0 && !p.restorePending() {
			a.readRepositoryHistory(v, old, p)
		}
		return true
	}
	s := newRepositorySession(result)
	if v.saved != nil {
		a.restoreSession(s, *v.saved)
	}
	a.retireMergedSessionJobs(s, v.saved != nil)
	mergedFocus := discovery.MergedFocus(activate, previous)
	a.installSessionState(s, v.location, v.saved != nil, activate)
	if mergedFocus != nil {
		preserveMergedReading(s, mergedFocus)
	}
	if v.saved != nil {
		a.forgetClosedCatalogReading(r.Location())
	}
	a.syncCatalogNames()
	a.loadModules(s)
	if mergedFocus == nil && !s.pages.At(0).restorePending() {
		a.readRepositoryHistory(v, s, s.pages.At(0))
	}
	return true
}
