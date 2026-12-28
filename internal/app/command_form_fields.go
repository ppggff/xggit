package app

// Registration. Visibility, empty-value and normalization rules shared by controls and
// submission.

import (
	"encoding/json"
	"xggit/internal/feature/body"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/clipboard"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/history"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/presentation"
	"xggit/internal/feature/search"
	"xggit/internal/feature/sidebar"
	"xggit/internal/pagekind"
)

func (a *App) panelList() pagekind.List {
	if s := a.panelOwnerContext(); s != nil {
		return s.current().Kind().Traits().List
	}
	return pagekind.NoList
}
func (r commandForms) visible(rule func(string, map[string]string) bool, ids ...string) {
	r.register(func(f *commandForm) { f.visible = palette.When(rule) }, ids...)
}
func (a *App) panelCommandArguments(spec UICommandSpec) json.RawMessage {
	f := commandFormFor(spec.ID)
	if f.visible == nil {
		return a.commandPanel.Arguments(spec.Parameters, nil, f.includeEmpty)
	}
	list := a.panelList
	return a.commandPanel.Arguments(spec.Parameters, func(name string, v map[string]string) bool { return f.visible.Shows(name, v, list) }, f.includeEmpty)
}
func registerFormFields(forms commandForms) {
	forms.visible(palette.FormField, "commands.form")
	forms.visible(clipboard.FormField, "clipboard.copy")
	forms.visible(favorites.Asks, "favorite.set", "favorite.move")
	forms.visible(search.Asks, "search.record.manage")
	forms.visible(sidebar.Asks, "sidebar.configure")
	forms.register(func(f *commandForm) { f.preferPage = true; f.normalize = sidebar.NormalizeForm }, "sidebar.configure")
	forms.visible(catalog.EditField, "catalog.edit")
	forms.register(func(f *commandForm) { f.extraChoice = catalog.EditChoice }, "catalog.edit")
	forms.visible(palette.ByMode(history.FoldField), "history.fold")
	forms.visible(palette.ByMode(history.ScopeField), "history.scope")
	forms.visible(func(field string, v map[string]string) bool { return search.AsksToSelect(field, v["mode"]) }, "search.select")
	forms.visible(palette.ByMode(history.SelectionField), "history.select")
	forms.visible(func(field string, v map[string]string) bool { return history.TermField("history.search", field, v) }, "history.search")
	forms.visible(func(field string, v map[string]string) bool { return history.TermField("history.find", field, v) }, "history.find")
	forms.visible(presentation.EditorField, "editor.configure")
	forms.visible(body.ZoomField, "image.zoom")
	forms.register(func(f *commandForm) { f.visible = search.InputField }, "search.input")
	forms.register(func(f *commandForm) { f.includeEmpty = catalog.MetadataField }, "catalog.edit", "repo.source.configure")
	forms.register(func(f *commandForm) { f.includeEmpty = palette.KeepEmpty }, "content.goto", "diagnostics.filter", "navigation.files.configure")
	forms.register(func(f *commandForm) { f.normalize = history.NormalizeScope }, "history.scope")
}
