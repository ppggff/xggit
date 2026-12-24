package colors

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"xggit/internal/viewui"
)

// Status is the letter and the name of a file status.
func Status(status string) (letter, name string) {
	letter, name, _ = statusStyle(status, false)
	return letter, name
}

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

// Link is the color of a link on the background of a dialog.
func Link(theme *ui.Theme) ui.Color {
	if theme == nil {
		theme = Theme("")
	}
	bg := theme.Background
	link := linkForeground(theme.Dark, false)
	if viewui.Contrast(link, bg) >= 4.5 {
		return link
	}
	for _, candidate := range []ui.Color{linkForeground(!theme.Dark, false), theme.Text, ui.Hex("#000000")} {
		if viewui.Contrast(candidate, bg) >= 4.5 {
			return candidate
		}
	}
	return ui.Hex("#ffffff")
}

// builtinBadge gives the background and the text of a reference.
func builtinBadge(kind string, dark bool) (background, text ui.Color) {
	if dark {
		return darkBadge(kind)
	}
	return lightBadge(kind)
}

func darkBadge(kind string) (ui.Color, ui.Color) {
	switch kind {
	case "tracking":
		return ui.Hex("#234247"), ui.Hex("#b0dde3")
	case "branch":
		return ui.Hex("#273e31"), ui.Hex("#b2d6b9")
	case "remote":
		return ui.Hex("#3c3048"), ui.Hex("#d5bce4")
	case "tag":
		return ui.Hex("#463d28"), ui.Hex("#e0cf9d")
	default:
		return ui.Hex("#293e4c"), ui.Hex("#b7d7ea")
	}
}

func lightBadge(kind string) (ui.Color, ui.Color) {
	switch kind {
	case "tracking":
		return ui.Hex("#dcecef"), ui.Hex("#134952")
	case "branch":
		return ui.Hex("#e1efdf"), ui.Hex("#003300")
	case "remote":
		return ui.Hex("#e9e2ef"), ui.Hex("#4b2468")
	case "tag":
		return ui.Hex("#f2eac5"), ui.Hex("#4d4500")
	default:
		return ui.Hex("#dce8f2"), ui.Hex("#173a56")
	}
}

func builtinMatch(dark bool) (ui.Color, ui.Color) {
	if dark {
		return ui.Hex("#866700"), ui.Hex("#ffffff")
	}
	return ui.Hex("#ffdc6e"), ui.Hex("#28220c")
}

func builtinGraph(dark bool) [5]ui.Color {
	if dark {
		return [5]ui.Color{ui.Hex("#76b5c5"), ui.Hex("#c9a86a"), ui.Hex("#a899d4"), ui.Hex("#81b798"), ui.Hex("#cf8d9c")}
	}
	return [5]ui.Color{ui.Hex("#267288"), ui.Hex("#946a20"), ui.Hex("#6d51a2"), ui.Hex("#32794b"), ui.Hex("#a3475f")}
}
