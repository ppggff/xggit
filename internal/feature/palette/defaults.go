package palette

import (
	"slices"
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
	// A page supplies twenty-two common fields before command defaults.
	v := make(map[string]string, 22)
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
	for _, p := range parameters {
		if p.Independent {
			delete(v, p.Name)
		}
	}
	if initial != nil {
		initial(v)
	}

	// Common fields are fallbacks. A command may already have supplied
	// a more specific value, including an intentionally empty one.
	fallback := func(name, value string) {
		if _, set := v[name]; !set {
			v[name] = value
		}
	}
	if c.HasPage {
		fallback("context", c.Context)
	}
	fallback("host", c.Server.Host)
	fallback("user", c.Server.User)
	fallback("port", c.Server.Port)
	fallback("git", c.Server.Git)
	fallback("python", c.Server.Python)
	fallback("adapter", c.Server.Adapter)
	fallback("executable", c.Executable)
	fallback("direction", "all")
	fallback("tabWidth", strconv.Itoa(c.TabWidth))
	fallback("whitespace", strconv.FormatBool(c.Whitespace))
	fallback("visible", "true")
	fallback("expanded", "true")
	fallback("panel", "sidebar")
	fallback("tree", "sidebar")
	if defaults != nil {
		defaults(v)
	}
	// Names such as "kind" and "direction" have different domains in
	// different commands. Only a normalized, declared choice may be seeded.
	out := FormValues(parameters, v, false, normalize)
	for _, p := range parameters {
		if len(p.Enum) > 0 {
			if value := out[p.Name]; value != "" && !slices.Contains(p.Enum, value) {
				delete(out, p.Name)
			}
		}
	}
	return out
}

func LibraryDefaults(v map[string]string, l Library, filter bool) {
	v["query"], v["kind"], v["source"] = l.Query(), LibraryKind(l.Kind()), LibrarySource(l.Source())
	if filter {
		v["projectionToken"] = ""
	}
}
