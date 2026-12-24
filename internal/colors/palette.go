package colors

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"xggit/internal/themeedit"
	"xggit/internal/viewui"
)

// Palette is what the application is painted with: a built-in theme, and what
// the user has changed about it. It is made once for each choice or edit, and
// never changes itself. The zero value has no theme yet.
type Palette struct {
	base, theme *ui.Theme
	custom      map[string]string
	key         string
}

// New is the palette of a built-in theme, or of the user's own.
func New(name string, own *themeedit.Definition) Palette {
	if own == nil {
		p := Palette{base: Theme(name), key: "built-in"}
		p.theme = p.base
		return p
	}
	base := Theme(own.Base)
	theme := *base
	applyFields(&theme, "ui.", own.Colors)
	return Palette{base: base, theme: &theme, custom: own.Colors, key: fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q %q", own.Base, own.Colors)))}
}

// Theme is a copy of what the controls are drawn with, or nil.
func (p Palette) Theme() *ui.Theme {
	if p.theme == nil {
		return nil
	}
	theme := *p.theme
	return &theme
}

// Key changes with the colors that the user has changed.
func (p Palette) Key() string { return p.key }

// In is the palette for something that is drawn with a theme. What is drawn
// with another one, such as the theme editor, takes no color from this palette.
func (p Palette) In(t *ui.Theme) Palette {
	if p.theme != nil && t != nil && *p.theme == *t {
		return p
	}
	return Palette{base: t, theme: t}
}

// Own is the color that the user has chosen for a role, or the one that it has
// otherwise.
func (p Palette) Own(role string, otherwise ui.Color) ui.Color {
	if raw := p.custom[role]; raw != "" {
		if c, err := Parse(raw); err == nil {
			return c
		}
	}
	return otherwise
}

func (p Palette) Icon(name string) ui.Color {
	color := p.theme.TextMuted
	if prism(p.base) {
		color = builtinIcon(p.base, name)
	}
	return p.Own("icon."+iconRole(name), color)
}

func (p Palette) Widget(role string) ui.Color {
	return p.Own("widget."+role, builtinWidget(p.base, role))
}

// Decorated reports whether a control has colors of its own, apart from those
// of the interface. The role "primary" stands for all of its parts.
func (p Palette) Decorated(role string) bool {
	if accented(p.base) {
		return true
	}
	for _, r := range widgetRoles {
		if r != role && (role != "primary" || !strings.HasPrefix(r, "primary.")) {
			continue
		}
		if color := builtinWidget(p.base, r); p.Own("widget."+r, color) != color {
			return true
		}
	}
	return false
}

// Control is the color of the icon on a control.
func (p Palette) Control(icon string) ui.Color {
	if p.Decorated("icon") {
		return p.Widget("icon")
	}
	return p.Icon(icon)
}

// Status is the color of a file with this status.
func (p Palette) Status(status string, selected bool) ui.Color {
	role := "status." + fileRole(status)
	if selected {
		role += ".selected"
	}
	return p.Own(role, statusColor(status, p.theme.Dark, selected))
}

// Region is the background of a part of the window that is drawn with a theme.
func (p Palette) Region(t *ui.Theme, region string) ui.Color {
	return p.Own("region."+region, builtinRegion(t, region))
}

// Match is the background and the text of what a search has found.
func (p Palette) Match(dark bool) (background, text ui.Color) {
	background, text = builtinMatch(dark)
	return p.Own("search.match.background", background), p.Own("search.match.text", text)
}

// Badge is the background and the text of a reference.
func (p Palette) Badge(kind string, dark bool) (background, text ui.Color) {
	background, text = builtinBadge(kind, dark)
	return p.Own("ref."+kind+".background", background), p.Own("ref."+kind+".text", text)
}

// Graph is the colors of the lanes.
func (p Palette) Graph(dark bool) [5]ui.Color {
	lanes := builtinGraph(dark)
	for i := range lanes {
		lanes[i] = p.Own(fmt.Sprint("graph.", i+1), lanes[i])
	}
	return lanes
}

// Code is how code is colored where a theme is drawn.
func (p Palette) Code(t *ui.Theme) *editor.Theme {
	code := Code(t)
	applyFields(code, "editor.", p.custom)
	if p.custom != nil {
		for _, role := range syntaxRoles {
			code.Tokens[role.kind].Color = p.Own("syntax."+role.name, code.Tokens[role.kind].Color)
		}
	}
	return code
}

// Contrast warns about text of a theme that is hard to read, and gives the
// pair that is hardest.
func Contrast(t themeedit.Definition, text func(string) string) (warning string, foreground, background ui.Color) {
	th := Theme(t.Base)
	applyFields(th, "ui.", t.Colors)
	fg, bg := th.Text, th.Background
	lowest := viewui.Contrast(fg, bg)
	warnings := []string{}
	for _, pair := range []struct {
		name   string
		fg, bg ui.Color
	}{
		{"正文 / 背景", th.Text, th.Background}, {"正文 / 控件背景", th.Text, th.Surface}, {"强调文字 / 强调色", th.AccentText, th.Accent},
	} {
		ratio := viewui.Contrast(pair.fg, pair.bg)
		if ratio < lowest {
			fg, bg, lowest = pair.fg, pair.bg, ratio
		}
		if ratio < 4.5 {
			warnings = append(warnings, fmt.Sprintf("%s %.2f∶1", text(pair.name), ratio))
		}
	}
	if len(warnings) == 0 {
		return "", fg, bg
	}
	return strings.Join(warnings, " · ") + " · " + text("建议至少 4.5∶1"), fg, bg
}
