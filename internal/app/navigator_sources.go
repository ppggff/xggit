package app

// Cross-feature coordination. Build one detached source from the open pages, catalog, history
// windows, bookmarks, settings, recents and command registry.

import (
	"xggit/internal/feature/navigator"

	"xggit/internal/feature/history"
	"xggit/internal/preferences"
	"xggit/internal/sourceaccess"
)

type navigatorCommitScope = navigator.CommitScope

const (
	navigatorSavedOnly  = navigator.SavedOnly
	navigatorSearchable = navigator.Searchable
	navigatorExpanded   = navigator.Expanded
)

func (a *App) navigationSource(commits bool) navigatorSource {
	mode := navigatorSavedOnly
	if commits {
		mode = navigatorSearchable
	}
	return a.collectNavigatorSources(mode)
}

func (a *App) collectNavigatorSources(mode navigatorCommitScope) navigatorSource {
	s := a.current()
	var published history.Series
	if mode == navigatorSearchable {
		published = publishedNavigatorWindow(s)
	}
	var commits []history.Item
	if !published.Loaded() && s != nil {
		var wanted map[string]bool
		if mode == navigatorSavedOnly {
			wanted = a.savedNavigatorCommits(s)
		}
		commits = history.CollectItems(s.pages.Len(), s.pages.At, navigatorSeries, mode != navigatorSavedOnly, wanted, navigatorVisibleLimit)
	}
	count := published.Len() + len(commits)
	capacity, saved := mode.Capacity(count, func() map[string]bool { return a.savedNavigatorCommits(s) })
	capacity += commandObservationCount() + a.commandBook.EntryCount() + a.sessions.Len()
	for _, owner := range a.sessions.All() {
		capacity += owner.pages.Len()
	}
	if s != nil {
		capacity += len(s.refs) + len(s.worktrees)
	}
	builder := navigator.NewBuilder[*session, *page](capacity)
	items := navigator.Collect(builder, s, a.tr, a.short, candidateID)
	for _, owner := range a.sessions.All() {
		ref, _ := a.catalogLookup(owner.repo.Location())
		items.Session(owner, owner.repo, owner.worktrees, repoName(owner), ref.SourceID)
		for _, p := range owner.pages.All() {
			items.Page(owner, p, owner.current(), navigator.PageRow{Title: a.pageTitle(p), Worktree: p.repo.Path, Path: p.CurrentPath(), Revision: p.SourceRevision(), Commit: p.CommitID(), Kind: p.Kind()})
		}
	}
	if a.catalog.Store() != nil {
		catalog := a.catalog.Store().Snapshot()
		for i, e := range a.catalog.Home() {
			s := e.Sources[e.DefaultSourceID]
			location := sourceaccess.Location(catalog, s)
			isOpen := false
			for _, session := range a.sessions.All() {
				if a.catalogSessionMatches(session, e.ID) {
					isOpen = true
					break
				}
			}
			if !isOpen {
				items.Catalog(i, e.Label(), location, e.Group, e.Favorite, e.LastOpened > 0)
			}
		}
	} else {
		items.RecentPaths(a.prefs.RecentRepos)
	}
	if s != nil {
		items.References(s.worktrees, s.refs, func(name string) (bool, bool, bool) {
			p := s.current()
			return p.timeline.Excludes(name), p.timeline.IncludedCount() > 0, p.timeline.Includes(name)
		})
		items.Commits(count, preferences.HashLength(a.prefs.HashLength), saved, func(i int) (string, string, string, int) {
			if published.Loaded() {
				return published.Item(i).Heading()
			}
			return commits[i].Heading()
		})
		match := func(v navVisit) *page { return recentPageMatch(s, v) }
		check := func(id string) error { _, err := a.recentPageVisit(s, id); return err }
		items.Bookmarks(a.prefs.Stars[s.repo.Identity()], true, a.prefs.NavigatorRecent, s.refs, match, a.pageTitle, check)
		items.Bookmarks(a.prefs.Recent[s.repo.Identity()], false, a.prefs.NavigatorRecent, s.refs, match, a.pageTitle, check)
		pageIndex := recentPageIndex(s, a.prefs.NavigatorRecent)
		items.RecentPages(a.prefs.NavigatorRecent, func(v navVisit) (*page, string) { return a.recentPageStatus(s, v, pageIndex) })
	}
	choices := a.commandObservationSpecs()
	for i := range choices.Count() {
		id, title, disabled := choices.Choice(i)
		if !navigator.CommandVisible(id, a.versions.State.Open(), a.logs.State.Shown()) {
			continue
		}
		var d commandSummary
		if i < len(choices.Builtins) {
			d = commandObservationDefinition(i)
		} else {
			definition, _ := findCommand(id)
			d = definition.summary()
		}
		words := d.navigationWords
		if words == "" {
			words = navigator.CommandKeywords(id, d.Title, localize("en", d.Title))
		}
		items.Command(id, title, disabled, words, d.repository)
	}

	return builder.Publish()
}

func (a *App) savedNavigatorCommits(s *session) map[string]bool {
	common := s.repo.Identity()
	return a.prefs.NavigatorRecent.SavedCommits(common, s.repo.Path, a.prefs.Stars[common], a.prefs.Recent[common])
}

func navigatorSeries(p *page) history.Series { return p.timeline.Series() }
func publishedNavigatorWindow(s *session) history.Series {
	if s == nil {
		return history.Series{}
	}
	return history.SharedPrefix(s.pages.Len(), s.pages.At, navigatorSeries, func(p *page) bool { return p.timeline.Indexed() }, navigatorVisibleLimit)
}

// Derive a stable ID from the live owner, never its address.
func candidateID(v navCandidate) string {
	return v.SourceKey(func(owner *session) (string, string) { return owner.repo.Identity(), owner.repo.Path }, func(p *page) (string, string) { return p.repo.Path, p.ID() })
}
