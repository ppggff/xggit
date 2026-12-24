package app

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

var themeDraftFields = []string{"name", "hex"}
var repositoryDraftFields = []string{"path"}
var sshDraftFields = []string{"host", "path", "user", "port", "git", "python", "adapter"}
var catalogDraftFields = []string{"kind", "path", "name", "group", "favorite", "host", "user", "port", "git", "python", "adapter", "connection", "execution"}
var profileDraftFields = []string{"name", "host", "user", "port", "mode", "git", "python", "adapter", "connection"}

type UIDraftFormState struct {
	Target string   `json:"target"`
	Token  string   `json:"token"`
	Key    string   `json:"key"`
	Fields []string `json:"fields"`
}

func draftCommand(id string) bool {
	return id == "theme.draft" || id == "repo.draft" || id == "catalog.draft" || id == "catalog.profile.draft"
}
func (a *App) draftForm(panel, target string, value any, fields []string) UIDraftFormState {
	key := cmdkernel.Key(value)
	return UIDraftFormState{target, fmt.Sprintf("draft:%s:%s:%s:%s", a.commandRun(), panel, target, key), key, slices.Clone(fields)}
}
func (a *App) catalogDraftValue(key string) (string, catalogDraft) {
	if key == "" {
		key = "new"
	}
	canonical := key
	if a.catalog.store != nil {
		if ref, ok := a.catalog.store.Snapshot().Resolve(key); ok {
			canonical = ref.SourceID
		}
	}
	d := a.catalog.panel.Drafts[canonical]
	if d == nil {
		d = a.catalog.panel.Drafts[key]
	}
	if d != nil {
		return canonical, *d
	}
	return canonical, a.initialCatalogDraft(canonical)
}
func (a *App) profileDraftValue(kind, target string) profileDraft {
	if d := a.catalog.panel.ProfileDrafts[profileKey(kind, profileTarget(target))]; d != nil {
		return *d
	}
	return a.initialProfileDraft(kind, profileTarget(target))
}
func (a *App) draftFormState(panel, target string) UIDraftFormState {
	switch panel {
	case "theme":
		form := a.draftForm(panel, a.themeEditor.Draft.ID, a.themeEditor, themeDraftFields)
		form.Token = fmt.Sprintf("%s:%d", form.Token, a.themeImportEpoch)
		return form
	case "repository":
		return a.draftForm(panel, "local", a.pathInput, repositoryDraftFields)
	case "ssh":
		return a.draftForm(panel, "ssh", a.ssh, sshDraftFields)
	case "catalog":
		key, d := a.catalogDraftValue(target)
		return a.draftForm(panel, key, d, catalogDraftFields)
	case "profile":
		kind, id, _ := strings.Cut(target, "/")
		return a.draftForm(panel, target, a.profileDraftValue(kind, id), profileDraftFields)
	}
	return UIDraftFormState{}
}
func (a *App) draftFormStates() map[string]UIDraftFormState {
	kind, target := a.activeProfileDraft()
	profile := profileKey(kind, target)
	return map[string]UIDraftFormState{
		"theme": a.draftFormState("theme", ""), "repository": a.draftFormState("repository", ""),
		"ssh": a.draftFormState("ssh", ""), "catalog": a.draftFormState("catalog", a.catalog.panel.Selected),
		"profile": a.draftFormState("profile", profile),
	}
}

func (a *App) activeProfileDraft() (kind, target string) {
	kind, target = "execution", "new"
	if a.catalog.panel.Section == "connections" {
		kind = "connection"
	}
	if prefix := kind + "/"; strings.HasPrefix(a.catalog.panel.ProfileSelected, prefix) {
		target = strings.TrimPrefix(a.catalog.panel.ProfileSelected, prefix)
	}
	return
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
	case "theme.draft":
		if !a.themeEditor.Open || a.chooseJob.Busy {
			return nil, fmt.Errorf("请先打开可编辑的主题")
		}
		if err := checkDraftToken(args.ProjectionToken, a.draftFormState("theme", "")); err != nil {
			return nil, err
		}
		if err := checkDraftFields(args.Fields, themeDraftFields); err != nil {
			return nil, err
		}
		next := a.themeEditor
		next.Draft = cloneTheme(next.Draft)
		if args.Role != "" {
			_, roles := themeDefaults(next.Draft.Base)
			i := slices.IndexFunc(roles, func(r themeRole) bool { return r.ID == args.Role })
			if i < 0 || !slices.ContainsFunc(args.Fields, func(f cmdexec.FormField) bool { return f.Name == "hex" }) {
				return nil, fmt.Errorf("颜色角色需要对应的颜色草稿")
			}
			next.Role, next.Group = args.Role, roles[i].Group
		}
		for _, f := range args.Fields {
			switch f.Name {
			case "name":
				next.Draft.Name = f.Value
			case "hex":
				next.Hex = f.Value
				if _, err := parseThemeColor(f.Value); err == nil {
					next.Draft.Colors[next.Role] = strings.ToLower(f.Value)
				}
			}
		}
		next.Error = ""
		if _, err := parseThemeColor(next.Hex); err != nil {
			next.Error = err.Error()
		}
		return draftIntent("theme", next.Draft.ID, "theme.draft.applied", a.themeEditor, next, next.Open, func() {
			if a.themeEditor.Role != next.Role {
				a.themeRoleInputSession++
			}
			a.themeEditor = next
			a.themeImportEpoch++
			a.refreshTheme()
		}), nil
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
			return draftIntent(panel, "local", "repository.draft.applied", a.pathInput, value, a.sessions.Len() == 0, func() { a.pathInput = value }), nil
		}
		next := a.ssh
		for _, f := range args.Fields {
			ptr := map[string]*string{"host": &next.Host, "path": &next.Path, "user": &next.User, "port": &next.Port, "git": &next.Git, "python": &next.Python, "adapter": &next.Adapter}[f.Name]
			if f.Name == "adapter" && !slices.Contains([]string{"", "ssh-native", "ssh-helper"}, f.Value) {
				return nil, fmt.Errorf("SSH 策略无效")
			}
			*ptr = f.Value
		}
		return draftIntent(panel, "ssh", "repository.draft.applied", a.ssh, next, next.Open, func() { a.ssh = next }), nil
	case "catalog.draft", "catalog.profile.draft":
		if a.catalog.store == nil || a.catalog.err != "" || a.catalog.job.Busy || a.openJob.Busy || len(a.openQueue) > 0 {
			return nil, fmt.Errorf("仓库配置当前不可编辑")
		}
		if id == "catalog.draft" {
			key := args.Repository
			if key == "" {
				key = a.catalog.panel.Selected
			}
			if key != "" && key != "new" {
				if _, _, _, err := a.catalog.store.Snapshot().Lookup(key); err != nil {
					return nil, err
				}
			}
			return a.resolveCatalogDraft(args)
		}
		return a.resolveProfileDraft(args)
	}
	return nil, fmt.Errorf("未知草稿")
}

func (a *App) resolveCatalogDraft(args cmdexec.Args) (*auxiliaryIntent, error) {
	key := args.Repository
	if key == "" {
		key = a.catalog.panel.Selected
	}
	requested := key
	key, before := a.catalogDraftValue(key)
	if err := checkDraftToken(args.ProjectionToken, a.draftFormState("catalog", key)); err != nil {
		return nil, err
	}
	next := before
	if args.Present["kind"] && args.Kind != next.Kind {
		next.Kind, next.Connection, next.Execution = args.Kind, "", ""
		next.Adapter = "local"
		if args.Kind == "ssh-git" {
			next.Adapter = "ssh-native"
		}
	}
	// Detaching a shared execution starts from the effective program, keeping
	// the currently shown values. Explicit fields in the same batch override it.
	if args.Present["execution"] && args.Execution == "" && next.Execution != "" {
		resolved, err := a.resolveCatalogProfiles(next)
		if err == nil {
			next.Git, next.Python, next.Adapter = resolved.Git, resolved.Python, resolved.Adapter
		}
	}
	for name, ptr := range map[string]*string{"name": &next.Name, "group": &next.Group, "path": &next.Path, "kind": &next.Kind, "host": &next.Host, "user": &next.User, "port": &next.Port, "git": &next.Git, "python": &next.Python, "adapter": &next.Adapter, "connection": &next.Connection, "execution": &next.Execution} {
		if args.Present[name] {
			*ptr = catalogArgumentText(args, name)
		}
	}
	if args.Favorite != nil {
		next.Favorite = *args.Favorite
	}
	// Reference text is a draft too: a removed or not-yet-existing profile is
	// preserved here and validated only by the explicit save/probe commands.
	old := struct {
		Selected string
		Draft    catalogDraft
	}{a.catalog.panel.Selected, before}
	updated := struct {
		Selected string
		Draft    catalogDraft
	}{key, next}
	return draftIntent("catalog", key, "catalog.draft.applied", old, updated, a.catalog.panel.Open, func() {
		a.catalogDraftKey(requested) // Explicit publication owns alias/input migration.
		d := a.catalogDraftFor(key)
		*d = next
		if a.catalog.panel.Selected != key {
			a.catalog.inputSession++
		}
		a.catalog.panel.Selected = key
		a.catalog.panelEpoch++
	}), nil
}

func (a *App) resolveProfileDraft(args cmdexec.Args) (*auxiliaryIntent, error) {
	if args.Kind != "connection" && args.Kind != "execution" {
		return nil, fmt.Errorf("未知配置类型")
	}
	if args.Target != "" && args.Target != "new" {
		c := a.catalog.store.Snapshot()
		if args.Kind == "connection" {
			if _, ok := c.Connections[args.Target]; !ok {
				return nil, fmt.Errorf("连接配置不存在")
			}
		} else if _, ok := c.Executions[args.Target]; !ok {
			return nil, fmt.Errorf("执行配置不存在")
		}
	}
	target := profileTarget(args.Target)
	key := profileKey(args.Kind, target)
	if err := checkDraftToken(args.ProjectionToken, a.draftFormState("profile", key)); err != nil {
		return nil, err
	}
	before := a.profileDraftValue(args.Kind, target)
	next := before
	if args.Present["mode"] {
		if args.Mode != "local-git" && args.Mode != "ssh-git" {
			return nil, fmt.Errorf("执行后端无效")
		}
		if args.Mode != next.Backend {
			next.Adapter = "local"
			if args.Mode == "ssh-git" {
				next.Adapter = "ssh-native"
			}
		}
	}
	for name, ptr := range map[string]*string{"name": &next.Name, "host": &next.Host, "user": &next.User, "port": &next.Port, "mode": &next.Backend, "git": &next.Git, "python": &next.Python, "adapter": &next.Adapter, "connection": &next.Connection} {
		if args.Present[name] {
			if name == "mode" {
				*ptr = args.Mode
			} else {
				*ptr = catalogArgumentText(args, name)
			}
		}
	}
	if args.Present["adapter"] && !slices.Contains([]string{"", "local", "ssh-native", "ssh-helper"}, next.Adapter) {
		return nil, fmt.Errorf("执行策略无效")
	}
	old := struct {
		Selected string
		Draft    profileDraft
	}{a.catalog.panel.ProfileSelected, before}
	updated := struct {
		Selected string
		Draft    profileDraft
	}{key, next}
	return draftIntent("profile", key, "profile.draft.applied", old, updated, a.catalog.panel.Open, func() {
		*a.profileDraftFor(args.Kind, target) = next
		if a.catalog.panel.ProfileSelected != key {
			a.catalog.inputSession++
		}
		a.catalog.panel.ProfileSelected = key
		a.catalog.panelEpoch++
	}), nil
}

func (a *App) editRepositoryDraft(target, field, value string) {
	a.invokeCommand("repo.draft", "button", cmdexec.Args{Target: target, Fields: []cmdexec.FormField{{Name: field, Value: value}}})
}
