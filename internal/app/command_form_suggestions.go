// Registration. Attach owner-specific sources for ranked and ordered command menus.
package app

import (
	"sort"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sidebar"
	"xggit/internal/refname"
)

type candidateSource func(*App, *palette.Suggestions)

// A registered provider can explicitly return an empty list. An unrelated
// parameter keeps its general candidates from the current owner.
func (r commandForms) offer(field string, source func(*App, string) []string, ids ...string) {
	r.register(func(f *commandForm) {
		prior := f.suggest
		f.suggest = func(a *App, id, name string) ([]string, bool) {
			if name == field {
				return source(a, id), true
			}
			if prior != nil {
				return prior(a, id, name)
			}
			return nil, false
		}
	}, ids...)
}
func (r commandForms) ranked(field string, fill candidateSource, ids ...string) {
	r.offer(field, func(a *App, _ string) []string {
		out := palette.NewSuggestions(a.commands.panel.Value(field))
		fill(a, out)
		return out.Values()
	}, ids...)
}

func registerSuggestions(r commandForms) {
	r.offer("target", func(a *App, id string) []string {
		out := make([]string, commandObservationCount())
		for i := range out {
			out[i] = commandObservationDefinition(i).ID
		}
		return out
	}, "commands.form", "commands.open")
	r.offer("target", func(a *App, id string) []string {
		out := []string{}
		for i := range a.navigator.Count() {
			out = append(out, a.navigator.Candidate(i).ID)
		}
		return out
	}, "navigation.select")
	r.offer("revision", func(a *App, id string) []string {
		return nil
	}, "results.export", "artifact.export")
	r.offer("projectionToken", func(a *App, id string) []string {
		return nil
	}, "results.export", "artifact.export")
	r.offer("selectionToken", func(a *App, id string) []string {
		return nil
	}, "results.export", "artifact.export")
	r.offer("target", func(a *App, id string) []string {
		return a.clipboardSuggestions("target")
	}, "clipboard.copy")
	r.offer("revision", func(a *App, id string) []string {
		return a.clipboardSuggestions("revision")
	}, "clipboard.copy")
	r.offer("job", func(a *App, id string) []string {
		out := []string{}
		seen := map[string]bool{}
		for _, ref := range a.commandJobRefs() {
			if ref.job.Busy && !seen[ref.name] {
				out = append(out, ref.name)
				seen[ref.name] = true
			}
		}
		sort.Strings(out)
		return out
	}, "task.cancel")
	r.offer("target", func(a *App, id string) []string {
		out := []string{}
		if s := a.panelOwnerContext(); s != nil {
			for _, v := range a.recentPageStates(s) {
				if v.Disabled == "" {
					out = append(out, v.ID)
				}
			}
		}
		return out
	}, "navigation.recent.open")
	r.offer("path", func(a *App, id string) []string {
		return a.versions.State.Paths()
	}, "navigation.files.open", "navigation.files.configure", "navigation.files.load", "navigation.files.filter", "navigation.files.select", "navigation.files.activate", "navigation.files.cancel", "navigation.files.close")
	r.register(func(f *commandForm) {
		f.suggest = func(a *App, id, name string) ([]string, bool) { return a.logs.Suggestions(id, name), true }
	}, "diagnostics.open", "diagnostics.close", "diagnostics.refresh", "diagnostics.cancel", "diagnostics.filter", "diagnostics.filters.clear", "diagnostics.follow", "diagnostics.select", "diagnostics.task", "diagnostics.detail.close", "diagnostics.section", "diagnostics.wrap", "diagnostics.find", "diagnostics.find.move", "diagnostics.find.close", "diagnostics.copy", "diagnostics.export", "diagnostics.clean", "diagnostics.settings", "diagnostics.operations")
	r.ranked("repository", func(a *App, out *palette.Suggestions) {
		for _, s := range a.sessions.All() {
			out.Add(a.repositoryCommandKey(s))
		}
	}, "repo.activate", "repo.close", "page.activate", "page.close", "task.cancel")
	r.ranked("group", func(a *App, out *palette.Suggestions) {
		if s := a.preferencePanelOwner(); s != nil {
			for _, g := range sidebar.NewReport(s.current().sidebar, s.referenceLookup().remoteGroups).Groups {
				out.Add(g.ID)
			}
		}
	}, "sidebar.configure")
	r.ranked("sort", func(a *App, out *palette.Suggestions) {
		if group := sidebar.GroupName(a.commands.panel.Value("group")); group != "" {
			for _, choice := range sidebar.Choices(group) {
				out.Add(sidebar.OrderID(choice))
			}
		} else {
			out.Add("name", "recent")
		}
	}, "sidebar.configure")
	r.ranked("mode", func(a *App, out *palette.Suggestions) {
		out.Add("all", "references", "hidden")
	}, "sidebar.configure")
	favorites := func(includeAvailable bool) candidateSource {
		return func(a *App, out *palette.Suggestions) {
			if s := a.preferencePanelOwner(); s != nil {
				kind := a.commands.panel.Value("kind")
				for _, b := range a.prefs.Stars[s.repo.Identity()] {
					if b.Kind == kind {
						out.Add(b.Target)
					}
				}
				if includeAvailable {
					for _, r := range s.refs {
						if r.Kind == kind {
							out.Add(r.Name)
						}
					}
					if p := s.current(); p != nil && kind == "commit" {
						for i, c := range p.timeline.All() {
							if i == 100 {
								break
							}
							out.Add(c.OID)
						}
					}
				}
			}
		}
	}
	r.ranked("target", favorites(true), "favorite.set")
	r.ranked("target", favorites(false), "favorite.move")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if _, p, err := a.commandOwnerPage(cmdexec.Args{Repository: a.commands.panel.Value("repository"), Page: a.commands.panel.Value("page")}, func(p *page) bool { return p != nil && hasHistory(p) }); err == nil {
			p.timeline.SuggestFolds(out.Needle(), func() { out.ShowAll() }, out.Add)
		}
	}, "history.fold")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s, p, err := a.commandOwnerPage(cmdexec.Args{Repository: a.commands.panel.Value("repository"), Page: a.commands.panel.Value("page")}, func(p *page) bool { return p != nil }); err == nil {
			for _, ref := range s.refs {
				if ref.IsCommit() && refname.IsReference(ref.Kind) {
					out.Add(ref.Name)
				}
			}
			for _, refs := range []map[string]bool{p.timeline.Included(), p.timeline.Hidden()} {
				for key, on := range refs {
					if on {
						out.Add(key)
					}
				}
			}
		}
	}, "history.scope")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s := a.preferencePanelOwner(); s != nil {
			for _, v := range a.prefs.Searches[recordKey(s.repo)] {
				out.Add(v.ID)
			}
		}
	}, "search.replay", "search.record.manage")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			for _, v := range s.stashes {
				out.Add(v.Name, v.OID)
			}
		}
	}, "stash.open")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			if a.commands.panel.Value("tree") == "sidebar" {
				rows, _ := a.sidebarRowsSnapshot(s)
				for _, row := range rows {
					if row.Header || row.Folder {
						out.Add(sidebarRowKey(row))
					}
				}
			} else if p := s.current(); p != nil {
				for k := range p.files.Tree().Folders() {
					out.Add(k)
				}
			}
		}
	}, "tree.expand")
	r.ranked("target", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			for _, ref := range s.refs {
				if ref.Kind == "tag" {
					out.Add(ref.Name)
				}
			}
		}
	}, "tag.open")
	r.ranked("path", func(a *App, out *palette.Suggestions) {
		if s := a.preferencePanelOwner(); s != nil {
			for _, b := range a.prefs.Stars[s.repo.Identity()] {
				if b.Kind == a.commands.panel.Value("kind") && b.Target == a.commands.panel.Value("target") {
					out.Add(b.Path)
				}
			}
		}
	}, "favorite.set", "favorite.move")
	r.ranked("path", func(a *App, out *palette.Suggestions) {
		out.Add(a.prefs.RecentRepos...)
	}, "repo.open")
	r.ranked("path", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			for _, w := range s.worktrees {
				out.Add(w.Path)
			}
		}
	}, "worktree.activate")
	r.ranked("revision", func(a *App, out *palette.Suggestions) {
		if s := a.panelOwnerContext(); s != nil {
			for _, ref := range s.refs {
				if ref.Kind == "tag" {
					out.Add(ref.ObjectOID)
				}
			}
		}
	}, "tag.open")
	r.register(func(f *commandForm) {
		f.label = func(a *App, value string) string {
			for _, v := range a.prefs.NavigatorRecent.All() {
				if v.Kind == "page" && navigator.RecordID(v) == value {
					label := a.pageTitle(&page{pageState: pageState{kind: v.PageKind, title: v.Label}})
					if v.PageTarget != nil {
						if rev := v.PageTarget.Revision; rev != "" {
							label += " · " + a.short(rev)
						}
						if v.PageTarget.Regexp {
							label += " · " + a.tr("正则表达式")
						}
					} else if v.TargetVersion == 0 {
						label += " · " + a.short(v.Target)
					}
					return label
				}
			}
			return value
		}
	}, "navigation.recent.open")
}
