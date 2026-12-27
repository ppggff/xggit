package app

// Cross-feature coordination. Read the current page, connection and editor settings before
// applying declared defaults.

import (
	"strconv"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sequence"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
)

func (a *App) commandFormDefaults(id string) map[string]string {
	if sequence.UserCommand(id) {
		spec, _ := a.formDefinition(id)
		return palette.UserDefaults(spec.Parameters)
	}
	f := commandFormFor(id)
	v := map[string]string{}
	if s := a.current(); s != nil {
		v["repository"] = s.repo.Identity()
		if page := s.current(); page != nil {
			v["page"] = page.id
			v["query"] = page.timeline.Draft().Text()
			v["kind"] = searchterm.KindID(page.timeline.Draft().Kind())
			v["regexp"] = strconv.FormatBool(page.timeline.Draft().Regexp())
			if page.timeline.Draft().Kind() == gitread.ExpressionKind { // as in the search bar: a new condition starts empty
				v["query"], v["regexp"] = "", "false"
			}
			v["path"] = page.currentPath
			v["revision"] = codeSearchRevision(s, page)
		}
	}
	if f.initial != nil {
		f.initial(a, id, v)
	}
	if s := a.current(); s != nil && s.current() != nil {
		v["context"] = a.pageDiffContext(s.current())
	}
	server := a.connections.State.Form()
	v["host"] = server.Host
	v["user"] = server.User
	v["port"] = server.Port
	v["git"] = server.Git
	v["python"] = server.Python
	v["adapter"] = server.Adapter
	v["executable"] = a.prefs.GitExecutable
	if a.settings.State.Open() {
		v["executable"] = a.settings.State.Form().GitExecutable
	}
	v["direction"] = "all"
	v["tabWidth"] = strconv.Itoa(a.prefs.TabSize)
	v["whitespace"] = strconv.FormatBool(a.prefs.ShowWhitespace)
	v["visible"] = "true"
	v["expanded"] = "true"
	v["panel"] = "sidebar"
	v["tree"] = "sidebar"
	if f.defaults != nil {
		f.defaults(a, id, v)
	}
	return commandValuesFor(a, id, v)
}
