package app

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/theme"
)

var repositoryDraftFields = []string{"path"}
var sshDraftFields = []string{"host", "path", "user", "port", "git", "python", "adapter"}

type UIDraftFormState struct {
	Target string   `json:"target"`
	Token  string   `json:"token"`
	Key    string   `json:"key"`
	Fields []string `json:"fields"`
}

func draftCommand(id string) bool {
	return id == "repo.draft"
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
		return a.draftForm(panel, "local", a.catalog.State.Path(), repositoryDraftFields)
	case "ssh":
		return a.draftForm(panel, "ssh", a.connections.State.Form(), sshDraftFields)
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

func checkDraftToken(token string, form UIDraftFormState) error {
	if token != "" && token != form.Token {
		return fmt.Errorf("草稿已变化，请重新查询")
	}
	return nil
}
func checkDraftFields(fields []cmdexec.FormField, allowed []string) error {
	if len(fields) == 0 || len(fields) > len(allowed) {
		return fmt.Errorf("请提供有效的表单草稿")
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if seen[f.Name] || !slices.Contains(allowed, f.Name) {
			return fmt.Errorf("未知或重复的草稿字段：%s", f.Name)
		}
		seen[f.Name] = true
	}
	return nil
}
func draftIntent(panel, target, kind string, before, after any, visible bool, swap func()) *auxiliaryIntent {
	b, n := cmdkernel.Key(before), cmdkernel.Key(after)
	return &auxiliaryIntent{kind: kind, changed: b != n, swap: swap,
		before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: panel, Selected: target, Visible: visible, Key: b})}},
		after:  cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: panel, Selected: target, Visible: visible, Key: n})}}}
}
func (a *App) resolveDraft(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	switch id {
	case "repo.draft":
		if args.Target != "local" && args.Target != "ssh" {
			return nil, fmt.Errorf("打开仓库草稿类型无效")
		}
		panel, allowed := "repository", repositoryDraftFields
		if args.Target == "ssh" {
			panel, allowed = "ssh", sshDraftFields
		}
		if err := checkDraftToken(args.ProjectionToken, a.draftFormState(panel, "")); err != nil {
			return nil, err
		}
		if err := checkDraftFields(args.Fields, allowed); err != nil {
			return nil, err
		}
		if args.Target == "local" {
			value := args.Fields[0].Value
			return draftIntent(panel, "local", "repository.draft.applied", a.catalog.State.Path(), value, a.sessions.Len() == 0, func() { a.catalog.State = a.catalog.State.WithPath(value) }), nil
		}
		form := a.connections.State.Form()
		next, err := form.With(args.Fields)
		if err != nil {
			return nil, err
		}
		return draftIntent(panel, "ssh", "repository.draft.applied", form, next, next.Open, func() { a.connections.State = a.connections.State.WithForm(next) }), nil
	}
	return nil, fmt.Errorf("未知草稿")
}

func (a *App) editRepositoryDraft(target, field, value string) {
	a.invokeCommand("repo.draft", "button", cmdexec.Args{Target: target, Fields: []cmdexec.FormField{{Name: field, Value: value}}})
}
