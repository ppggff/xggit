package app

// Registration. Attach owner-specific sources for ranked and ordered command menus.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sidebar"
	"xggit/internal/pagekind"
)

// Providers are unbound registrations. Only the window can supply the
// owner, and only after the matching field has been selected.
type suggestionProvider func(a *App, id, name string) []string
type candidateSource func(*App, *palette.Suggestions)

// A registered provider can explicitly return an empty list. An unrelated
// parameter keeps its general candidates from the current owner.
func (r commandForms) offer(field string, source suggestionProvider, ids ...string) {
	r.register(func(f *commandForm) {
		f.suggest = f.suggest.For(field, source)
	}, ids...)
}
func (r commandForms) ranked(field string, fill candidateSource, ids ...string) {
	r.offer(field, func(a *App, _, _ string) []string {
		return palette.Ranked(a.commandPanel.Value(field), func(out *palette.Suggestions) { fill(a, out) })
	}, ids...)
}

func registerSuggestions(r commandForms) {
	r.offer("target", func(a *App, _, _ string) []string {
		return palette.CandidateIDs(commandObservationCount(), func(i int) string { return commandObservationDefinition(i).ID })
	}, "commands.form", "commands.open")
	r.offer("target", func(a *App, _, _ string) []string {
		return palette.CandidateIDs(a.navigator.Count(), func(i int) string { return a.navigator.Candidate(i).ID })
	}, "navigation.select")
	r.offer("revision", func(a *App, _, _ string) []string {
		return nil
	}, "results.export", "artifact.export")
	r.offer("projectionToken", func(a *App, _, _ string) []string {
		return nil
	}, "results.export", "artifact.export")
	r.offer("selectionToken", func(a *App, _, _ string) []string {
		return nil
	}, "results.export", "artifact.export")
	r.offer("target", func(a *App, _, _ string) []string {
		return a.clipboardSuggestions("target")
	}, "clipboard.copy")
	r.offer("revision", func(a *App, _, _ string) []string {
		return a.clipboardSuggestions("revision")
	}, "clipboard.copy")
	r.offer("job", func(a *App, _, _ string) []string {
		refs := a.commandJobRefs()
		return palette.BusyJobNames(len(refs), func(i int) (string, bool) { return refs[i].name, refs[i].job.Busy })
	}, "task.cancel")
	r.offer("target", func(a *App, _, _ string) []string {
		var recent []UIRecentPageState
		if s := a.panelOwnerContext(); s != nil {
			recent = a.recentPageStates(s)
		}
		return palette.EnabledTargets(len(recent), func(i int) (string, string) { return recent[i].ID, recent[i].Disabled })
	}, "navigation.recent.open")
	r.offer("path", func(a *App, _, _ string) []string {
		return a.versions.State.Paths()
	}, "navigation.files.open", "navigation.files.configure", "navigation.files.load", "navigation.files.filter", "navigation.files.select", "navigation.files.activate", "navigation.files.cancel", "navigation.files.close")
	r.register(func(f *commandForm) {
		f.suggest = func(string) (suggestionProvider, bool) {
			return func(a *App, id, name string) []string { return a.logs.Suggestions(id, name) }, true
		}
	}, "diagnostics.open", "diagnostics.close", "diagnostics.refresh", "diagnostics.cancel", "diagnostics.filter", "diagnostics.filters.clear", "diagnostics.follow", "diagnostics.select", "diagnostics.task", "diagnostics.detail.close", "diagnostics.section", "diagnostics.wrap", "diagnostics.find", "diagnostics.find.move", "diagnostics.find.close", "diagnostics.copy", "diagnostics.export", "diagnostics.clean", "diagnostics.settings", "diagnostics.operations")
	r.ranked("repository", func(a *App, out *palette.Suggestions) {
		for _, s := range a.sessions.All() {
			out.Add(a.repositoryCommandKey(s))
		}
	}, "repo.activate", "repo.close", "page.activate", "page.close", "task.cancel")
	r.ranked("group", func(a *App, out *palette.Suggestions) {
		if s := a.preferencePanelOwner(); s != nil {
			s.referenceLookup().SuggestGroups(s.current().sidebar, out.One)
		}
	}, "sidebar.configure")
	r.ranked("sort", func(a *App, out *palette.Suggestions) {
		sidebar.SuggestOrders(a.commandPanel.Value("group"), out.One)
	}, "sidebar.configure")
	r.ranked("mode", func(a *App, out *palette.Suggestions) {
		sidebar.SuggestModes(out.Add)
	}, "sidebar.configure")
	favorites := func(includeAvailable bool) candidateSource {
		return func(a *App, out *palette.Suggestions) {
			if s := a.preferencePanelOwner(); s != nil {
				formTargets(s).Favorites(out, a.prefs.Stars[s.repo.Identity()], a.commandPanel.Value("kind"), includeAvailable)
			}
		}
	}
	r.ranked("target", favorites(true), "favorite.set")
	r.ranked("target", favorites(false), "favorite.move")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if _, p, err := a.commandOwnerPage(cmdexec.Address{Repository: a.commandPanel.Value("repository"), Page: a.commandPanel.Value("page")}, func(p *page) bool { return p != nil && hasHistory(p) }); err == nil {
			p.timeline.SuggestFolds(out.Needle(), func() { out.ShowAll() }, out.Add)
		}
	}, "history.fold")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s, p, err := a.commandOwnerPage(cmdexec.Address{Repository: a.commandPanel.Value("repository"), Page: a.commandPanel.Value("page")}, func(p *page) bool { return p != nil }); err == nil {
			history.SuggestScope(p.timeline, s.refs, out.One)
		}
	}, "history.scope")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s := a.preferencePanelOwner(); s != nil {
			for _, v := range a.prefs.Searches[s.repo.Identity()] {
				out.Add(v.ID)
			}
		}
	}, "search.replay", "search.record.manage")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			out.Stashes(s.stashes)
		}
	}, "stash.open")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			out.Folders(a.commandPanel.Value("tree"),
				func(add func(string)) { rows, _ := a.sidebarRowsSnapshot(s); sidebar.SuggestFolders(rows, add) },
				func(add func(string)) {
					if p := s.current(); p != nil {
						for k := range p.files.Tree().Folders() {
							add(k)
						}
					}
				})
		}
	}, "tree.expand")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			out.Tags(s.refs, false)
		}
	}, "tag.open")
	r.ranked("path", func(a *App, out *palette.Suggestions) {
		if s := a.preferencePanelOwner(); s != nil {
			out.FavoritePaths(a.prefs.Stars[s.repo.Identity()], a.commandPanel.Value("kind"), a.commandPanel.Value("target"))
		}
	}, "favorite.set", "favorite.move")
	r.ranked("path", func(a *App, out *palette.Suggestions) {
		out.Add(a.prefs.RecentRepos...)
	}, "repo.open")
	r.ranked("path", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			out.Worktrees(s.worktrees)
		}
	}, "worktree.activate")
	r.ranked("revision", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			out.Tags(s.refs, true)
		}
	}, "tag.open")
	r.register(func(f *commandForm) {
		f.label = func(a *App, value string) string {
			return navigator.RecentLabel(a.prefs.NavigatorRecent, value, func(k pagekind.Kind, title string) string {
				return a.pageTitle(pageProjection(nil, pages.State{}.WithKind(k).WithTitle(title)))
			}, a.short, a.tr)
		}
	}, "navigation.recent.open")
}
