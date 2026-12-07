package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"strings"
)

func appTheme(name string) *ui.Theme {
	var t *ui.Theme
	if name == "gitweb" || name == "prism-light" || name == "macos-light" || name == "accent-light" {
		t = ui.LightTheme()
		t.Background = ui.Hex("#fafaf8")
		t.Surface = ui.Hex("#f0efeb")
		t.SurfaceHover = ui.Hex("#e7e6e0")
		t.SurfacePressed = ui.Hex("#deddd6")
		t.Text = ui.Hex("#242424")
		t.TextMuted = ui.Hex("#66645e")
		t.Border = ui.Hex("#d6d4cc")
		t.Accent = ui.Hex("#dce8f2")
		t.AccentText = ui.Hex("#173a56")
		t.AccentHover = ui.Hex("#cbdde9")
		t.AccentPressed = ui.Hex("#bdd2e1")
		t.Selection = ui.RGBA(49, 99, 133, .16)
		t.Focus = ui.RGBA(49, 99, 133, .65)
	} else {
		t = ui.DarkTheme()
		t.Background = ui.Hex("#191a1d")
		t.Surface = ui.Hex("#222327")
		t.Border = ui.Hex("#35363b")
		t.Accent = ui.Hex("#345b82")
		t.AccentText = ui.Hex("#f1f4f8")
		t.AccentHover = ui.Hex("#426d96")
		t.AccentPressed = ui.Hex("#294968")
		t.Focus = ui.RGBA(126, 170, 210, .7)
	}
	switch name {
	case "macos-light", "accent-light":
		t.Background = ui.Hex("#fafafa")
		t.Surface = ui.Hex("#f0f0f2")
		t.SurfaceHover = ui.Hex("#e5e5e9")
		t.SurfacePressed = ui.Hex("#dcdce2")
		t.Border = ui.Hex("#ceced4")
		t.Text = ui.Hex("#242426")
		t.TextMuted = ui.Hex("#626268")
		t.Accent = ui.Hex("#dce9fb")
		t.AccentText = ui.Hex("#18395f")
		t.AccentHover = ui.Hex("#cedff7")
		t.AccentPressed = ui.Hex("#bfd4f1")
		t.Focus = ui.Hex("#0062c7")
		t.Selection = ui.RGBA(0, 98, 199, .20)
		if name == "accent-light" {
			t.Focus = ui.Hex("#7850ba")
			t.Accent = ui.Hex("#b8d8ff")
			t.AccentText = ui.Hex("#092f67")
			t.AccentHover = ui.Hex("#a3caff")
			t.SurfaceHover = ui.Hex("#e4ceff")
			t.SurfacePressed = ui.Hex("#d0a6ff")
			t.Border = ui.Hex("#d0cadc")
		}
	case "macos-dark", "accent-dark":
		t.Background = ui.Hex("#1e1e20")
		t.Surface = ui.Hex("#2b2b2e")
		t.SurfaceHover = ui.Hex("#38383c")
		t.SurfacePressed = ui.Hex("#424248")
		t.Border = ui.Hex("#505056")
		t.Text = ui.Hex("#ededf0")
		t.TextMuted = ui.Hex("#b0b0b8")
		t.Accent = ui.Hex("#284d77")
		t.AccentHover = ui.Hex("#355f8d")
		t.AccentPressed = ui.Hex("#203d60")
		t.Focus = ui.Hex("#72b4fa")
		t.Selection = ui.RGBA(80, 155, 238, .30)
		if name == "accent-dark" {
			t.Focus = ui.Hex("#ba9aee")
			t.Accent = ui.Hex("#174d91")
			t.AccentHover = ui.Hex("#215fa8")
			t.SurfaceHover = ui.Hex("#482e66")
			t.SurfacePressed = ui.Hex("#633b87")
			t.Border = ui.Hex("#514b5e")
		}
	case "prism-dark":
		t.Background = ui.Hex("#1b202b")
		t.Surface = ui.Hex("#252c38")
		t.SurfaceHover = ui.Hex("#354252")
		t.SurfacePressed = ui.Hex("#3c4b60")
		t.Border = ui.Hex("#465365")
		t.Text = ui.Hex("#e8edf4")
		t.TextMuted = ui.Hex("#abb6c5")
		t.Accent = ui.Hex("#364668")
		t.AccentHover = ui.Hex("#475b80")
		t.AccentPressed = ui.Hex("#2e3d5a")
		t.Focus = ui.Hex("#bf9af7")
		t.Selection = ui.RGBA(157, 184, 238, .26)
	case "prism-light":
		t.Background = ui.Hex("#faf9fc")
		t.Surface = ui.Hex("#eef1f7")
		t.SurfaceHover = ui.Hex("#e2e8f2")
		t.SurfacePressed = ui.Hex("#d7dfeb")
		t.Border = ui.Hex("#c3cbd8")
		t.Text = ui.Hex("#283344")
		t.TextMuted = ui.Hex("#596577")
		t.Accent = ui.Hex("#e4eaf8")
		t.AccentText = ui.Hex("#243c60")
		t.AccentHover = ui.Hex("#d8e2f4")
		t.AccentPressed = ui.Hex("#cbd9ed")
		t.Focus = ui.Hex("#79509b")
		t.Selection = ui.RGBA(93, 120, 187, .22)
	case "ocean":
		t.Background = ui.Hex("#111e2b")
		t.Surface = ui.Hex("#192b3b")
		t.SurfaceHover = ui.Hex("#233e50")
		t.SurfacePressed = ui.Hex("#294b5e")
		t.Border = ui.Hex("#345267")
		t.Accent = ui.Hex("#20576a")
		t.AccentHover = ui.Hex("#2b6b7e")
		t.AccentPressed = ui.Hex("#184759")
		t.Focus = ui.Hex("#55c6d1")
		t.Selection = ui.RGBA(85, 198, 209, .22)
	case "plum":
		t.Background = ui.Hex("#231b2c")
		t.Surface = ui.Hex("#30253b")
		t.SurfaceHover = ui.Hex("#42324e")
		t.SurfacePressed = ui.Hex("#4b3959")
		t.Border = ui.Hex("#594268")
		t.Accent = ui.Hex("#62416e")
		t.AccentHover = ui.Hex("#785386")
		t.AccentPressed = ui.Hex("#51355d")
		t.Focus = ui.Hex("#d5a0e3")
		t.Selection = ui.RGBA(213, 160, 227, .22)
	}
	t.Spacing = 2
	t.FontSize = 12
	t.Radius = 3
	return t
}
func (a *App) syncWindowBackground() {
	if a.win != nil {
		if a.theme != nil {
			color := a.customThemeRegion(a.theme, "toolbar")
			_ = a.win.SetBackgroundColor(themeHex(color))
		}
	}
}
func codeTheme(c *ui.Context) *editor.Theme { return baseCodeTheme(c.Theme()) }
func statusStyle(status string, dark bool) (string, string, ui.Color) {
	code, label, light, deep := "", "文件", "#66645e", "#a1a1aa"
	switch {
	case status == "?":
		code, label, light, deep = "?", "未跟踪", "#157c3d", "#7acb94"
	case strings.HasPrefix(status, "A"):
		code, label, light, deep = "A", "新增", "#157c3d", "#7acb94"
	case strings.HasPrefix(status, "D"):
		code, label, light, deep = "D", "删除", "#b42b2b", "#f28b87"
	case strings.HasPrefix(status, "R"):
		code, label, light, deep = "R", "重命名", "#7650a0", "#c4a1e9"
	case strings.HasPrefix(status, "C"):
		code, label, light, deep = "C", "复制", "#216b9b", "#86bde3"
	case strings.HasPrefix(status, "U"):
		code, label, light, deep = "U", "冲突", "#b45a00", "#edbd74"
	case status == "submodule":
		code, label, light, deep = "S", "子模块", "#216b9b", "#86bde3"
	case status != "":
		code, label, light, deep = string(status[0]), "修改", "#946000", "#e4c477"
	}
	color := ui.Hex(light)
	if dark {
		color = ui.Hex(deep)
	}
	return code, label, color
}

// Accent is a control/selection background, never a link foreground.
func linkForeground(dark, selected bool) ui.Color {
	if dark {
		if selected {
			return ui.Hex("#d4eaff")
		}
		return ui.Hex("#8fc7ff")
	}
	if selected {
		return ui.Hex("#003b7a")
	}
	return ui.Hex("#064f9e")
}
func statusColor(status string, dark, selected bool) ui.Color {
	_, _, normal := statusStyle(status, dark)
	if !selected {
		return normal
	}
	light, deep := "#333333", "#e5e7eb"
	switch {
	case status == "?" || strings.HasPrefix(status, "A"):
		light, deep = "#0a5a2a", "#b2efc4"
	case strings.HasPrefix(status, "D"):
		light, deep = "#951f22", "#ffc0ba"
	case strings.HasPrefix(status, "R"):
		light, deep = "#592f85", "#e3ceff"
	case strings.HasPrefix(status, "C") || status == "submodule":
		light, deep = "#124f7a", "#bee3ff"
	case strings.HasPrefix(status, "U"):
		light, deep = "#7b3e00", "#ffe0ac"
	case status != "":
		light, deep = "#704600", "#ffe1a3"
	}
	if dark {
		return ui.Hex(deep)
	}
	return ui.Hex(light)
}
func secondaryForeground(t *ui.Theme, selected bool) ui.Color {
	if selected {
		return t.AccentText
	}
	return t.TextMuted
}

// Match the initial native window fill to the toolbar before its first frame.
func windowBackground(theme string) string {
	color := themeRegion(appTheme(theme), "toolbar")
	return fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B)
}

type namedTheme struct{ id, label string }

var themeChoices = []namedTheme{{"", "深色"}, {"gitweb", "Gitweb 浅色"}, {"ocean", "海洋"}, {"plum", "紫莓"}, {"prism-dark", "棱彩深色"}, {"prism-light", "棱彩浅色"}, {"macos-light", "macOS 浅色"}, {"macos-dark", "macOS 深色"}, {"accent-light", "点缀浅色"}, {"accent-dark", "点缀深色"}}

func systemTheme(dark bool) string {
	if dark {
		return "macos-dark"
	}
	return "macos-light"
}

func themeLabel(name string) string {
	if name == "system" {
		return "跟随系统"
	}
	for _, choice := range themeChoices {
		if choice.id == name {
			return choice.label
		}
	}
	return "深色"
}

// Multicolor themes distribute restrained hues by region and icon meaning.
// All other themes keep their original surfaces and neutral icon colors.
func prismTheme(t *ui.Theme) bool {
	return t.Background == ui.Hex("#1b202b") || t.Background == ui.Hex("#faf9fc")
}
func themeRegion(t *ui.Theme, region string) ui.Color {
	if !prismTheme(t) {
		if region == "detail" {
			return t.Background
		}
		return t.Surface
	}
	dark, light := "#252c38", "#eef1f7"
	switch region {
	case "toolbar":
		dark, light = "#30283b", "#f2ecf7"
	case "sidebar":
		dark, light = "#202e32", "#edf5f2"
	case "detail":
		dark, light = "#2b2925", "#faf4eb"
	}
	if t.Dark {
		return ui.Hex(dark)
	}
	return ui.Hex(light)
}
func themeIconColor(t *ui.Theme, name string) ui.Color {
	if !prismTheme(t) {
		return t.TextMuted
	}
	dark, light := "#8db6ef", "#315ea3"
	switch name {
	case "branch", "worktree", "code":
		dark, light = "#80cbbb", "#207365"
	case "remote", "settings", "image":
		dark, light = "#c5a3e8", "#79509b"
	case "tag", "star", "folder":
		dark, light = "#e6c478", "#8a650c"
	case "stash", "recent", "search":
		dark, light = "#e8a0b6", "#a94b63"
	}
	if t.Dark {
		return ui.Hex(dark)
	}
	return ui.Hex(light)
}

// These palettes keep every large surface neutral; only controls carry color.
func accentWidgets(t *ui.Theme) bool {
	return t.Focus == ui.Hex("#7850ba") || t.Focus == ui.Hex("#ba9aee")
}
func widgetAccent(t *ui.Theme, role string) ui.Color {
	dark, light := "#d59bff", "#8926cb"
	switch role {
	case "input":
		dark, light = "#35eed0", "#00806f"
	case "action":
		dark, light = "#82c2ff", "#006ce5"
	}
	if t.Dark {
		return ui.Hex(dark)
	}
	return ui.Hex(light)
}
