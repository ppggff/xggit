package app

// Cross-feature coordination. Resolve catalog references and Git executors for the sessions
// using them.

import (
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

func catalogSessionKey(ref repocatalog.Reference) string { return ref.EntryID + "/" + ref.SourceID }

func (a *App) catalogLookup(location string) (repocatalog.Reference, bool) {
	if a.catalog.Store() == nil {
		return repocatalog.Reference{}, false
	}
	if ref, ok := a.catalog.Store().ResolveFirst(location); ok {
		return ref, true
	}
	// A direct mapping takes priority even if one was installed while
	// finding the session for an unregistered worktree or page.
	for _, s := range a.sessions.All() {
		for _, w := range s.worktrees {
			if s.repo.At(w.Path) == location {
				return a.catalog.Store().ResolveFirst(location, s.repo.Identity())
			}
		}
		for _, p := range s.pages.All() {
			if p.repo.Location() == location {
				return a.catalog.Store().ResolveFirst(location, s.repo.Identity())
			}
		}
	}
	return repocatalog.Reference{}, false
}
func (a *App) catalogExecutor(location string) (gitread.Executor, bool) {
	ref, ok := a.catalogLookup(location)
	if !ok {
		return gitread.Executor{}, false
	}
	c := a.catalog.Store().Snapshot()
	executor, err := sourceaccess.Executor(c, ref, a.gitExecutor())
	return executor, err == nil
}

func (a *App) syncCatalogNames() {
	if a.catalog.Store() == nil {
		return
	}
	c := a.catalog.Store().Snapshot()
	for _, s := range a.sessions.All() {
		s.installDisplayName("")
		if ref, ok := c.Resolve(s.repo.Identity()); ok {
			e := c.Entries[ref.EntryID]
			if e.Managed {
				s.installDisplayName(e.Name)
			}
		}
	}
	a.invalidateNavigator()
}
