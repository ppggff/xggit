package app

// Registration. Visibility, empty-value and normalization rules shared by controls and
// submission.

import (
	"encoding/json"
	"strings"
	"xggit/internal/feature/clipboard"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/sidebar"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

func (f commandForm) shows(a *App, field string, v map[string]string) bool {
	return f.visible == nil || f.visible(a, field, v)
}
func (a *App) panelCommandArguments(spec UICommandSpec) json.RawMessage {
	f := commandFormFor(spec.ID)
	return a.commandPanel.Arguments(spec.Parameters, func(name string, v map[string]string) bool { return f.shows(a, name, v) }, f.includeEmpty)
}
func registerFormFields(forms commandForms) {
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool { return field != "projectionToken" }
	}, "commands.form")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool { return clipboard.FormField(field, v) }
	}, "clipboard.copy")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool { return favorites.Asks(field, v) }
	}, "favorite.set", "favorite.move")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool { return search.Asks(field, v) }
	}, "search.record.manage")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool { return sidebar.Asks(field, v) }
	}, "sidebar.configure")
	forms.register(func(f *commandForm) { f.preferPage = true }, "sidebar.configure")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool {
			return v["direction"] == "" || field == "repository" || field == "direction" || field == "projectionToken"
		}
	}, "catalog.edit")
	forms.register(func(f *commandForm) {
		f.extraChoice = func(field string) string {
			if field == "direction" {
				return "编辑属性"
			}
			return ""
		}
	}, "catalog.edit")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool { return history.FoldField(v["mode"], field) }
	}, "history.fold")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool { return history.ScopeField(v["mode"], field) }
	}, "history.scope")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool { return search.AsksToSelect(field, v["mode"]) }
	}, "search.select")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool { return history.SelectionField(v["mode"], field) }
	}, "history.select")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool {
			return history.TermField("history.search", field, v)
		}
	}, "history.search")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool {
			return history.TermField("history.find", field, v)
		}
	}, "history.find")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool {
			return field != "tabWidth" || v["scope"] == "defaults"
		}
	}, "editor.configure")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool {
			return field != "value" || v["direction"] == "set"
		}
	}, "image.zoom")
	forms.register(func(f *commandForm) {
		f.visible = func(a *App, field string, v map[string]string) bool {
			if field == "kind" && a.panelOwnerContext() != nil && a.panelOwnerContext().current().kind == pagekind.Search {
				return false
			}
			if field == "kind" || field == "regexp" {
				return v["target"] == "" || v["target"] == "text"
			}
			return true
		}
	}, "search.input")
	forms.register(func(f *commandForm) {
		f.includeEmpty = func(field string) bool { return field == "name" || field == "group" }
	}, "catalog.edit", "repo.source.configure")
	forms.register(func(f *commandForm) { f.includeEmpty = func(string) bool { return true } }, "content.goto", "diagnostics.filter", "navigation.files.configure")
	forms.register(func(f *commandForm) {
		f.normalize = func(out map[string]string) {
			if out["group"] == "" && (out["sort"] == "folders-name" || out["sort"] == "folders-recent") {
				out["sort"], out["foldersFirst"] = strings.TrimPrefix(out["sort"], "folders-"), "true"
			}
		}
	}, "sidebar.configure")
	forms.register(func(f *commandForm) {
		f.normalize = func(out map[string]string) {
			if out["enabled"] == "" {
				out["enabled"] = "true"
			}
		}
	}, "history.scope")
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
			if p.Name == "kind" && !sequence.UserCommand(id) {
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
	if normalize := commandFormFor(id).normalize; normalize != nil {
		normalize(out)
	}
	return out
}
