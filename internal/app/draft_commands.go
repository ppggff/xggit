package app

// Cross-feature coordination. Join catalog, connection and theme drafts to the window.

import (
	"slices"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/panels"
	"xggit/internal/feature/theme"
)

type UIDraftFormState struct {
	Target string   `json:"target"`
	Token  string   `json:"token"`
	Key    string   `json:"key"`
	Fields []string `json:"fields"`
}

func (a *App) draftForm(panel, target string, value any, fields []string) UIDraftFormState {
	return UIDraftFormState{target, feature.DraftToken(a.commandRun(), panel, target, value), cmdkernel.Key(value), slices.Clone(fields)}
}
func (a *App) draftFormState(panel, target string) UIDraftFormState {
	switch panel {
	case "theme":
		target, token, key := a.themes.Draft(a.themeHost())
		return UIDraftFormState{target, token, key, slices.Clone(theme.Fields)}
	case "repository":
		return a.draftForm(panel, "local", a.catalog.State.Path(), panels.LocalFields())
	case "ssh":
		return a.draftForm(panel, "ssh", a.connections.State.Form(), panels.SSHFields())
	case "catalog":
		key, d := a.catalog.Draft(target)
		return a.draftForm(panel, key, d, catalog.DraftFields)
	case "profile":
		kind, id, _ := strings.Cut(target, "/")
		return a.draftForm(panel, target, a.catalog.Profile(kind, id), catalog.ProfileFields)
	}
	return UIDraftFormState{}
}
func (a *App) draftFormStates() map[string]UIDraftFormState {
	shown := a.catalog.State.Shown()
	profile := connectionform.Key(shown.Profile())
	return map[string]UIDraftFormState{
		"theme": a.draftFormState("theme", ""), "repository": a.draftFormState("repository", ""),
		"ssh": a.draftFormState("ssh", ""), "catalog": a.draftFormState("catalog", shown.Selected),
		"profile": a.draftFormState("profile", profile),
	}
}

func (h panelsHost) DraftToken(panel string) string { return h.a.draftFormState(panel, "").Token }

func (h panelsHost) EditDraft(args panels.DraftRequest) (feature.Intent[panels.Host], error) {
	a := h.a
	var before, after *feature.PanelSummary
	var swap func()
	if args.Target == "local" {
		value := args.Fields[0].Value
		before = panels.DraftFact("repository", args.Target, a.catalog.State.Path(), a.sessions.Len() == 0)
		after = panels.DraftFact("repository", args.Target, value, a.sessions.Len() == 0)
		swap = func() { a.setCatalogPath(value) }
	} else {
		form := a.connections.State.Form()
		next, err := form.With(args.Fields)
		if err != nil {
			return nil, err
		}
		before = panels.DraftFact("ssh", args.Target, form, next.Open)
		after = panels.DraftFact("ssh", args.Target, next, next.Open)
		swap = func() { a.setSSHForm(next) }
	}
	v := &auxiliaryIntent{kind: "repository.draft.applied", changed: before.Key != after.Key, swap: swap}
	feature.PanelFact.Set(&v.before, before)
	feature.PanelFact.Set(&v.after, after)
	return coordinateAuxiliary[panels.Host](a, v), nil
}

func (a *App) editRepositoryDraft(target, field, value string) {
	a.invokeCommand("repo.draft", "button", draftInput{Target: target, Fields: []cmdexec.FormField{{Name: field, Value: value}}})
}
