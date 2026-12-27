package app

// Cross-feature coordination. Match a repository snapshot to the session and page still
// waiting for that read.

import (
	"context"
	"errors"
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/historyread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// Startup content discovery is independent of user commands. The saved values
// are data; this plan cannot submit an action or an arbitrary apply callback.
type repositorySnapshotRead struct {
	location, expected, sourceKey string
	ref                           repocatalog.Reference
	store                         *repocatalog.Store
	saved                         *savedSession
	focus                         navigationFocus
	foreground                    *session
	page                          *page
	resources                     taskResources
	generation                    uint64
}

func (a *App) readRepositorySnapshot(location string) {
	if a.closing {
		return
	}
	v := &repositorySnapshotRead{location: location, focus: a.navigationFocus(), foreground: a.current(), store: a.catalog.Store()}
	if v.foreground != nil {
		v.page = v.foreground.current()
	}
	if ref, ok := a.catalogLookup(location); ok {
		c := a.catalog.Store().Snapshot()
		v.ref, v.sourceKey = ref, sourceaccess.Key(c, ref)
		v.expected = c.Entries[ref.EntryID].Sources[ref.SourceID].CanonicalIdentity
	}
	if saved, ok := a.startup.First(location); ok {
		copy, err := cloneCatalogReading(saved)
		if err != nil {
			a.reportError(err.Error())
			return
		}
		v.saved = &copy
	}
	if v.saved == nil && v.ref.SourceID != "" {
		if saved, ok := a.catalogReading(v.ref); ok && saved.Path == location {
			copy, err := cloneCatalogReading(saved)
			if err != nil {
				a.reportError(err.Error())
				return
			}
			v.saved = &copy
		}
	}
	v.resources = a.snapshotReadResources(location)
	if v.sourceKey == "" && v.ref.SourceID != "" {
		v.resources.err = fmt.Errorf("仓库来源不可用或已归档")
	}
	a.runTask(nil, nil, &a.openJob, location, "restore-repository", v.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		prepared, err := historyread.Discover(ctx, v.location, v.expected)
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
	if v.ref.SourceID != "" && (a.catalog.Store() == nil || sourceaccess.Key(a.catalog.Store().Snapshot(), v.ref) != v.sourceKey) {
		return false
	}
	return true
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
			activate := !a.startup.Navigated() && a.navigationFocus() == v.focus && previous == v.foreground && (previous == nil || previous.current() == v.page)
			a.addUnavailable(*v.saved, readErr, activate)
			a.openJob.ReportError("")
		}
		return false
	}
	if v.resources.binding == nil || result.Repo == nil || result.Location != v.location || v.expected != "" && result.Repo.Identity() != v.expected {
		a.openJob.SetOutcome("failed", false, "仓库恢复结果与原目标不匹配")
		return false
	}
	r := result.Repo
	previous := a.current()
	activate := !a.startup.Navigated() && a.navigationFocus() == v.focus && previous == v.foreground && (previous == nil || previous.current() == v.page)
	a.syncCatalog(r, v.location)
	if v.saved == nil {
		for _, old := range a.sessions.All() {
			if old.unavailable.Present() || old.repo.Identity() != r.Identity() {
				continue
			}
			p := old.current()
			changedWorktree := old.repo.Path != r.Path
			if changedWorktree {
				if !activate && old.current() == old.pages.At(0) && (v.foreground == old || a.current() == old) {
					return false
				}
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
			if changedWorktree && hasHistory(p) && p.timeline.Len() == 0 && !p.restorePending() {
				a.readRepositoryHistory(v, old, p)
			}
			return true
		}
	}
	s := newRepositorySession(result)
	if v.saved != nil {
		a.restoreSession(s, *v.saved)
	}
	a.retireMergedSessionJobs(s, v.saved != nil)
	var mergedFocus *session
	if v.saved != nil && !activate && previous != nil && !previous.unavailable.Present() && previous.repo.Identity() == r.Identity() {
		mergedFocus = previous
	}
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
