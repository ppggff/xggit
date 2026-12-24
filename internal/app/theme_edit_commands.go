package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/themeedit"
)

type themeEditSummary struct {
	FilePath        string  `json:"filePath,omitempty"`
	FileBytes       int     `json:"fileBytes,omitempty"`
	FileKey         string  `json:"fileKey,omitempty"`
	EditorKey       string  `json:"editorKey"`
	CatalogKey      string  `json:"catalogKey"`
	Applied         string  `json:"applied"`
	DraftID         string  `json:"draftId"`
	Role            string  `json:"role"`
	Color           string  `json:"color"`
	SettingsKey     string  `json:"settingsKey"`
	Open            bool    `json:"open"`
	Preview         bool    `json:"preview"`
	SettingsVisible bool    `json:"settingsVisible"`
	Revision        uint64  `json:"revision"`
	SettingsSession uint64  `json:"settingsSession"`
	Themes          int     `json:"themeCount"`
	Colors          int     `json:"colorCount"`
	ScrollX         float32 `json:"scrollX"`
	ScrollY         float32 `json:"scrollY"`
}

var themeFact = cmdkernel.NewFact[themeEditSummary](180, "theme")

type themeEditIntent struct {
	plan             themeedit.Plan
	key              string
	before, after    themeEditSummary
	stored           *prefs
	importGeneration uint64
}

func themeEditCommand(id string) bool {
	switch id {
	case "theme.editor", "theme.duplicate", "theme.filter", "theme.role.select", "theme.role.move", "theme.group", "theme.edit", "theme.reset", "theme.preview", "theme.cancel", "theme.save", "theme.apply", "theme.select", "theme.delete":
		return true
	}
	return false
}

func (a *App) themeEditDisabled(id string) string {
	if themeedit.RequiresEditor(id) && !a.themeEditor.Open {
		return "请先打开主题编辑器"
	}
	if a.chooseJob.Busy && id != "theme.cancel" {
		return "请等待文件选择结束，或先取消"
	}
	if a.git.job.Busy && a.git.mode == "settings" && (id == "theme.editor" || id == "theme.duplicate") {
		return "请等待设置探测完成"
	}
	return ""
}

func (a *App) themeEditEnvironment() themeedit.Environment {
	env := themeedit.Environment{Applied: a.prefs.Theme, SettingsTheme: a.settingsDraft.Theme, SettingsOpen: a.settings, CopyLabel: a.tr("副本"), Saved: a.prefs.CustomThemes, Resolved: map[string]customTheme{}, Palettes: map[string]themeedit.Palette{}, Groups: map[string]string{}}
	for _, choice := range themeChoices {
		env.Palettes[choice.id] = themePaletteData(choice.id, a.tr(choice.label))
	}
	for id := range a.prefs.CustomThemes {
		if t, ok := a.savedTheme(id); ok {
			env.Resolved[id] = completeThemeColors(t)
		}
	}
	for _, group := range themeGroups {
		env.Groups[group.id] = group.label
	}
	return env
}

func themePaletteData(base, name string) themeedit.Palette {
	defaults, roles := themeDefaults(base)
	search := map[string]string{}
	for _, role := range roles {
		search[role.ID] = localizedThemeRole("en", role.ID)
	}
	return themeedit.Palette{Name: name, Defaults: defaults, Roles: roles, Search: search}
}

func (a *App) themeEditFact() themeEditSummary {
	e := a.themeEditor
	reading := a.themeReadingValue()
	return themeEditSummary{EditorKey: cmdkernel.Key(e), CatalogKey: cmdkernel.Key(a.prefs.CustomThemes), Applied: a.prefs.Theme, DraftID: e.Draft.ID, Role: e.Role, Color: e.Draft.Colors[e.Role], SettingsKey: a.settingsDraftKey(a.settingsDraft, a.numberDrafts), Open: e.Open, Preview: e.Preview, SettingsVisible: a.settings, Revision: a.themeImportEpoch, SettingsSession: a.settingsSession, Themes: len(a.prefs.CustomThemes), Colors: len(e.Draft.Colors), ScrollX: reading.X, ScrollY: reading.Y}
}

func (a *App) themeEditKey() string {
	return cmdkernel.Key(struct {
		Fact           themeEditSummary
		Run, Prefs     string
		Choose, Import uint64
		Choosing       bool
	}{a.themeEditFact(), a.commandRun(), cmdkernel.Key(a.prefs), a.chooseJob.Seq, a.themeImportJob, a.chooseJob.Busy})
}

func (a *App) resolveThemeEdit(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	if reason := a.themeEditDisabled(id); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.draftFormState("theme", "").Token {
		return nil, fmt.Errorf("主题草稿已变化，请重新查询")
	}
	if args.Target == "system" && (id == "theme.editor" || id == "theme.duplicate") {
		args.Target = systemTheme(a.systemDark)
	}
	req := themeedit.Request{ID: id, Target: args.Target, Name: args.Name, Role: args.Role, Color: args.Color, Group: args.Group, Direction: args.Direction}
	if args.Query != nil {
		req.QuerySet, req.Query = true, *args.Query
	}
	if args.ModifiedOnly != nil {
		req.ModifiedSet, req.ModifiedOnly = true, *args.ModifiedOnly
	}
	if id == "theme.preview" {
		if args.Visible == nil {
			return nil, fmt.Errorf("请提供预览状态")
		}
		req.Visible = *args.Visible
	}
	if id == "theme.save" && a.themeEditor.Draft.ID == "" {
		req.NewID = "custom:" + newCommandRequestID()
	}
	plan, err := themeedit.Prepare(a.themeEditor, a.themeEditEnvironment(), req)
	if err != nil {
		return nil, err
	}
	v := &themeEditIntent{plan: plan, key: a.themeEditKey(), before: a.themeEditFact(), importGeneration: a.themeImportJob}
	v.after = v.before
	v.after.EditorKey, v.after.CatalogKey, v.after.Applied = cmdkernel.Key(plan.Editor), cmdkernel.Key(plan.Saved), plan.Applied
	v.after.Open, v.after.Preview, v.after.SettingsVisible = plan.Editor.Open, plan.Editor.Preview, plan.SettingsVisible
	v.after.DraftID, v.after.Role, v.after.Color = plan.Editor.Draft.ID, plan.Editor.Role, plan.Editor.Draft.Colors[plan.Editor.Role]
	v.after.Themes, v.after.Colors = len(plan.Saved), len(plan.Editor.Draft.Colors)
	settings := cloneReadingPrefs(a.settingsDraft)
	settings.Theme = plan.SettingsTheme
	v.after.SettingsKey = a.settingsDraftKey(settings, a.numberDrafts)
	if plan.ResetScroll {
		v.after.ScrollX, v.after.ScrollY = 0, 0
	}
	if plan.NewSession || v.after.EditorKey != v.before.EditorKey {
		v.after.Revision++
	}
	if plan.SettingsVisible != a.settings {
		v.after.SettingsSession++
	}
	if plan.Persist {
		candidate := a.prefs
		candidate.Theme, candidate.CustomThemes = plan.Applied, plan.Saved
		v.stored = &candidate
	}
	return &auxiliaryIntent{before: cmdkernel.Target{Facts: cmdkernel.Facts{themeFact.Of(&v.before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{themeFact.Of(&v.after)}}, themeEdit: v}, nil
}

func (a *App) applyThemeEdit(e *cmdexec.Execution, v *themeEditIntent) error {
	if a.closing || !e.Kernel.Running() || a.themeEditKey() != v.key {
		return fmt.Errorf("主题编辑会话已变化，请重新查询")
	}
	if v.stored != nil {
		if err := a.persistPrefs(*v.stored); err != nil {
			return fmt.Errorf("保存主题失败：%w", err)
		}
	}
	if v.before != v.after {
		if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "theme.state.applied", Before: cmdkernel.Target{Facts: cmdkernel.Facts{themeFact.Of(&v.before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{themeFact.Of(&v.after)}}}}, func() cmdkernel.StateToken {
			if v.stored != nil {
				a.prefs = *v.stored
			}
			if v.plan.NewSession || a.themeEditor.Draft.ID != v.plan.Editor.Draft.ID {
				a.themeInputSession++
				a.themeFocusHex = 0
				a.themeNotice = ""
			}
			if a.themeEditor.Role != v.plan.Editor.Role {
				a.themeRoleInputSession++
			}
			a.themeEditor = v.plan.Editor
			a.themeImportEpoch = v.after.Revision
			a.settings, a.settingsSession = v.plan.SettingsVisible, v.after.SettingsSession
			a.settingsDraft.Theme = v.plan.SettingsTheme
			if v.plan.ResetScroll {
				a.themeEditorScroll.X, a.themeEditorScroll.Y = 0, 0
				a.themeEditorScroll.Version++
			}
			return a.uiStateToken()
		}); err != nil {
			return err
		}
	}
	if v.plan.NewSession && a.chooseJob.Busy && a.chooseJob.Seq == v.importGeneration {
		a.chooseJob.Stop()
	}
	a.refreshTheme() // Render-derived palette; the model swap and disk write have settled.
	return nil
}
