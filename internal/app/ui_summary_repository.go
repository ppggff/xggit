package app

// Cross-feature coordination. Project shared repository reports for every page in the same
// tab.

import (
	"fmt"
	"sort"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/sidebar"
)

func summarizeRepositorySource(f *repositorySummary) {
	a := f.frame.app
	s := f.owner
	repo := f.state
	repo.Endpoint = s.repo.Endpoint
	repo.Location = s.repo.Location()
	repo.Head = s.repo.Head
	repo.Branch = s.repo.Branch
	repo.ID = s.repo.Identity()
	repo.Name = repoName(s)
	repo.Worktree = s.repo.Path
	repo.Active = s == a.current()
	repo.Available = !s.unavailable.Present()
	repo.Error = s.unavailable.Reason()
	repo.LoadedRefs = len(s.refs)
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
		repo.SidebarPreferences = sidebar.NewReport(p.sidebar, f.refs.remoteGroups)
		if index := sidebarCursorIndex(f.rows.rows, p.sidebar.Cursor()); index >= 0 {
			repo.SidebarCursorKey = sidebarRowKey(f.rows.rows[index])
		}
		repo.SidebarRequestedCursorKey = p.sidebar.Cursor()
		repo.Included, repo.Hidden = mapKeys(p.timeline.Included()), mapKeys(p.timeline.Hidden())
		repo.SidebarFilter, repo.SidebarMode = p.sidebar.Filter(), p.sidebar.Scope()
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
	if c := v.Catalog.Data; c != nil {
		// Catalog source identity and CLI implementation capabilities are
		// distinct; neither requires a probe during a UI state query.
		ref, ok := c.Resolve(s.repo.Identity())
		if !ok {
			ref, ok = c.Resolve(s.repo.Location())
		}
		if ok {
			repo.EntryID, repo.SourceID = ref.EntryID, ref.SourceID
			repo.Provider = string(c.Entries[ref.EntryID].Sources[ref.SourceID].Kind)
		}
	}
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
	repo.SidebarCollapsed, repo.FilteredSidebarCollapsed = mapKeys(f.rows.view.collapsed), mapKeys(f.rows.view.filterCollapsed)
}

func navState(s *session) UINavState {
	n := s.navigation
	out := UINavState{Index: n.Index(), Count: n.Len()}
	key := func(v visit) string {
		page := ""
		if v.page != nil {
			page = v.page.id
		} else if v.saved != nil {
			page = v.saved.PageID
		}
		return navID(page, v.commit.OID, v.Comparison.Old, v.Comparison.New, fmt.Sprint(v.start))
	}
	if n.Can(-1) {
		out.Back = key(n.At(n.Index() - 1))
	}
	if n.Can(1) {
		out.Forward = key(n.At(n.Index() + 1))
	}
	return out
}
func undoState(s *session) UIUndoState { return s.undo.Summary(s.undoRun.busy) }

func mapKeys(m map[string]bool) []string {
	out := []string{}
	for key, on := range m {
		if on {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}
