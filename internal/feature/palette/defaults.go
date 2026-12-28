package palette

import (
	"strconv"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/searchterm"
)

// FormContext is borrowed for the current form only. The values used by
// application defaults and the selected command are projected to the
// declared parameter list before they can be shown or saved.
type FormContext struct {
	HasRepository, HasPage                    bool
	Repository, Page, Path, Revision, Context string
	Draft                                     historyread.Draft
	Server                                    connectionform.Address
	Executable                                string
	TabWidth                                  int
	Whitespace                                bool
}

// The owner-specific seed precedes common editor and connection defaults.
// The final command pass may clear unrelated defaults, including credentials
// for a different source. Restoring a saved form skips both passes.
func (c FormContext) Prefill(parameters []feature.Parameter, initial, defaults, normalize func(map[string]string)) map[string]string {
	v := map[string]string{}
	if c.HasRepository {
		v["repository"] = c.Repository
	}
	if c.HasPage {
		v["page"], v["path"], v["revision"] = c.Page, c.Path, c.Revision
		v["query"], v["kind"], v["regexp"] = c.Draft.Text(), searchterm.KindID(c.Draft.Kind()), strconv.FormatBool(c.Draft.Regexp())
		if c.Draft.Kind() == gitread.ExpressionKind {
			v["query"], v["regexp"] = "", "false"
		}
	}
	if initial != nil {
		initial(v)
	}
	if c.HasPage {
		v["context"] = c.Context
	}
	v["host"], v["user"], v["port"] = c.Server.Host, c.Server.User, c.Server.Port
	v["git"], v["python"], v["adapter"] = c.Server.Git, c.Server.Python, c.Server.Adapter
	v["executable"] = c.Executable
	v["direction"], v["tabWidth"], v["whitespace"] = "all", strconv.Itoa(c.TabWidth), strconv.FormatBool(c.Whitespace)
	v["visible"], v["expanded"], v["panel"], v["tree"] = "true", "true", "sidebar", "sidebar"
	if defaults != nil {
		defaults(v)
	}
	return FormValues(parameters, v, false, normalize)
}

func LibraryDefaults(v map[string]string, l Library, filter bool) {
	v["query"], v["kind"], v["source"] = l.Query(), LibraryKind(l.Kind()), LibrarySource(l.Source())
	if filter {
		v["projectionToken"] = ""
	}
}
