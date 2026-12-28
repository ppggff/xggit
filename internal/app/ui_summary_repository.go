package app

// Cross-feature coordination. Project shared repository reports for every page in the same
// tab.

import (
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/sidebar"
)

func summarizeRepositorySource(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	source := catalog.DescribeSource(s.repo, s.displayName, s == a.current(), s.unavailable.Present(), s.unavailable.Reason(), len(s.refs))
	repo.Endpoint, repo.Location, repo.Head, repo.Branch = source.Endpoint, source.Location, source.Head, source.Branch
	repo.ID, repo.Name, repo.Worktree = source.ID, source.Name, source.Worktree
	repo.Active, repo.Available, repo.Error, repo.LoadedRefs = source.Active, source.Available, source.Error, source.LoadedRefs
}

func summarizeRepositoryFreshness(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	repo.Freshness = a.repositoryFreshness(s)
}

func summarizeRepositoryFavorites(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	repo.Favorites = favorites.NewReport(a.prefs.Stars[s.repo.Identity()])
}

func summarizeRepositoryNavigation(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	repo.Navigation = navState(s)
	repo.Undo = a.undoState(s)
}

func summarizeRepositorySidebar(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	// All pages of this repository see the same reference and worktree
	// snapshot during this observation. Revalidate on the next query.

	if p := s.current(); p != nil {
		f.refs = s.referenceLookup()
		f.rows = a.cachedSidebarRows(s, f.refs)
		v := sidebar.DescribeSidebar(p.sidebar, f.refs.remoteGroups, f.rows.rows)
		repo.SidebarPreferences, repo.SidebarCursorKey, repo.SidebarRequestedCursorKey = v.Preferences, v.Cursor, v.Requested
		repo.Included, repo.Hidden = sidebar.EnabledKeys(p.timeline.Included()), sidebar.EnabledKeys(p.timeline.Hidden())
		repo.SidebarFilter, repo.SidebarMode = v.Filter, v.Mode
	}
}

func summarizeRepositoryLocation(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	repo.LocationRequest = a.locationRequestState(s)
}

func summarizeRepositorySearch(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	repo.SearchRecords, repo.SearchRecordCount = a.searchRecordStates(s)
	repo.SearchRecordsOmitted = repo.SearchRecordCount - len(repo.SearchRecords)
}

func summarizeRepositoryScope(f *repositorySummary) {
	s := f.owner
	repo := f.state
	repo.ReferenceScope = referenceScopeState(s)
}

func summarizeRepositoryCatalog(f *repositorySummary) {
	s := f.owner
	repo := f.state
	v := f.frame.state
	repo.EntryID, repo.SourceID, repo.Provider = catalog.CatalogIdentity(v.Catalog.Data, repo.ID, repo.Location)
	repo.ProviderInfo = s.repo.ProviderInfo()
}

func summarizeRepositoryRecents(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	repo.RecentPages = a.recentPageStates(s)
}

func summarizeDirectoryRows(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	repo.SidebarDirectories = f.rows.directoryStates()
	repo.SidebarToken = a.sidebarTokenForRows(s, f.rows.key)
	repo.SidebarCollapsed, repo.FilteredSidebarCollapsed = sidebar.EnabledKeys(f.rows.view.collapsed), sidebar.EnabledKeys(f.rows.view.filterCollapsed)
}

func navState(s *session) UINavState {
	return s.navigation.Describe(func(p *page) string { return p.ID() }, func(v visit) string {
		if v.saved != nil {
			return v.saved.PageID
		}
		return ""
	})
}

func undoState(s *session) UIUndoState { return s.undo.Summary(s.undoRun.busy) }
