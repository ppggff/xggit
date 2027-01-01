package app

// Registration. Declare navigation, sidebar, page and repository forms with their live field sources.

import (
	"maps"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sidebar"
	"xggit/internal/pagekind"
)

func navigationForms(add addForm) {
	versionFields := func(a *App, id string, v map[string]string) {
		maps.Copy(v, a.versions.State.FormValues())
	}
	versionPaths := func(a *App, _, _ string) []string {
		return a.versions.State.Paths()
	}

	add("navigation.open", commandForm{opensNavigator: true, closesCommands: true})
	add("navigation.input", commandForm{
		defaults: func(a *App, id string, v map[string]string) {
			navigator.InputDefaults(v, a.navigator.Query(), a.navigator.Category())
		},
	})
	add("navigation.select", commandForm{
		defaults: fixedFields(map[string]string{"target": "", "direction": "next", "projectionToken": ""}),
		suggest: offer("target", func(a *App, _, _ string) []string {
			return palette.CandidateIDs(a.navigator.Count(), func(i int) string { return a.navigator.Candidate(i).ID })
		}),
	})
	add("navigation.recent.open", commandForm{
		label: func(a *App, value string) string {
			return navigator.RecentLabel(a.prefs.NavigatorRecent, value, func(k pagekind.Kind, title string) string {
				return a.pageTitle(pageProjection(nil, pages.State{}.WithKind(k).WithTitle(title)))
			}, a.short, a.tr)
		},
		suggest: offer("target", func(a *App, _, _ string) []string {
			var recent []UIRecentPageState
			if s := a.panelOwnerContext(); s != nil {
				recent = a.recentPageStates(s)
			}
			return palette.EnabledTargets(len(recent), func(i int) (string, string) { return recent[i].ID, recent[i].Disabled })
		}),
	})
	files := commandForm{hideVersion: true, defaults: versionFields, suggest: offer("path", versionPaths)}
	open, configure := files, files
	open.direct = true
	configure.includeEmpty = palette.KeepEmpty
	add("navigation.files.open", open)
	add("navigation.files.configure", configure)
	add.share(files,
		"navigation.files.load", "navigation.files.filter", "navigation.files.select",
		"navigation.files.activate", "navigation.files.cancel", "navigation.files.close",
	)
}

func sidebarForms(add addForm) {
	favoriteTargets := func(includeAvailable bool) candidateSource {
		return func(a *App, out *palette.Suggestions) {
			if s := a.preferencePanelOwner(); s != nil {
				formTargets(s).Favorites(out, a.prefs.Stars[s.repo.Identity()], a.commandPanel.Value("kind"), includeAvailable)
			}
		}
	}
	favoriteFields := func(a *App, id string, v map[string]string) {
		v["kind"], v["enabled"], v["direction"] = "commit", "true", "up"
		if p := a.formPage(); p != nil {
			v["target"] = p.CommitID()
		}
	}
	favoritePaths := ranked(func(a *App, out *palette.Suggestions) {
		if s := a.preferencePanelOwner(); s != nil {
			out.FavoritePaths(a.prefs.Stars[s.repo.Identity()], a.commandPanel.Value("kind"), a.commandPanel.Value("target"))
		}
	})

	add("sidebar.configure", commandForm{
		visible: palette.When(sidebar.Asks),
		adjust: func(a *App) palette.FormAdjustment {
			return func(before, after map[string]string, supplied map[string]bool) {
				if !supplied["page"] && !supplied["repository"] && !supplied["group"] || after["page"] == "" {
					return
				}
				address := cmdexec.Address{Repository: after["repository"], Page: after["page"]}
				if supplied["page"] && !supplied["repository"] {
					address.Repository = ""
				}
				s, p, err := a.commandOwnerPageByID(address, func(p *page) bool { return p != nil })
				if err != nil {
					return
				}
				if supplied["page"] && !supplied["repository"] {
					after["repository"] = a.repositoryCommandKey(s)
				}
				sidebar.TargetDefaults(after, supplied, p.sidebar)
			}
		},
		normalize: sidebar.NormalizeForm,
		defaults: func(a *App, id string, v map[string]string) {
			p := a.formPage()
			if p == nil {
				sidebar.CommandDefaults(v, sidebar.State{}, false)
				return
			}
			sidebar.CommandDefaults(v, p.sidebar, true)
		},
		suggest: offer("group", ranked(func(a *App, out *palette.Suggestions) {
			if s := a.preferencePanelOwner(); s != nil {
				s.referenceLookup().SuggestGroups(s.current().sidebar, out.One)
			}
		})).For("sort", ranked(func(a *App, out *palette.Suggestions) {
			sidebar.SuggestOrders(a.commandPanel.Value("group"), out.One)
		})).For("mode", ranked(func(a *App, out *palette.Suggestions) {
			sidebar.SuggestModes(out.Add)
		})),
	})
	add("sidebar.navigate", commandForm{
		defaults: fixedFields(map[string]string{"direction": "next"}),
	})
	add("tree.expand", commandForm{
		suggest: offer("target", ranked(func(a *App, out *palette.Suggestions) {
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
		})),
	})
	add("favorite.set", commandForm{
		visible:  palette.When(favorites.Asks),
		defaults: favoriteFields,
		suggest:  offer("target", ranked(favoriteTargets(true))).For("path", favoritePaths),
	})
	add("favorite.move", commandForm{
		visible:  palette.When(favorites.Asks),
		defaults: favoriteFields,
		suggest:  offer("target", ranked(favoriteTargets(false))).For("path", favoritePaths),
	})
}

func pageForms(add addForm) {
	activeRepository := func(a *App, id string, v map[string]string) {
		if a.current() != nil {
			v["repository"] = a.repositoryCommandKey(a.current())
		}
	}
	repositories := ranked(func(a *App, out *palette.Suggestions) {
		for _, s := range a.sessions.All() {
			out.Add(a.repositoryCommandKey(s))
		}
	})

	add("repo.open", commandForm{
		initial: fixedFields(map[string]string{"path": ""}),
		suggest: offer("path", func(a *App, _, name string) []string {
			return palette.RankedValues(a.commandPanel.Value(name), a.prefs.RecentRepos)
		}),
	})
	add("repo.ssh.open", commandForm{
		defaults: func(a *App, id string, v map[string]string) { v["path"] = a.connections.State.Form().Path },
	})
	add.share(commandForm{defaults: activeRepository, suggest: offer("repository", repositories)},
		"repo.activate", "page.activate",
	)
	add("repo.close", commandForm{
		navigatorDirect: true,
		defaults:        activeRepository,
		suggest:         offer("repository", repositories),
	})
	add("page.close", commandForm{
		navigatorDirect: true,
		defaults:        activeRepository,
		suggest:         offer("repository", repositories),
	})
	add("page.cancel", commandForm{cancelPage: true, navigatorDirect: true})
	add.share(commandForm{navigatorDirect: true}, "page.refresh", "page.query.retry")
	add("page.top", commandForm{rebuildOnly: true})
	add("worktree.activate", commandForm{
		initial: func(a *App, id string, v map[string]string) {
			if s := a.current(); s != nil {
				v["path"] = s.repo.Path
			}
		},
		suggest: offer("path", ranked(func(a *App, out *palette.Suggestions) {
			if s := a.panelOwnerContext(); s != nil {
				out.Worktrees(s.worktrees)
			}
		})),
	})
	add("stash.open", commandForm{
		suggest: offer("target", ranked(func(a *App, out *palette.Suggestions) {
			if s := a.panelOwnerContext(); s != nil {
				out.Stashes(s.stashes)
			}
		})),
	})
	tags := func(revision bool) suggestionProvider {
		return ranked(func(a *App, out *palette.Suggestions) {
			if s := a.panelOwnerContext(); s != nil {
				out.Tags(s.refs, revision)
			}
		})
	}
	add("tag.open", commandForm{
		initial: revisionInWorktree,
		suggest: offer("target", tags(false)).For("revision", tags(true)),
	})
	add("task.cancel", commandForm{
		defaults: fixedFields(map[string]string{"repository": "", "page": "", "generation": ""}),
		suggest: offer("job", func(a *App, _, _ string) []string {
			refs := a.commandJobRefs()
			return palette.BusyJobNames(len(refs), func(i int) (string, bool) { return refs[i].name, refs[i].job.Busy })
		}).For("repository", repositories),
	})
}

func catalogForms(add addForm) {
	profile := func(kind string, choose bool) formDefaults {
		return func(a *App, _ string, v map[string]string) {
			catalog.ProfileDefaults(v, a.catalog.State.Shown().ProfileSelected, kind, choose, func(kind, target string) connectionform.Draft { return a.catalog.Profile(kind, target) })
		}
	}
	entryFields := func(a *App, id string, v map[string]string) {
		catalog.EntryDefaults(v, a.catalog.State.Shown().Selected)
	}
	sourceFields := func(a *App, id string, v map[string]string) { catalog.SourceDefaults(v, a.catalog.Snapshot()) }

	add.share(commandForm{defaults: entryFields},
		"catalog.open", "catalog.filter", "catalog.select",
		"catalog.draft", "catalog.add", "catalog.close",
		"catalog.remove", "catalog.restore", "catalog.section",
	)
	add("catalog.activate", commandForm{defaults: entryFields})
	add("catalog.edit", commandForm{
		visible:      palette.When(catalog.EditField),
		extraChoice:  catalog.EditChoice,
		includeEmpty: catalog.MetadataField,
		defaults: fillInOrder(entryFields, func(a *App, id string, v map[string]string) {
			catalog.EditDefaults(v, a.catalog.Fresh(v["repository"]))
		}),
	})
	add.share(commandForm{defaults: fillInOrder(entryFields, profile("execution", true))},
		"catalog.profile.select", "catalog.profile.draft",
	)
	add.share(commandForm{defaults: profile("connection", false)},
		"connection.probe", "connection.configure", "connection.remove",
	)
	add.share(commandForm{defaults: profile("execution", false)}, "execution.configure", "execution.remove")
	add("repo.source.configure", commandForm{includeEmpty: catalog.MetadataField, defaults: sourceFields})
	add("repo.source.select", commandForm{defaults: sourceFields})
	add("repo.draft", commandForm{
		defaults: fixedFields(map[string]string{"target": "local", "fields": "[]", "projectionToken": ""}),
	})
}
