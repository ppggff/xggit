package app

// Cross-feature coordination. Resolve catalog references and Git executors for the sessions
// using them.

import (
	"iter"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func (a *App) catalogLookup(location string) (repocatalog.Reference, bool) {
	return catalog.Lookup(a.catalog.Store(), location, a.sessions.All(), catalog.Locations[*session, *page]{
		Repository:     func(s *session) *gitread.Repo { return s.repo },
		WorktreeCount:  func(s *session) int { return len(s.worktrees) },
		WorktreePath:   func(s *session, i int) string { return s.worktrees[i].Path },
		Pages:          func(s *session) iter.Seq2[int, *page] { return s.pages.All() },
		PageRepository: func(p *page) *gitread.Repo { return p.repo },
	})
}

func (a *App) catalogExecutor(location string) (gitread.Executor, bool) {
	return catalog.ConfiguredExecutor(a.catalog.Store(), location, a.catalogLookup, a.gitExecutor)
}

func (a *App) syncCatalogNames() {
	if a.catalog.Store() == nil {
		return
	}
	c := a.catalog.Store().Snapshot()
	for _, s := range a.sessions.All() {
		s.installDisplayName(catalog.ManagedName(c, s.repo.Identity()))
	}
	a.invalidateNavigator()
}

func (s *session) catalogRepository() catalog.Repository {
	return catalog.Repository{Repo: s.repo, OfflineSource: s.unavailable.Source()}
}

func (a *App) catalogSessions() catalog.LiveSessions[*session] {
	return catalog.LiveSessions[*session]{
		All: a.sessions.All(), Reference: a.catalogRefForSession,
		Offline:  func(s *session) bool { return s.unavailable.Present() },
		UndoBusy: func(s *session) bool { return s.undoRun.progress.Busy() },
	}
}
