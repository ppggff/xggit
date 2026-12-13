package app

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

var fileThemeStatuses = []struct{ id, status string }{
	{"file", ""}, {"added", "A"}, {"modified", "M"}, {"deleted", "D"}, {"renamed", "R100"}, {"copied", "C100"}, {"conflict", "U"}, {"untracked", "?"}, {"submodule", "submodule"},
}
var iconThemeNames = []string{"default", "file", "folder", "code", "image", "branch", "remote", "tag", "commit", "worktree", "working", "stash", "recent", "star", "search", "settings"}
var widgetThemeRoles = []string{"select.border", "action.border", "input.border", "icon", "primary.background", "primary.hover", "primary.pressed", "primary.text"}
var themeGroups = []struct{ id, label string }{
	{"interface", "界面"}, {"regions", "区域"}, {"code", "代码与 Diff"}, {"syntax", "语法"}, {"graph", "分支图"}, {"refs", "引用"}, {"status", "文件状态"}, {"search", "搜索命中"}, {"icons", "图标"}, {"widgets", "控件点缀"},
}

func fileThemeRole(status string) string {
	if status == "submodule" {
		return "submodule"
	}
	if status == "?" {
		return "untracked"
	}
	for _, r := range fileThemeStatuses {
		if r.status != "" && status != "" && status[0] == r.status[0] {
			return r.id
		}
	}
	if status != "" {
		return "modified"
	}
	return "file"
}

// Projection helpers accept an explicit owner only for its current palette.
// Native contexts own detached copies; safe editor palettes and headless views
// cannot inherit preview colors when their palette differs from that owner.
func paletteApp(c *ui.Context, apps []*App) *App {
	if len(apps) > 0 && apps[0] != nil && apps[0].theme != nil && c.Theme() != nil && *apps[0].theme == *c.Theme() {
		return apps[0]
	}
	return nil
}
func paletteBase(c *ui.Context, apps []*App) *ui.Theme {
	if a := paletteApp(c, apps); a != nil {
		if a.themeBase != nil {
			return a.themeBase
		}
	}
	return c.Theme()
}
func paletteColor(c *ui.Context, role string, fallback ui.Color, apps ...*App) ui.Color {
	if a := paletteApp(c, apps); a != nil {
		return a.themeColor(role, fallback)
	}
	return fallback
}
func fileStatusForeground(c *ui.Context, status string, selected bool, apps ...*App) ui.Color {
	role := "status." + fileThemeRole(status)
	if selected {
		role += ".selected"
	}
	return paletteColor(c, role, statusColor(status, c.Theme().Dark, selected), apps...)
}
func iconThemeRole(name string) string {
	for _, n := range iconThemeNames {
		if n == name {
			return n
		}
	}
	return "default"
}
func paletteIcon(c *ui.Context, name string, apps ...*App) ui.Color {
	base := paletteBase(c, apps)
	fallback := themeIconColor(base, name)
	if !prismTheme(base) {
		fallback = c.Theme().TextMuted
	}
	return paletteColor(c, "icon."+iconThemeRole(name), fallback, apps...)
}
func widgetBaseColor(base *ui.Theme, role string) ui.Color {
	if accentWidgets(base) {
		switch role {
		case "select.border":
			return widgetAccent(base, "select")
		case "action.border", "icon":
			return widgetAccent(base, "action")
		case "input.border":
			return widgetAccent(base, "input")
		case "primary.background":
			return ui.Hex("#0865da")
		case "primary.hover", "primary.pressed":
			return ui.Hex("#0756ba")
		case "primary.text":
			return ui.Hex("#ffffff")
		}
	}
	switch role {
	case "icon":
		return base.TextMuted
	case "primary.background":
		return base.Accent
	case "primary.hover":
		return base.AccentHover
	case "primary.pressed":
		return base.AccentPressed
	case "primary.text":
		return base.AccentText
	}
	return base.Border
}
func paletteWidget(c *ui.Context, role string, apps ...*App) ui.Color {
	return paletteColor(c, "widget."+role, widgetBaseColor(paletteBase(c, apps), role), apps...)
}
func widgetDecorated(c *ui.Context, role string, apps ...*App) bool {
	base := paletteBase(c, apps)
	if accentWidgets(base) {
		return true
	}
	if a := paletteApp(c, apps); a != nil {
		if colors := a.displayColors(); colors != nil {
			for _, r := range widgetThemeRoles {
				if r == role || role == "primary" && strings.HasPrefix(r, "primary.") {
					raw := colors["widget."+r]
					if raw == "" {
						continue
					}
					if col, err := parseThemeColor(raw); err == nil && col != widgetBaseColor(base, r) {
						return true
					}
				}
			}
		}
	}
	return false
}
func searchThemeColors(dark bool) (ui.Color, ui.Color) {
	if dark {
		return ui.Hex("#866700"), ui.Hex("#ffffff")
	}
	return ui.Hex("#ffdc6e"), ui.Hex("#28220c")
}
func extendedThemeDefaults(t *ui.Theme, add func(string, string, string, ui.Color)) {
	for _, r := range fileThemeStatuses {
		add("status."+r.id, r.id, "文件状态", statusColor(r.status, t.Dark, false))
		add("status."+r.id+".selected", r.id+" selected", "文件状态", statusColor(r.status, t.Dark, true))
	}
	bg, fg := searchThemeColors(t.Dark)
	add("search.match.background", "match background", "搜索命中", bg)
	add("search.match.text", "match text", "搜索命中", fg)
	add("search.navigation.text", "navigation text", "搜索命中", t.Text)
	add("search.navigation.text.selected", "navigation selected text", "搜索命中", t.AccentText)
	for _, name := range iconThemeNames {
		add("icon."+name, name, "图标", themeIconColor(t, name))
	}
	add("icon.selected", "selected", "图标", t.AccentText)
	for _, r := range widgetThemeRoles {
		add("widget."+r, r, "控件点缀", widgetBaseColor(t, r))
	}
}

// Newly introduced roles inherit the same effective UI colors used by a legacy
// palette at render time. Completing an old theme is not an edit or a save.
func completeThemeColors(t customTheme) customTheme {
	t = cloneTheme(t)
	if t.Version != 1 || !builtinTheme(t.Base) {
		return t
	}
	defaults, _ := themeDefaults(t.Base)
	base := appTheme(t.Base)
	effective := *base
	applyThemeFields(&effective, "ui.", t.Colors)
	if !prismTheme(base) {
		for _, name := range iconThemeNames {
			defaults["icon."+name] = themeHex(effective.TextMuted)
		}
	}
	defaults["icon.selected"] = themeHex(effective.AccentText)
	defaults["search.navigation.text"] = themeHex(effective.Text)
	defaults["search.navigation.text.selected"] = themeHex(effective.AccentText)
	for k, v := range defaults {
		if _, ok := t.Colors[k]; !ok {
			t.Colors[k] = v
		}
	}
	return t
}
