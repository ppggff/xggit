package app

// Registration. Supply defaults from the owning features and the current page.

import (
	"maps"
	"strconv"
	"xggit/internal/connectionform"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/history"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/presentation"
	"xggit/internal/feature/search"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/theme"
	"xggit/internal/pagekind"

	"xggit/internal/feature/blame"
	"xggit/internal/feature/files"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/palette"
)

// Each pass preserves the order of the window's contextual defaults.
// Commands can contribute to more than one pass (for example a profile
// receives its source defaults before its own fields).
func chain(first, second formDefaults) formDefaults {
	if first == nil {
		return second
	}
	return func(a *App, id string, v map[string]string) { first(a, id, v); second(a, id, v) }
}
func (r commandForms) initial(set formDefaults, ids ...string) {
	r.register(func(f *commandForm) { f.initial = chain(f.initial, set) }, ids...)
}
func (r commandForms) defaults(set formDefaults, ids ...string) {
	r.register(func(f *commandForm) { f.defaults = chain(f.defaults, set) }, ids...)
}

func fixedFields(values map[string]string) formDefaults {
	return func(_ *App, _ string, v map[string]string) { maps.Copy(v, values) }
}
func (a *App) formPage() *page {
	if s := a.current(); s != nil {
		return s.current()
	}
	return nil
}
func withFormPage(fill func(*page, map[string]string)) formDefaults {
	return func(a *App, _ string, v map[string]string) {
		if p := a.formPage(); p != nil {
			fill(p, v)
		}
	}
}
func fileDefaults(history bool) formDefaults {
	return withFormPage(func(p *page, v map[string]string) {
		pages.FileDefaults(v, history, fileLocation(p, p.file, fileNavigationSide(p)))
	})
}
func registerDefaults(forms commandForms) {
	forms.initial(fileDefaults(true), "file.history")
	forms.initial(fileDefaults(false), "file.blame")

	forms.initial(func(a *App, id string, v map[string]string) { v["target"] = a.commandLibrary.Save().Selected }, "commands.library.open", "commands.library.select")
	forms.initial(func(a *App, id string, v map[string]string) { palette.LibraryDefaults(v, a.commandLibrary, false) }, "commands.library.open")
	forms.initial(func(a *App, id string, v map[string]string) { palette.LibraryDefaults(v, a.commandLibrary, true) }, "commands.library.filter")
	forms.initial(fixedFields(map[string]string{"mode": "select", "target": "ui.state", "fields": "[]", "projectionToken": ""}), "commands.form")
	forms.initial(fixedFields(map[string]string{"panel": "commands"}), "panel.close")
	forms.initial(withFormPage(func(p *page, v map[string]string) { v["target"] = history.TargetDefault(p.timeline, p.commit.OID) }), "message.open", "history.related.open")
	forms.initial(fixedFields(map[string]string{"mode": "all", "format": "csv", "projectionToken": "", "selectionToken": ""}), "results.export")
	forms.initial(fixedFields(map[string]string{"revision": ""}), "artifact.export")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["scope"], v["kind"], v["revision"] = "page", "hash", ""
		if s := a.current(); s != nil && s.current() != nil {
			v["target"] = s.current().commit.OID
		}
	}, "clipboard.copy")
	forms.initial(fixedFields(map[string]string{"mode": "next"}), "history.load")
	forms.initial(func(a *App, id string, v map[string]string) {
		s := a.current()
		if s == nil {
			history.ScopeDefaults(v, "", nil)
			return
		}
		history.ScopeDefaults(v, s.repo.Branch, s.refs)
	}, "history.scope")
	forms.initial(func(a *App, id string, v map[string]string) {
		var timeline history.State
		if s := a.current(); s != nil {
			timeline = s.current().timeline
		}
		v["sort"] = history.OrderDefault(timeline)
	}, "history.order")
	forms.initial(fixedFields(map[string]string{"target": "all"}), "history.condition.remove")
	forms.initial(withFormPage(func(p *page, v map[string]string) { search.InitialKind(v, p.kind) }), "history.search")
	forms.initial(fixedFields(map[string]string{"mode": "new", "kind": "author", "query": "", "name": ""}), "identity.search")
	forms.initial(fixedFields(map[string]string{"kind": "diff"}), "artifact.open")
	forms.initial(func(a *App, id string, v map[string]string) {
		var shown *files.Page
		if s := a.current(); s != nil && s.current() != nil {
			list := a.filesPage(s.current())
			shown = &list
		}
		maps.Copy(v, files.Defaults(id, shown))
	}, "files.filter", "files.scope", "files.sort", "files.layout")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["revision"] = ""
		if s := a.current(); s != nil {
			v["worktree"] = s.repo.Path
		}
	}, "history.locate", "tag.open")
	forms.initial(fixedFields(map[string]string{"path": ""}), "repo.open")
	forms.initial(func(a *App, id string, v map[string]string) {
		if s := a.current(); s != nil {
			v["path"] = s.repo.Path
		}
	}, "worktree.activate")
	forms.defaults(func(a *App, id string, v map[string]string) { operations.FilterDefaults(v, a.operations.State) }, "operations.filter")
	forms.defaults(func(a *App, id string, v map[string]string) { operations.TargetDefaults(v, a.operations.State, true) }, "operations.select")
	forms.defaults(func(a *App, id string, v map[string]string) { operations.TargetDefaults(v, a.operations.State, false) }, "operations.diagnostics", "operations.receipts")
	forms.defaults(fixedFields(map[string]string{"target": "local", "fields": "[]", "projectionToken": ""}), "repo.draft")
	forms.defaults(fixedFields(map[string]string{"fields": "[]", "projectionToken": ""}), "theme.draft")
	forms.defaults(fixedFields(map[string]string{"fields": "[]", "projectionToken": ""}), "settings.edit")
	forms.defaults(func(a *App, id string, v map[string]string) {
		navigator.InputDefaults(v, a.navigator.Query(), a.navigator.Category())
	}, "navigation.input")
	forms.defaults(fixedFields(map[string]string{"target": "", "direction": "next", "projectionToken": ""}), "navigation.select")
	forms.defaults(fixedFields(map[string]string{"target": "", "fields": "[]"}), "commands.open")
	forms.defaults(func(a *App, id string, v map[string]string) { v["path"] = a.connections.State.Form().Path }, "repo.ssh.open")
	forms.defaults(func(a *App, id string, v map[string]string) {
		catalog.EntryDefaults(v, a.catalog.State.Shown().Selected)
	}, "catalog.open", "catalog.filter", "catalog.select", "catalog.draft", "catalog.add", "catalog.edit", "catalog.activate", "catalog.close", "catalog.remove", "catalog.restore", "catalog.section", "catalog.profile.select", "catalog.profile.draft")
	profile := func(kind string, choose bool) formDefaults {
		return func(a *App, _ string, v map[string]string) {
			catalog.ProfileDefaults(v, a.catalog.State.Shown().ProfileSelected, kind, choose, func(kind, target string) connectionform.Draft { return a.catalog.Profile(kind, target) })
		}
	}

	forms.defaults(profile("connection", false), "connection.probe", "connection.configure", "connection.remove")
	forms.defaults(profile("execution", false), "execution.configure", "execution.remove")
	forms.defaults(profile("execution", true), "catalog.profile.select", "catalog.profile.draft")
	themeFields := func(useDraft bool) formDefaults {
		return func(a *App, _ string, v map[string]string) {
			theme.CommandDefaults(v, a.themes.State, a.prefs.Theme, useDraft)
		}
	}

	forms.defaults(themeFields(true), "theme.export", "theme.delete")
	forms.defaults(themeFields(false), "theme.filter", "theme.role.select", "theme.role.move", "theme.group", "theme.editor", "theme.duplicate", "theme.edit", "theme.draft", "theme.preview", "theme.save", "theme.cancel", "theme.reset", "theme.select", "theme.apply", "theme.import")
	forms.defaults(fixedFields(map[string]string{"target": "history-search"}), "ui.focus")
	forms.defaults(fixedFields(map[string]string{"direction": "next"}), "search.navigate")
	forms.defaults(withFormPage(func(p *page, v map[string]string) { maps.Copy(v, p.search.FormValues()) }), "search.columns", "search.record.manage", "search.select", "search.navigate", "search.open", "search.input", "search.replay")
	forms.defaults(func(a *App, id string, v map[string]string) {
		shown := blame.New()
		if s := a.current(); s != nil && s.current() != nil {
			shown = s.current().blame
		}
		maps.Copy(v, shown.FormValues(id))
	}, "blame.columns", "blame.select", "blame.move", "blame.open")
	forms.defaults(fixedFields(map[string]string{"direction": "next"}), "sidebar.navigate")
	forms.defaults(fixedFields(map[string]string{"direction": "reset", "value": "1"}), "image.zoom")
	forms.defaults(fixedFields(map[string]string{"direction": "next"}), "diff.navigate")
	forms.defaults(fixedFields(map[string]string{"target": "text"}), "search.input")
	forms.defaults(withFormPage(func(p *page, v map[string]string) { history.FileDefaults(v, p.onlyFile, p.timeline.Follow()) }), "file.history.configure")
	forms.defaults(withFormPage(func(p *page, v map[string]string) {
		if outline := p.fileBody.Outline(); outline != nil {
			v["query"], v["target"] = outline.Filter(), ""
		}
	}), "markdown.toc")
	forms.defaults(func(a *App, id string, v map[string]string) {
		presentation.EditorDefaults(v, a.prefs.Layout, a.prefs.Wrap, a.prefs.DiffContext)
	}, "editor.configure")
	forms.defaults(withFormPage(func(p *page, v map[string]string) { v["expanded"] = strconv.FormatBool(!p.info.Focused()) }), "layout.detail")
	forms.defaults(fixedFields(map[string]string{"mode": "tree"}), "detail.mode")
	forms.defaults(fixedFields(map[string]string{"reveal": "true"}), "search.select", "search.navigate")
	forms.defaults(func(a *App, id string, v map[string]string) {
		p := a.formPage()
		if p == nil {
			search.SelectionDefaults(v, pagekind.NoList, nil)
			return
		}
		search.SelectionDefaults(v, p.kind.Traits().List, func() (string, string) { return resultProjectionToken(p), resultSelectionToken(p) })
	}, "search.select")
	forms.defaults(func(a *App, id string, v map[string]string) {
		scope := ""
		if p := a.formPage(); p != nil {
			scope = p.Scope
		}
		v["side"] = pages.SideDefault(scope)
	}, "file.side")
	forms.defaults(fixedFields(map[string]string{"mode": "source"}), "file.view")
	forms.defaults(func(a *App, id string, v map[string]string) {
		p := a.formPage()
		history.FoldDefaults(v, p != nil && hasHistory(p), func() string { return historyProjectionToken(p) })
	}, "history.fold")
	forms.defaults(func(a *App, id string, v map[string]string) {
		p := a.formPage()
		if p == nil {
			history.SelectionDefaults(v, "", nil)
			return
		}
		history.SelectionDefaults(v, p.commit.OID, func() (string, string) { return historyProjectionToken(p), historySelectionToken(p) })
	}, "history.select")
	forms.defaults(fixedFields(map[string]string{"repository": "", "page": "", "generation": ""}), "task.cancel")
	forms.defaults(func(a *App, id string, v map[string]string) {
		if a.current() != nil {
			v["repository"] = a.repositoryCommandKey(a.current())
		}
	}, "repo.activate", "repo.close", "page.activate", "page.close")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["kind"], v["enabled"], v["direction"] = "commit", "true", "up"
		if p := a.formPage(); p != nil {
			v["target"] = p.commit.OID
		}
	}, "favorite.set", "favorite.move")
	forms.defaults(func(a *App, id string, v map[string]string) {
		var records []search.Record
		if s := a.current(); s != nil {
			records = a.prefs.Searches[recordKey(s.repo)]
		}
		search.RecordDefaults(v, records)
	}, "search.record.manage")
	forms.defaults(func(a *App, id string, v map[string]string) {
		p := a.formPage()
		if p == nil {
			sidebar.CommandDefaults(v, sidebar.State{}, false)
			return
		}
		sidebar.CommandDefaults(v, p.sidebar, true)
	}, "sidebar.configure")
	forms.defaults(func(a *App, id string, v map[string]string) {
		maps.Copy(v, a.logs.FormValues(a.logsHost(), id))
	}, "diagnostics.open", "diagnostics.close", "diagnostics.refresh", "diagnostics.cancel", "diagnostics.filter", "diagnostics.filters.clear", "diagnostics.follow", "diagnostics.select", "diagnostics.task", "diagnostics.detail.close", "diagnostics.section", "diagnostics.wrap", "diagnostics.find", "diagnostics.find.move", "diagnostics.find.close", "diagnostics.copy", "diagnostics.export", "diagnostics.clean", "diagnostics.settings", "diagnostics.operations")
	forms.defaults(func(a *App, id string, v map[string]string) {
		a.contentPanelValues(v)
	}, "content.find", "content.find.move", "content.find.close", "content.goto", "content.goto.apply", "content.goto.close")
	forms.defaults(func(a *App, id string, v map[string]string) {
		maps.Copy(v, a.versions.State.FormValues())
	}, "navigation.files.open", "navigation.files.configure", "navigation.files.load", "navigation.files.filter", "navigation.files.select", "navigation.files.activate", "navigation.files.cancel", "navigation.files.close")
	forms.defaults(func(a *App, id string, v map[string]string) {
		catalog.EditDefaults(v, a.catalog.Fresh(v["repository"]))
	}, "catalog.edit")
	forms.defaults(func(a *App, id string, v map[string]string) { catalog.SourceDefaults(v, a.catalog.Snapshot()) }, "repo.source.configure", "repo.source.select")
}
