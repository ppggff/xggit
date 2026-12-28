package app

// Cross-feature coordination. Join catalog, connection and theme drafts to the window.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/panels"
	"xggit/internal/feature/theme"
)

type UIDraftFormState = panels.DraftForm

type draftReader struct{ a *App }

func (r draftReader) Run() string                              { return r.a.commandRun() }
func (r draftReader) Theme() (string, string, string)          { return r.a.themes.Draft(r.a.themeHost()) }
func (r draftReader) Local() string                            { return r.a.catalog.State.Path() }
func (r draftReader) SSH() connections.Form                    { return r.a.connections.State.Form() }
func (r draftReader) Entry(key string) (string, catalog.Draft) { return r.a.catalog.Draft(key) }
func (r draftReader) Profile(kind, id string) connectionform.Draft {
	return r.a.catalog.Profile(kind, id)
}
func (a *App) draftSources() panels.DraftSources[connections.Form, catalog.Draft] {
	return panels.DraftSources[connections.Form, catalog.Draft]{DraftReader: draftReader{a}, ThemeFields: theme.Fields, EntryFields: catalog.DraftFields, ProfileFields: catalog.ProfileFields}
}
func (a *App) draftFormState(panel, target string) UIDraftFormState {
	return a.draftSources().Read(panel, target)
}
func (a *App) draftFormStates() map[string]UIDraftFormState {
	shown := a.catalog.State.Shown()
	return a.draftSources().All(shown.Selected, connectionform.Key(shown.Profile()))
}

func (h panelsHost) DraftToken(panel string) string { return h.a.draftFormState(panel, "").Token }

func (h panelsHost) EditDraft(args panels.DraftRequest) (feature.Intent[panels.Host], error) {
	a := h.a
	edit, err := panels.PrepareDraft(args, a.catalog.State.Path(), a.sessions.Len() == 0, a.connections.State.Form(), func(f connections.Form) bool { return f.Open })
	if err != nil {
		return nil, err
	}
	v := &auxiliaryIntent{kind: "repository.draft.applied", changed: edit.Modified, before: edit.Before, after: edit.After, swap: func() {
		if edit.Local {
			a.setCatalogPath(edit.Path)
		} else {
			a.setSSHForm(edit.Form)
		}
	}}
	return coordinateAuxiliary[panels.Host](a, v), nil
}

func (a *App) editRepositoryDraft(target, field, value string) {
	a.invokeCommand("repo.draft", "button", draftInput{Target: target, Fields: []cmdexec.FormField{{Name: field, Value: value}}})
}
