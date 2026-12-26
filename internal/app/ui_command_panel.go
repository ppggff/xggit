package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"xggit/internal/feature/navigator"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandview"
	"xggit/internal/feature"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/files"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/refname"
	"xggit/internal/searchterm"
	"xggit/internal/stdreader"
)

type uiCommandPanel struct {
	pageTarget                                    uint64
	panelSession, readingVersion, bodyFocusSerial uint64
	bodyReveal                                    bool
	open                                          bool
	id                                            string
	values                                        map[string]string
	result                                        cmdexec.Result
	resultJSON                                    string
	resultKey                                     string
	outputLimited                                 bool
	outputExpanded                                bool
	formRevision                                  uint64
	inputSession                                  uint64
	output                                        *commandText
	outputReading                                 *stdreader.ReadingState
	scroll                                        commandview.Reading
	lastPoll                                      time.Time
}

func (a *App) selectPanelCommand(id string) {
	a.commands.panel.inputSession++
	a.commands.panel.id = id
	a.commands.panel.values = a.commandFormDefaults(id)
	a.bindPanelPage()
	a.commands.panel.formRevision++
}
func (a *App) commandFormDefaults(id string) map[string]string {
	p := &uiCommandPanel{id: id, values: map[string]string{}}
	if sequenceCommandID(id) {
		d, _ := a.formDefinition(id)
		for _, pdef := range d.Parameters {
			if pdef.Type == "boolean" {
				p.values[pdef.Name] = "false"
			}
			if pdef.Type == "string[]" {
				p.values[pdef.Name] = "[]"
			}
			if pdef.Required && len(pdef.Enum) > 0 {
				p.values[pdef.Name] = pdef.Enum[0]
			}
		}
		return commandValuesFor(a, id, p.values)
	}

	if s := a.current(); s != nil {
		p.values["repository"] = s.repo.Identity()
		if page := s.current(); page != nil {
			p.values["page"] = page.id
			p.values["query"] = page.timeline.Draft().Text()
			p.values["kind"] = searchterm.KindID(page.timeline.Draft().Kind())
			p.values["regexp"] = strconv.FormatBool(page.timeline.Draft().Regexp())
			if page.timeline.Draft().Kind() == gitread.ExpressionKind { // as in the search bar: a new condition starts empty
				p.values["query"], p.values["regexp"] = "", "false"
			}
			p.values["path"] = page.currentPath
			p.values["revision"] = codeSearchRevision(s, page)
			if id == "file.history" || id == "file.blame" {
				rev, file := commandFileSource(id, page, cmdexec.Args{})
				p.values["revision"], p.values["path"] = rev, file
			}
		}
	}
	switch id {
	case "commands.library.open", "commands.library.select":
		p.values["target"] = a.commands.library.snapshot().Selected
		if id == "commands.library.open" {
			p.values["query"], p.values["kind"], p.values["source"] = a.commands.library.query, commandLibraryKind(a.commands.library.kind), commandLibrarySource(a.commands.library.source)
		}
	case "commands.library.filter":
		p.values["query"], p.values["kind"] = a.commands.library.query, commandLibraryKind(a.commands.library.kind)
		p.values["source"] = commandLibrarySource(a.commands.library.source)
		p.values["projectionToken"] = ""
	case "commands.form":
		p.values["mode"], p.values["target"], p.values["fields"], p.values["projectionToken"] = "select", "ui.state", "[]", ""
	case "panel.close":
		p.values["panel"] = "commands"
	case "message.open", "history.related.open":
		if s := a.current(); s != nil && s.current() != nil {
			page := s.current()
			p.values["target"] = page.commit.OID
			if page.timeline.Row() >= 0 && page.timeline.Row() < page.timeline.Visible() {
				p.values["target"] = page.timeline.VisibleID(page.timeline.Row())
			}
		}
	case "results.export":
		p.values["mode"], p.values["format"] = "all", "csv"
		p.values["projectionToken"], p.values["selectionToken"] = "", ""
	case "artifact.export":
		p.values["revision"] = ""
	case "clipboard.copy":
		p.values["scope"] = "page"
		p.values["kind"] = "hash"
		if s := a.current(); s != nil && s.current() != nil {
			p.values["target"] = s.current().commit.OID
		}
		p.values["revision"] = ""
	case "history.load":
		p.values["mode"] = "next"
	case "history.scope":
		p.values["mode"] = "only"
		if s := a.current(); s != nil {
			for _, ref := range s.refs {
				if ref.Name == "refs/heads/"+s.repo.Branch && ref.IsCommit() {
					p.values["target"] = ref.Name
				}
			}
		}
	case "history.order":
		p.values["sort"] = "date"
		if s := a.current(); s != nil && s.current().timeline.Criteria().Order == "topo" {
			p.values["sort"] = "topo"
		}
	case "history.condition.remove":
		p.values["target"] = "all"
	case "history.search":
		if s := a.current(); s != nil && s.current() != nil && s.current().kind == pagekind.Search {
			p.values["kind"] = "code"
		}
	case "identity.search":
		p.values["mode"], p.values["kind"], p.values["query"], p.values["name"] = "new", "author", "", ""
	case "artifact.open":
		p.values["kind"] = "diff"
	case "files.filter", "files.scope", "files.sort", "files.layout":
		var shown *files.Page
		if s := a.current(); s != nil && s.current() != nil {
			list := a.filesPage(s.current())
			shown = &list
		}
		maps.Copy(p.values, files.Defaults(id, shown))
	case "history.locate", "tag.open":
		// revision is an optional reference CAS, not the file-reading version.
		p.values["revision"] = ""
		if s := a.current(); s != nil {
			p.values["worktree"] = s.repo.Path
		}
	case "repo.open":
		p.values["path"] = ""
	case "worktree.activate":
		if s := a.current(); s != nil {
			p.values["path"] = s.repo.Path
		}
	}
	if s := a.current(); s != nil && s.current() != nil {
		p.values["context"] = a.pageDiffContext(s.current())
	}
	server := a.connections.State.Form()
	p.values["host"] = server.Host
	p.values["user"] = server.User
	p.values["port"] = server.Port
	p.values["git"] = server.Git
	p.values["python"] = server.Python
	p.values["adapter"] = server.Adapter
	if id == "repo.ssh.open" {
		p.values["path"] = server.Path
	}
	if strings.HasPrefix(id, "catalog.") {
		p.values["kind"] = "local-git"
		p.values["path"], p.values["git"] = "", ""
		if a.catalog.State.Shown().Selected != "" {
			p.values["repository"] = a.catalog.State.Shown().Selected
		}
	}
	if strings.HasPrefix(id, "execution.") || strings.HasPrefix(id, "connection.") || strings.HasPrefix(id, "catalog.profile.") {
		kind := "execution"
		if strings.HasPrefix(id, "connection.") {
			kind = "connection"
		}
		target := "new"
		if parts := strings.SplitN(a.catalog.State.Shown().ProfileSelected, "/", 2); len(parts) == 2 && parts[0] == kind {
			target = parts[1]
		}
		draft := a.catalog.Profile(kind, target)
		p.values["target"] = target
		p.values["kind"], p.values["name"], p.values["git"], p.values["python"], p.values["host"], p.values["user"], p.values["port"], p.values["connection"] = draft.Backend, draft.Name, draft.Git, draft.Python, draft.Host, draft.User, draft.Port, draft.Connection
		p.values["adapter"] = draft.Adapter
		if draft.Backend == "local-git" {
			p.values["adapter"] = "local"
		}
		if strings.HasPrefix(id, "catalog.profile.") {
			p.values["kind"] = kind
		}
	}
	if strings.HasPrefix(id, "theme.") {
		p.values["target"] = a.prefs.Theme
		p.values["path"] = ""
		if a.themes.State.Open() {
			var draft string
			draft, p.values["name"], p.values["role"], p.values["color"] = a.themes.State.Edited()
			if (id == "theme.export" || id == "theme.delete") && draft != "" {
				p.values["target"] = draft
			}
		}
	}
	p.values["executable"] = a.prefs.GitExecutable
	if a.settings.State.Open() {
		p.values["executable"] = a.settings.State.Form().GitExecutable
	}
	if id == "ui.focus" {
		p.values["target"] = "history-search"
	}
	p.values["direction"] = "all"
	if id == "search.navigate" {
		p.values["direction"] = "next"
	}
	shown := blame.New()
	if s := a.current(); s != nil && s.current() != nil {
		page := s.current()
		shown = page.blame
		if strings.HasPrefix(id, "search.") {
			maps.Copy(p.values, page.search.FormValues())
		}
	}
	if strings.HasPrefix(id, "blame.") {
		maps.Copy(p.values, shown.FormValues(id))
	}
	if id == "sidebar.navigate" {
		p.values["direction"] = "next"
	}
	if id == "image.zoom" {
		p.values["direction"], p.values["value"] = "reset", "1"
	}
	if id == "diff.navigate" {
		p.values["direction"] = "next"
	}
	if id == "search.input" {
		p.values["target"] = "text"
	}
	if id == "file.history.configure" && a.current() != nil && a.current().current() != nil {
		q := a.current().current()
		p.values["onlyFile"], p.values["follow"] = strconv.FormatBool(q.onlyFile), strconv.FormatBool(q.timeline.Follow())
	}
	if id == "markdown.toc" && a.current() != nil && a.current().current() != nil && a.current().current().fileBody.Outline() != nil {
		p.values["query"] = a.current().current().fileBody.Outline().Filter()
		p.values["target"] = ""
	}
	if id == "editor.configure" {
		p.values["scope"] = "defaults"
		p.values["columns"] = "2"
		if a.prefs.Layout == 1 {
			p.values["columns"] = "1"
		}
		p.values["wrapEditor"] = "diff"
		p.values["wrap"] = strconv.FormatBool(a.prefs.Wrap)
		p.values["context"] = preferences.DiffContext(a.prefs.DiffContext)
	}
	p.values["tabWidth"] = strconv.Itoa(a.prefs.TabSize)
	p.values["whitespace"] = strconv.FormatBool(a.prefs.ShowWhitespace)
	p.values["visible"] = "true"
	p.values["expanded"] = "true"
	p.values["panel"] = "sidebar"
	if id == "layout.detail" && a.current() != nil && a.current().current() != nil {
		p.values["expanded"] = strconv.FormatBool(!a.current().current().info.Focused())
	}
	if id == "detail.mode" {
		p.values["mode"] = "tree"
	}
	if id == "search.select" || id == "search.navigate" {
		p.values["reveal"] = "true"
	}
	if id == "search.select" {
		p.values["mode"] = "replace"
		if a.current() != nil && a.current().current() != nil && a.current().current().kind == pagekind.Search {
			page := a.current().current()
			p.values["projectionToken"], p.values["selectionToken"] = resultProjectionToken(page), resultSelectionToken(page)
		}
	}
	if id == "file.side" {
		p.values["side"] = "old"
		if a.current() != nil && a.current().current() != nil && a.current().current().Scope == "conflicts" {
			p.values["side"] = "ours"
		}
	}
	if id == "file.view" {
		p.values["mode"] = "source"
	}
	p.values["tree"] = "sidebar"
	if id == "history.fold" {
		p.values["mode"], p.values["target"] = "collapse-all", ""
		if s := a.current(); s != nil && s.current() != nil && hasHistory(s.current()) {
			p.values["projectionToken"] = historyProjectionToken(s.current())
		}
	}
	if id == "history.select" {
		p.values["mode"], p.values["commits"] = "replace", "[]"
		if s := a.current(); s != nil && s.current() != nil {
			page := s.current()
			p.values["projectionToken"], p.values["selectionToken"] = historyProjectionToken(page), historySelectionToken(page)
			if historyread.FixedRevision(page.commit.OID) {
				data, _ := json.Marshal([]string{page.commit.OID})
				p.values["commits"] = string(data)
			}
		}
	}
	if id == "task.cancel" {
		p.values["repository"], p.values["page"], p.values["generation"] = "", "", ""
	}
	if workspaceCommand(id) && a.current() != nil {
		p.values["repository"] = a.repositoryCommandKey(a.current())
	}

	if id == "favorite.set" || id == "favorite.move" {
		p.values["kind"], p.values["enabled"], p.values["direction"] = "commit", "true", "up"
		if s := a.current(); s != nil && s.current() != nil {
			p.values["target"] = s.current().commit.OID
		}
	}
	if id == "search.record.manage" {
		p.values["mode"], p.values["target"] = "star", ""
		if s := a.current(); s != nil {
			xs := a.prefs.Searches[recordKey(s.repo)]
			if len(xs) > 0 {
				p.values["target"] = xs[0].ID
			}
		}
	}
	if id == "sidebar.configure" {
		p.values["group"], p.values["reset"] = "", "false"
		if s := a.current(); s != nil {
			p.values["sort"], p.values["mode"], p.values["query"] = s.current().sidebar.BaseOrder(), s.current().sidebar.ModeID(), s.current().sidebar.Filter()
			p.values["foldersFirst"] = strconv.FormatBool(s.current().sidebar.FoldersFirst())
		}
	}
	if strings.HasPrefix(id, "diagnostics.") {
		maps.Copy(p.values, a.logs.FormValues(a.logsHost(), id))
	}
	a.contentPanelValues(id, p)
	if strings.HasPrefix(id, "navigation.files.") {
		maps.Copy(p.values, a.versions.State.FormValues())
	}
	switch id {
	case "operations.filter":
		p.values["query"], p.values["scope"], p.values["result"] = a.operations.State.Query(), a.operations.State.Scope(), a.operations.State.Result()
	case "operations.select":
		p.values["target"], p.values["visible"] = a.operations.State.Expanded(), "true"
	case "operations.diagnostics", "operations.receipts":
		p.values["target"] = a.operations.State.Expanded()
	case "repo.draft":
		p.values["target"], p.values["fields"], p.values["projectionToken"] = "local", "[]", ""
	case "theme.draft":
		p.values["fields"], p.values["projectionToken"] = "[]", ""
	case "settings.edit":
		p.values["fields"], p.values["projectionToken"] = "[]", ""
	case "navigation.input":
		p.values["query"], p.values["category"], p.values["projectionToken"] = a.navigator.Query(), navigator.CategoryID(a.navigator.Category()), ""
	case "navigation.select":
		p.values["target"], p.values["direction"], p.values["projectionToken"] = "", "next", ""
	case "commands.open":
		p.values["target"], p.values["fields"] = "", "[]"
	}
	if id == "catalog.edit" {
		// The form submits the metadata it displays. A blank program means no
		// program edit; generic navigation direction/SSH defaults do not apply.
		draft := a.catalog.Fresh(p.values["repository"])
		p.values["name"], p.values["group"], p.values["favorite"] = draft.Name, draft.Group, strconv.FormatBool(draft.Favorite)
		p.values["direction"], p.values["git"], p.values["python"] = "", "", ""
		p.values["projectionToken"] = ""
	}
	if catalogSourceCommand(id) {
		// Omitted source fields keep their applied values in the resolver.
		// Current file/search and unrelated SSH drafts are not source inputs.
		key := p.values["repository"]
		if a.catalog.Store() != nil {
			if ref, ok := a.catalog.Store().Snapshot().Resolve(key); ok {
				key = ref.SourceID
			}
		}
		draft := a.catalog.Fresh(key)
		for _, field := range []string{"kind", "path", "host", "user", "port", "git", "python", "adapter", "connection", "execution", "projectionToken"} {
			p.values[field] = ""
		}
		p.values["repository"], p.values["target"] = key, key
		p.values["name"], p.values["group"], p.values["favorite"] = draft.Name, draft.Group, strconv.FormatBool(draft.Favorite)
	}
	return commandValuesFor(a, id, p.values)
}
func (a *App) setCommandPanelResult(result cmdexec.Result) {
	p := &a.commands.panel
	p.result = result
	if state, ok := result.Data.(UIStateSnapshot); ok {
		state.CommandOutput.ProjectionToken = ""
		state.Readers = slices.DeleteFunc(slices.Clone(state.Readers), func(r UIReaderState) bool { return r.Scope == "command-output" })
		result.Data = state
	}

	data, _ := json.Marshal(result)
	limited := len(data) > commandPreviewBytes
	if !limited {
		var pretty bytes.Buffer
		_ = json.Indent(&pretty, data, "", "  ")
		if pretty.Len() <= commandPreviewBytes {
			data = pretty.Bytes()
		} else {
			limited = true
		}
	}
	text := string(data)
	if text != p.resultJSON {
		p.outputReading = nil
		p.resultJSON = text
		p.resultKey = fmt.Sprintf("%x", sha256.Sum256(data))
		p.outputExpanded = false
		p.outputLimited = limited
		if limited {
			p.output = newCommandText("state-preview.txt", string(commandJSONPreview(data)))
		} else {
			p.output = newCommandText("state.json", string(data))
		}
		reading := p.output.index.View(stdreader.ReadingState{}).Reading
		p.outputReading = cloneCommandReading(&reading)
	}

}
func (a *App) panelCommandArguments(spec UICommandSpec) json.RawMessage {
	values := map[string]any{}
	for _, param := range spec.Parameters {
		if !catalogWriteFormField(spec.ID, param.Name, a.commands.panel.values) {
			continue
		}
		if !auxiliaryFormField(spec.ID, param.Name) {
			continue
		}
		if !clipboardFormField(spec.ID, param.Name, a.commands.panel.values) {
			continue
		}
		if !preferenceFormField(spec.ID, param.Name, a.commands.panel.values) {
			continue
		}
		if !a.readingPresentationFormField(spec.ID, param.Name) {
			continue
		}
		if spec.ID == "history.fold" && !history.FoldField(a.commands.panel.values["mode"], param.Name) {
			continue
		}
		if spec.ID == "history.scope" && !history.ScopeField(a.commands.panel.values["mode"], param.Name) {
			continue
		}
		if spec.ID == "search.select" && !search.AsksToSelect(param.Name, a.commands.panel.values["mode"]) {
			continue
		}
		if spec.ID == "history.select" && !history.SelectionField(a.commands.panel.values["mode"], param.Name) {
			continue
		}
		value := a.commands.panel.values[param.Name]
		if param.Type == "string[]" || param.Type == "object[]" || param.Type == "object" {
			if value != "" {
				values[param.Name] = json.RawMessage(value)
			}
			continue
		}
		if param.Type == "integer" {
			if value == "" {
				continue
			}
			v, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				values[param.Name] = value
			} else {
				values[param.Name] = v
			}
			continue
		}
		if param.Type == "boolean" {
			v, _ := strconv.ParseBool(value)
			values[param.Name] = v
		} else if value != "" || (spec.ID == "catalog.edit" || spec.ID == "repo.source.configure") && (param.Name == "name" || param.Name == "group") || param.Name == "query" || param.Name == "executable" || spec.ID == "content.goto" || spec.ID == "diagnostics.filter" || spec.ID == "navigation.files.configure" || param.Required {
			values[param.Name] = value
		}
	}
	data, _ := json.Marshal(values)
	return data
}

func catalogWriteFormField(id, name string, values map[string]string) bool {
	if id != "catalog.edit" || values["direction"] == "" {
		return true
	}
	return name == "repository" || name == "direction" || name == "projectionToken"
}
func (a *App) commandSuggestions(id, name string) []string {
	if (id == "commands.form" || id == "commands.open") && name == "target" {
		out := make([]string, commandObservationCount())
		for i := range out {
			out[i] = commandObservationDefinition(i).ID
		}
		return out
	}
	if id == "navigation.select" && name == "target" {
		out := []string{}
		for i := range a.navigator.Count() {
			out = append(out, a.navigator.Candidate(i).ID)
		}
		return out
	}
	if (id == "results.export" || id == "artifact.export") && (name == "revision" || name == "projectionToken" || name == "selectionToken") {
		return nil
	}
	if id == "clipboard.copy" && (name == "target" || name == "revision") {
		return a.clipboardSuggestions(name)
	}
	if id == "task.cancel" && name == "job" {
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
	}
	if id == "navigation.recent.open" && name == "target" {
		out := []string{}
		if s := a.panelOwnerContext(); s != nil {
			for _, v := range a.recentPageStates(s) {
				if v.Disabled == "" {
					out = append(out, v.ID)
				}
			}
		}
		return out
	}
	if strings.HasPrefix(id, "navigation.files.") && name == "path" {
		return a.versions.State.Paths()
	}
	if strings.HasPrefix(id, "diagnostics.") {
		return a.logs.Suggestions(id, name)
	}
	out := commandSuggestionList{needle: a.commands.panel.values[name]}
	switch name {
	case "adapter":
		out.add("ssh-native", "ssh-helper", "local")
	case "repository":
		for _, s := range a.sessions.All() {
			key := s.repo.Identity()
			if workspaceCommand(id) || id == "task.cancel" {
				key = a.repositoryCommandKey(s)
			}
			out.add(key)
		}
	case "page":
		for _, s := range a.sessions.All() {
			for _, p := range s.pages.All() {
				out.add(p.id)
			}
		}
	case "group":
		if id == "sidebar.configure" {
			if s := a.preferencePanelOwner(); s != nil {
				for _, g := range sidebar.NewReport(s.current().sidebar, s.referenceLookup().remoteGroups).Groups {
					out.add(g.ID)
				}
			}
		}
	case "sort":
		if id == "sidebar.configure" {
			if group := sidebar.GroupName(a.commands.panel.values["group"]); group != "" {
				for _, choice := range sidebar.Choices(group) {
					out.add(sidebar.OrderID(choice))
				}
			} else {
				out.add("name", "recent")
			}
		}
	case "mode":
		if id == "sidebar.configure" {
			out.add("all", "references", "hidden")
		}
	case "target":
		if id == "favorite.set" || id == "favorite.move" {
			if s := a.preferencePanelOwner(); s != nil {
				kind := a.commands.panel.values["kind"]
				for _, b := range a.prefs.Stars[s.repo.Identity()] {
					if b.Kind == kind {
						out.add(b.Target)
					}
				}
				if id == "favorite.set" {
					for _, r := range s.refs {
						if r.Kind == kind {
							out.add(r.Name)
						}
					}
					if p := s.current(); p != nil && kind == "commit" {
						for i, c := range p.timeline.All() {
							if i == 100 {
								break
							}
							out.add(c.OID)
						}
					}
				}
			}
			break
		}
		if id == "history.fold" {
			if _, p, err := a.commandOwnerPage(cmdexec.Args{Repository: a.commands.panel.values["repository"], Page: a.commands.panel.values["page"]}, func(p *page) bool { return p != nil && hasHistory(p) }); err == nil {
				p.timeline.SuggestFolds(out.needle, func() { out.needle = "" }, out.add)
			}
			break
		}
		if id == "history.scope" {
			if s, p, err := a.commandOwnerPage(cmdexec.Args{Repository: a.commands.panel.values["repository"], Page: a.commands.panel.values["page"]}, func(p *page) bool { return p != nil }); err == nil {
				for _, ref := range s.refs {
					if ref.IsCommit() && refname.IsReference(ref.Kind) {
						out.add(ref.Name)
					}
				}
				for _, refs := range []map[string]bool{p.timeline.Included(), p.timeline.Hidden()} {
					for key, on := range refs {
						if on {
							out.add(key)
						}
					}
				}
			}
			break
		}
		if id == "search.replay" || id == "search.record.manage" {
			if s := a.preferencePanelOwner(); s != nil {
				for _, v := range a.prefs.Searches[recordKey(s.repo)] {
					out.add(v.ID)
				}
			}
			break
		}
		if s := a.panelOwnerContext(); s != nil && id == "stash.open" {
			for _, v := range s.stashes {
				out.add(v.Name, v.OID)
			}
			break
		}
		if id == "tree.expand" {
			if s := a.panelOwnerContext(); s != nil {
				if a.commands.panel.values["tree"] == "sidebar" {
					rows, _ := a.sidebarRowsSnapshot(s)
					for _, row := range rows {
						if row.Header || row.Folder {
							out.add(sidebarRowKey(row))
						}
					}
				} else if p := s.current(); p != nil {
					for k := range p.files.Tree().Folders() {
						out.add(k)
					}
				}
			}
			break
		}
		if s := a.panelOwnerContext(); s != nil {
			for _, ref := range s.refs {
				if id == "tag.open" && ref.Kind != "tag" {
					continue
				}
				out.add(ref.Name)
			}
			if p := s.current(); p != nil && id != "tag.open" {
				for i, c := range p.timeline.All() {
					if i == 100 {
						break
					}
					out.add(c.OID)
				}
			}
		}
	case "path":
		if id == "favorite.set" || id == "favorite.move" {
			if s := a.preferencePanelOwner(); s != nil {
				for _, b := range a.prefs.Stars[s.repo.Identity()] {
					if b.Kind == a.commands.panel.values["kind"] && b.Target == a.commands.panel.values["target"] {
						out.add(b.Path)
					}
				}
			}
			break
		}
		if id == "repo.open" {
			out.add(a.prefs.RecentRepos...)
		} else if s := a.panelOwnerContext(); s != nil {
			if id == "worktree.activate" {
				for _, w := range s.worktrees {
					out.add(w.Path)
				}
			} else if p := s.current(); p != nil {
				for _, file := range p.files.Files() {
					out.add(file.Path)
				}
			}
		}
	case "revision":
		if s := a.panelOwnerContext(); s != nil {
			for _, r := range s.refs {
				if id == "tag.open" {
					if r.Kind == "tag" {
						out.add(r.ObjectOID)
					}
				} else {
					out.add(r.OID)
				}
			}
			if p := s.current(); p != nil && id != "tag.open" {
				out.add(p.commit.OID, p.Comparison.Old, p.Comparison.New)
			}
		}
	case "requestId":
		out.add(a.commands.order...)
	}
	return out.values()
}

func (a *App) commandSuggestionLabel(id, value string) string {
	if id == "navigation.recent.open" {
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
	}
	return value
}
func commandEnumLabel(value, locale string) string {
	labels := map[string]string{"sidebar": "侧栏", "details": "详情", "files": "文件栏", "replace": "替换选集", "toggle": "切换选中", "range": "区间选择", "ranges": "区间组合", "add": "加入选集", "remove": "移出选集"}
	if kind := searchterm.Kind(value); kind != "" {
		return localize(locale, kind)
	}
	if label := labels[value]; label != "" {
		return localize(locale, label)
	}
	if value == "" {
		return localize(locale, "保持当前值")
	}
	return localize(locale, value)
}

func commandPanelValues(id string, values map[string]string) map[string]string {
	return commandValuesFor(nil, id, values)
}
func commandValuesFor(a *App, id string, values map[string]string) map[string]string {
	var d UICommandSpec
	if a != nil {
		d, _ = a.formDefinition(id)
	} else {
		definition, _ := findCommand(id)
		d = definition.UICommandSpec
	}
	out := map[string]string{}
	for _, p := range d.Parameters {
		if value, ok := values[p.Name]; ok {
			if p.Name == "kind" && !sequenceCommandID(id) {
				for _, id := range []string{"commit", "message", "author", "committer", "pickaxe", "ref", "code"} {
					if value == searchterm.Kind(id) {
						value = id
						break
					}
				}
			}
			out[p.Name] = value
		}
	}
	if id == "sidebar.configure" && out["group"] == "" && (out["sort"] == "folders-name" || out["sort"] == "folders-recent") {
		out["sort"], out["foldersFirst"] = strings.TrimPrefix(out["sort"], "folders-"), "true"
	}
	if id == "history.scope" && out["enabled"] == "" {
		out["enabled"] = "true"
	}
	return out
}

func (a *App) executePanelRequest(req UICommandRequest) {
	if d, ok := findCommand(req.ID); ok {
		args, err := parseCommandArguments(d, req.Arguments)
		if err == nil && commandNeedsPage(d, args) && a.commands.panel.pageTarget != 0 {
			_, p, e := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
			if e != nil || p.commandInstance != a.commands.panel.pageTarget {
				a.setCommandPanelResult(cmdexec.Result{Version: UICommandSchema, CommandID: req.ID, Status: "rejected", Error: &cmdkernel.Error{Code: "invalid_target", Message: "原页面已关闭或重建，请重新选择命令目标"}})
				return
			}
		}
	}
	result := a.ExecuteUICommand(req)
	// A presentation command changes the existing output, rather than replacing
	// that output with its own acknowledgement.
	if req.ID != "commands.output" || result.Error != nil {
		a.setCommandPanelResult(result)
	}
}

func (a *App) commandFormDisabled(d UICommandSpec) string {
	if sequenceCommandID(d.ID) {
		return a.sequenceDisabled(d.ID)
	}
	definition, ok := findCommand(d.ID)
	if !ok {
		return a.tr("所选命令已不可用")
	}
	useDraft := featureOwned(d.ID) && !definition.pageForm
	named := a.commands.panel.values["page"] != "" || useDraft && a.commands.panel.values["repository"] != ""
	if definition.admission != feature.AdmitForeground && named && !a.restarts.Pending() {
		args, err := parseCommandArguments(definition, a.panelCommandArguments(d))
		if err != nil {
			return a.tr(err.Error())
		}
		if commandNeedsPage(definition, args) {
			owner, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
			if err != nil {
				return a.tr(err.Error())
			}
			if target := a.commands.panel.pageTarget; target != 0 && p.commandInstance != target {
				return a.tr("原页面已关闭或重建，请重新选择命令目标")
			}
			return (availabilityContext{App: a, owner: owner, page: p, args: args}).reason(definition)
		}
		if useDraft {
			target, err := a.commandTarget(definition.repository, args)
			if err != nil {
				return a.tr(err.Error())
			}
			return target.reason(definition)
		}
	}
	if useDraft {
		return a.commandDisabledWith(definition, cmdexec.Args{DomainRaw: a.panelCommandArguments(d)})
	}
	return a.commandDisabled(definition)
}
func (a *App) commandResultCaption(result cmdexec.Result) string {
	name := result.CommandID
	if d, ok := findCommand(result.CommandID); ok {
		name = a.tr(d.Title)
	}
	if run, ok := result.Data.(UISequenceRun); ok && (sequenceCommandID(result.CommandID) || undoReplayCommand(result.CommandID)) {
		name = run.Name
		if undoReplayCommand(result.CommandID) {
			label := "撤销"
			if result.CommandID == "history.redo" {
				label = "重做"
			}
			name = a.tr(label) + " · " + name
		}
	}
	status := sequenceStatusLabel(result.Status)
	if result.Status == "rejected" {
		status = "未执行"
	}
	if status == "" {
		status = result.Status
	}
	return name + " · " + a.tr(status)
}
func (a *App) sequenceCurrentStep(run UISequenceRun) string {
	if run.Status == "completed" {
		return ""
	}
	for i := len(run.Steps) - 1; i >= 0; i-- {
		step := run.Steps[i]
		d, ok := findCommand(step.CommandID)
		if !ok {
			continue
		}
		label := "当前步骤：%s"
		if step.Status == "failed" || step.Status == "rejected" {
			label = "失败步骤：%s"
		}
		return fmt.Sprintf(a.tr(label), a.tr(d.Title))
	}
	return ""
}

// Candidate projection uses the same explicit page as command execution.
func (a *App) panelOwnerContext() *session {
	v := a.commands.panel.values
	if v["page"] != "" {
		s, p, err := a.commandOwnerPage(cmdexec.Args{Page: v["page"], Repository: v["repository"]}, func(p *page) bool { return p != nil })
		if err != nil {
			return nil
		}
		view := sidebarContext(s, p)
		return &view
	}
	if d, ok := findCommand(a.commands.panel.id); ok && commandNeedsPage(d, cmdexec.Args{Scope: v["scope"]}) {
		return nil
	}
	for _, s := range a.sessions.All() {
		if a.catalogSessionMatches(s, v["repository"]) {
			return s
		}
	}
	return nil
}
func (a *App) bindPanelPage() {
	a.commands.panel.pageTarget = 0
	id := a.commands.panel.values["page"]
	if id == "" {
		return
	}
	s, p, err := a.commandOwnerPage(cmdexec.Args{Page: id, Repository: a.commands.panel.values["repository"]}, func(p *page) bool { return p != nil })
	if err == nil {
		a.historyOwnerGuard(s, p)
		a.commands.panel.pageTarget = p.commandInstance
	}
}

// Form candidates follow its chosen owner, including a background repository.
func (a *App) preferencePanelOwner() *session {
	if a.commands.panel.id == "sidebar.configure" {
		return a.panelOwnerContext()
	}
	key := a.commands.panel.values["repository"]
	if key == "" {
		return a.current()
	}
	var owner *session
	for _, s := range a.sessions.All() {
		if a.catalogSessionMatches(s, key) {
			if owner != nil {
				return nil
			}
			owner = s
		}
	}
	return owner
}

// preferenceFormField hides the arguments that the others leave without a
// meaning, so that what was typed there is not submitted.
func preferenceFormField(id, argument string, values map[string]string) bool {
	switch id {
	case "favorite.set", "favorite.move":
		return favorites.Asks(argument, values)
	case "search.record.manage":
		return search.Asks(argument, values)
	case "sidebar.configure":
		return sidebar.Asks(argument, values)
	}
	return true
}
