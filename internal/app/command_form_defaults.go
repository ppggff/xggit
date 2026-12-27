package app

// Registration. Supply defaults from the owning features and the current page.

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"

	"xggit/internal/feature/blame"
	"xggit/internal/feature/files"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/palette"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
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

func fileDefaults(history bool) formDefaults {
	return func(a *App, _ string, v map[string]string) {
		if s := a.current(); s != nil && s.current() != nil {
			locations := openingLocations{page: s.current()}
			v["revision"], v["path"] = locations.File(history, "", "")
		}
	}
}

func registerDefaults(forms commandForms) {
	forms.initial(fileDefaults(true), "file.history")
	forms.initial(fileDefaults(false), "file.blame")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["target"] = a.commandLibrary.Save().Selected
	}, "commands.library.open", "commands.library.select")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["query"], v["kind"], v["source"] = a.commandLibrary.Query(), palette.LibraryKind(a.commandLibrary.Kind()), palette.LibrarySource(a.commandLibrary.Source())
	}, "commands.library.open")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["query"], v["kind"] = a.commandLibrary.Query(), palette.LibraryKind(a.commandLibrary.Kind())
		v["source"] = palette.LibrarySource(a.commandLibrary.Source())
		v["projectionToken"] = ""
	}, "commands.library.filter")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["mode"], v["target"], v["fields"], v["projectionToken"] = "select", "ui.state", "[]", ""
	}, "commands.form")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["panel"] = "commands"
	}, "panel.close")
	forms.initial(func(a *App, id string, v map[string]string) {
		if s := a.current(); s != nil && s.current() != nil {
			page := s.current()
			v["target"] = page.commit.OID
			if page.timeline.Row() >= 0 && page.timeline.Row() < page.timeline.Visible() {
				v["target"] = page.timeline.VisibleID(page.timeline.Row())
			}
		}
	}, "message.open", "history.related.open")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["mode"], v["format"] = "all", "csv"
		v["projectionToken"], v["selectionToken"] = "", ""
	}, "results.export")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["revision"] = ""
	}, "artifact.export")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["scope"] = "page"
		v["kind"] = "hash"
		if s := a.current(); s != nil && s.current() != nil {
			v["target"] = s.current().commit.OID
		}
		v["revision"] = ""
	}, "clipboard.copy")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["mode"] = "next"
	}, "history.load")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["mode"] = "only"
		if s := a.current(); s != nil {
			for _, ref := range s.refs {
				if ref.Name == "refs/heads/"+s.repo.Branch && ref.IsCommit() {
					v["target"] = ref.Name
				}
			}
		}
	}, "history.scope")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["sort"] = "date"
		if s := a.current(); s != nil && s.current().timeline.Criteria().Order == "topo" {
			v["sort"] = "topo"
		}
	}, "history.order")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["target"] = "all"
	}, "history.condition.remove")
	forms.initial(func(a *App, id string, v map[string]string) {
		if s := a.current(); s != nil && s.current() != nil && s.current().kind == pagekind.Search {
			v["kind"] = "code"
		}
	}, "history.search")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["mode"], v["kind"], v["query"], v["name"] = "new", "author", "", ""
	}, "identity.search")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["kind"] = "diff"
	}, "artifact.open")
	forms.initial(func(a *App, id string, v map[string]string) {
		var shown *files.Page
		if s := a.current(); s != nil && s.current() != nil {
			list := a.filesPage(s.current())
			shown = &list
		}
		maps.Copy(v, files.Defaults(id, shown))
	}, "files.filter", "files.scope", "files.sort", "files.layout")
	forms.initial(func(a *App, id string, v map[string]string) {
		// revision is an optional reference CAS, not the file-reading version.
		v["revision"] = ""
		if s := a.current(); s != nil {
			v["worktree"] = s.repo.Path
		}
	}, "history.locate", "tag.open")
	forms.initial(func(a *App, id string, v map[string]string) {
		v["path"] = ""
	}, "repo.open")
	forms.initial(func(a *App, id string, v map[string]string) {
		if s := a.current(); s != nil {
			v["path"] = s.repo.Path
		}
	}, "worktree.activate")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["query"], v["scope"], v["result"] = a.operations.State.Query(), a.operations.State.Scope(), a.operations.State.Result()
	}, "operations.filter")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["target"], v["visible"] = a.operations.State.Expanded(), "true"
	}, "operations.select")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["target"] = a.operations.State.Expanded()
	}, "operations.diagnostics", "operations.receipts")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["target"], v["fields"], v["projectionToken"] = "local", "[]", ""
	}, "repo.draft")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["fields"], v["projectionToken"] = "[]", ""
	}, "theme.draft")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["fields"], v["projectionToken"] = "[]", ""
	}, "settings.edit")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["query"], v["category"], v["projectionToken"] = a.navigator.Query(), navigator.CategoryID(a.navigator.Category()), ""
	}, "navigation.input")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["target"], v["direction"], v["projectionToken"] = "", "next", ""
	}, "navigation.select")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["target"], v["fields"] = "", "[]"
	}, "commands.open")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["path"] = a.connections.State.Form().Path
	}, "repo.ssh.open")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["kind"] = "local-git"
		v["path"], v["git"] = "", ""
		if a.catalog.State.Shown().Selected != "" {
			v["repository"] = a.catalog.State.Shown().Selected
		}
	}, "catalog.open", "catalog.filter", "catalog.select", "catalog.draft", "catalog.add", "catalog.edit", "catalog.activate", "catalog.close", "catalog.remove", "catalog.restore", "catalog.section", "catalog.profile.select", "catalog.profile.draft")
	profile := func(kind string, chooseKind bool) formDefaults {
		return func(a *App, id string, v map[string]string) {
			target := "new"
			if parts := strings.SplitN(a.catalog.State.Shown().ProfileSelected, "/", 2); len(parts) == 2 && parts[0] == kind {
				target = parts[1]
			}
			draft := a.catalog.Profile(kind, target)
			v["target"] = target
			v["kind"], v["name"], v["git"], v["python"], v["host"], v["user"], v["port"], v["connection"] = draft.Backend, draft.Name, draft.Git, draft.Python, draft.Host, draft.User, draft.Port, draft.Connection
			v["adapter"] = draft.Adapter
			if draft.Backend == "local-git" {
				v["adapter"] = "local"
			}
			if chooseKind {
				v["kind"] = kind
			}
		}
	}
	forms.defaults(profile("connection", false), "connection.probe", "connection.configure", "connection.remove")
	forms.defaults(profile("execution", false), "execution.configure", "execution.remove")
	forms.defaults(profile("execution", true), "catalog.profile.select", "catalog.profile.draft")
	theme := func(useDraft bool) formDefaults {
		return func(a *App, id string, v map[string]string) {
			v["target"] = a.prefs.Theme
			v["path"] = ""
			if a.themes.State.Open() {
				var draft string
				draft, v["name"], v["role"], v["color"] = a.themes.State.Edited()
				if useDraft && draft != "" {
					v["target"] = draft
				}
			}
		}
	}
	forms.defaults(theme(true), "theme.export", "theme.delete")
	forms.defaults(theme(false), "theme.filter", "theme.role.select", "theme.role.move", "theme.group", "theme.editor", "theme.duplicate", "theme.edit", "theme.draft", "theme.preview", "theme.save", "theme.cancel", "theme.reset", "theme.select", "theme.apply", "theme.import")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["target"] = "history-search"
	}, "ui.focus")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["direction"] = "next"
	}, "search.navigate")
	forms.defaults(func(a *App, id string, v map[string]string) {
		if s := a.current(); s != nil && s.current() != nil {
			maps.Copy(v, s.current().search.FormValues())
		}
	}, "search.columns", "search.record.manage", "search.select", "search.navigate", "search.open", "search.input", "search.replay")
	forms.defaults(func(a *App, id string, v map[string]string) {
		shown := blame.New()
		if s := a.current(); s != nil && s.current() != nil {
			shown = s.current().blame
		}
		maps.Copy(v, shown.FormValues(id))
	}, "blame.columns", "blame.select", "blame.move", "blame.open")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["direction"] = "next"

	}, "sidebar.navigate")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["direction"], v["value"] = "reset", "1"

	}, "image.zoom")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["direction"] = "next"

	}, "diff.navigate")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["target"] = "text"

	}, "search.input")
	forms.defaults(func(a *App, id string, v map[string]string) {
		if a.current() != nil && a.current().current() != nil {
			q := a.current().current()
			v["onlyFile"], v["follow"] = strconv.FormatBool(q.onlyFile), strconv.FormatBool(q.timeline.Follow())
		}
	}, "file.history.configure")
	forms.defaults(func(a *App, id string, v map[string]string) {
		if a.current() != nil && a.current().current() != nil && a.current().current().fileBody.Outline() != nil {
			v["query"] = a.current().current().fileBody.Outline().Filter()
			v["target"] = ""
		}
	}, "markdown.toc")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["scope"] = "defaults"
		v["columns"] = "2"
		if a.prefs.Layout == 1 {
			v["columns"] = "1"
		}
		v["wrapEditor"] = "diff"
		v["wrap"] = strconv.FormatBool(a.prefs.Wrap)
		v["context"] = preferences.DiffContext(a.prefs.DiffContext)

	}, "editor.configure")
	forms.defaults(func(a *App, id string, v map[string]string) {
		if a.current() != nil && a.current().current() != nil {
			v["expanded"] = strconv.FormatBool(!a.current().current().info.Focused())
		}
	}, "layout.detail")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["mode"] = "tree"

	}, "detail.mode")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["reveal"] = "true"

	}, "search.select", "search.navigate")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["mode"] = "replace"
		if a.current() != nil && a.current().current() != nil && a.current().current().kind == pagekind.Search {
			page := a.current().current()
			v["projectionToken"], v["selectionToken"] = resultProjectionToken(page), resultSelectionToken(page)
		}

	}, "search.select")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["side"] = "old"
		if a.current() != nil && a.current().current() != nil && a.current().current().Scope == "conflicts" {
			v["side"] = "ours"
		}

	}, "file.side")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["mode"] = "source"

	}, "file.view")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["mode"], v["target"] = "collapse-all", ""
		if s := a.current(); s != nil && s.current() != nil && hasHistory(s.current()) {
			v["projectionToken"] = historyProjectionToken(s.current())
		}

	}, "history.fold")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["mode"], v["commits"] = "replace", "[]"
		if s := a.current(); s != nil && s.current() != nil {
			page := s.current()
			v["projectionToken"], v["selectionToken"] = historyProjectionToken(page), historySelectionToken(page)
			if historyread.FixedRevision(page.commit.OID) {
				data, _ := json.Marshal([]string{page.commit.OID})
				v["commits"] = string(data)
			}
		}

	}, "history.select")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["repository"], v["page"], v["generation"] = "", "", ""

	}, "task.cancel")
	forms.defaults(func(a *App, id string, v map[string]string) {
		if a.current() != nil {
			v["repository"] = a.repositoryCommandKey(a.current())
		}
	}, "repo.activate", "repo.close", "page.activate", "page.close")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["kind"], v["enabled"], v["direction"] = "commit", "true", "up"
		if s := a.current(); s != nil && s.current() != nil {
			v["target"] = s.current().commit.OID
		}

	}, "favorite.set", "favorite.move")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["mode"], v["target"] = "star", ""
		if s := a.current(); s != nil {
			xs := a.prefs.Searches[recordKey(s.repo)]
			if len(xs) > 0 {
				v["target"] = xs[0].ID
			}
		}

	}, "search.record.manage")
	forms.defaults(func(a *App, id string, v map[string]string) {
		v["group"], v["reset"] = "", "false"
		if s := a.current(); s != nil {
			v["sort"], v["mode"], v["query"] = s.current().sidebar.BaseOrder(), s.current().sidebar.ModeID(), s.current().sidebar.Filter()
			v["foldersFirst"] = strconv.FormatBool(s.current().sidebar.FoldersFirst())
		}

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
		// The form submits the metadata it displays. A blank program means no
		// program edit; generic navigation direction/SSH defaults do not apply.
		draft := a.catalog.Fresh(v["repository"])
		v["name"], v["group"], v["favorite"] = draft.Name, draft.Group, strconv.FormatBool(draft.Favorite)
		v["direction"], v["git"], v["python"] = "", "", ""
		v["projectionToken"] = ""
	}, "catalog.edit")
	forms.defaults(func(a *App, id string, v map[string]string) {
		// Omitted source fields keep their applied values in the resolver.
		// Current file/search and unrelated SSH drafts are not source inputs.
		key := v["repository"]
		if a.catalog.Store() != nil {
			if ref, ok := a.catalog.Store().Snapshot().Resolve(key); ok {
				key = ref.SourceID
			}
		}
		draft := a.catalog.Fresh(key)
		for _, field := range []string{"kind", "path", "host", "user", "port", "git", "python", "adapter", "connection", "execution", "projectionToken"} {
			v[field] = ""
		}
		v["repository"], v["target"] = key, key
		v["name"], v["group"], v["favorite"] = draft.Name, draft.Group, strconv.FormatBool(draft.Favorite)
	}, "repo.source.configure", "repo.source.select")
}
