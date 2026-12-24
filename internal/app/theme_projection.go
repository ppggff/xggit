package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/themeview"
)

type themeFrame struct {
	model          themeview.Snapshot
	run            string
	prefsKey       string
	inputSession   uint64
	cancel         *UICommandRequest
	cancelIdentity string
}

func (a *App) themeReadingValue() themeview.Reading {
	value := themeview.Reading{X: a.themeEditorScroll.X, Y: a.themeEditorScroll.Y, Version: a.themeEditorScroll.Version}
	if scene, reading, ok := a.themeUI.Reading(); ok && scene == a.themeReadingScene && reading.Version == value.Version {
		return reading
	}
	return value
}
func (a *App) themeProjection(c *ui.Context) themeFrame {
	e := a.themeEditor
	t := func(key string) string { return localize(c.Locale(), key) }
	f := themeFrame{run: a.commandRun(), prefsKey: cmdkernel.Key(a.prefs), inputSession: a.themeInputSession, cancel: a.jobCancelRequest(&a.chooseJob)}
	if f.cancel != nil {
		f.cancelIdentity = cmdkernel.Key(f.cancel)
	}
	safe := appTheme("macos-dark")
	if !c.Theme().Dark {
		safe = appTheme("macos-light")
	}
	_, colorErr := parseThemeColor(e.Hex)
	v := themeview.Values{Scene: fmt.Sprintf("%s:theme:%d", f.run, f.inputSession), Token: a.draftFormState("theme", "").Token, Name: e.Draft.Name, Query: e.Query, Hex: e.Hex, NameLifetime: a.textLifetime("theme/name"), QueryLifetime: a.textLifetime("theme/query"), HexLifetime: a.textLifetime("theme/hex"), Role: e.Role, RoleLabel: a.localizedThemeRole(e.Role), GroupLabel: t(e.Group), BaseLabel: t(themeLabel(e.Draft.Base)), Error: t(e.Error), DraftID: e.Draft.ID, Open: e.Open, Preview: e.Preview, ModifiedOnly: e.ModifiedOnly, Busy: a.chooseJob.Busy, TransferBusy: a.chooseJob.Busy || a.exportJob.Busy, CanSave: validateCustomTheme(e.Draft) == nil && colorErr == nil, FocusHex: a.themeFocusHex, Reading: a.themeReadingValue(), Safe: themeview.Palette{Dark: safe.Dark, Background: safe.Background, Surface: safe.Surface, SurfaceHover: safe.SurfaceHover, SurfacePressed: safe.SurfacePressed, Border: safe.Border, Text: safe.Text, TextMuted: safe.TextMuted, Accent: safe.Accent, AccentHover: safe.AccentHover, AccentPressed: safe.AccentPressed, AccentText: safe.AccentText, Focus: safe.Focus, Selection: safe.Selection, Radius: safe.Radius, Spacing: safe.Spacing, FontSize: safe.FontSize}}
	v.Warning, v.SampleText, v.SampleBackground = themeContrastPreview(e.Draft, t)
	if strings.TrimSpace(e.Query) != "" {
		v.GroupLabel = t("所有分组")
	}
	if a.themeNotice != "" && a.themeNoticeToken == v.Token {
		v.Error = a.themeNotice
	}
	v.MenuDecorated, v.MenuBorder = accentWidgets(safe), widgetBaseColor(safe, "action.border")
	v.InputDecorated, v.InputBorder = accentWidgets(safe), widgetBaseColor(safe, "input.border")
	v.Job = themeview.Job{Identity: f.cancelIdentity, Label: t("读取中…"), Error: jobErrorFor(c, &a.chooseJob), Detail: a.chooseJob.Err, Busy: a.chooseJob.Busy, CanCancel: f.cancel != nil}
	defaults, _ := themeDefaults(e.Draft.Base)
	rows := []themeview.Row{}
	for _, role := range a.visibleThemeRoles() {
		label := a.localizedThemeRole(role.ID)
		if strings.TrimSpace(e.Query) == "" {
			_, label, _ = strings.Cut(label, " · ")
		}
		color, _ := parseThemeColor(e.Draft.Colors[role.ID])
		rows = append(rows, themeview.Row{ID: role.ID, Label: label, Hex: e.Draft.Colors[role.ID], Color: color, Modified: themeColorsDiffer(e.Draft.Colors[role.ID], defaults[role.ID]), Selected: e.Role == role.ID})
	}
	themes := []themeview.Choice{}
	for _, choice := range themeChoices {
		id := choice.id
		if id == "" {
			id = "builtin:dark"
		}
		themes = append(themes, themeview.Choice{ID: id, Label: t(choice.label)})
	}
	for _, theme := range a.customThemeList() {
		themes = append(themes, themeview.Choice{ID: theme.ID, Label: theme.Name, Saved: true})
	}
	groups := []themeview.Choice{}
	for _, group := range themeGroups {
		groups = append(groups, themeview.Choice{ID: group.id, Label: t(group.label), Selected: strings.TrimSpace(e.Query) == "" && e.Group == group.label})
	}
	labels := map[string]string{}
	for _, key := range []string{"筛选外", "显示此项", "显示当前颜色", "主题编辑器", "主题", "更多", "复制主题", "导入", "导出", "删除主题", "主题名称", "基于", "实时预览", "颜色分组", "搜索颜色", "清除", "仅已修改", "相对基础主题已修改", "没有匹配的颜色", "颜色值", "还原颜色", "全部还原", "取消", "保存并应用"} {
		labels[key] = t(key)
	}
	f.model = themeview.New(v, rows, themes, groups, labels)
	return f
}
