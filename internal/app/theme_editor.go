package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"xggit/internal/viewui"
)

func themeWarnings(t customTheme) string {
	warning, _, _ := themeContrastPreview(t, localeText(nil))
	return warning
}

// Preview the weakest of the same three pairs used by the editor warning.
// Keep the editor controls on their safe palette, including invalid drafts.
func themeContrastPreview(t customTheme, localize func(string) string) (string, ui.Color, ui.Color) {
	th := appTheme(t.Base)
	applyThemeFields(th, "ui.", t.Colors)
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
			warnings = append(warnings, fmt.Sprintf("%s %.2f∶1", localize(pair.name), ratio))
		}
	}
	if len(warnings) == 0 {
		return "", fg, bg
	}
	return strings.Join(warnings, " · ") + " · " + localize("建议至少 4.5∶1"), fg, bg
}

// Dialog links are text on the background, never accent-filled selections.
func dialogLinkColor(theme *ui.Theme) ui.Color {
	if theme == nil {
		theme = appTheme("")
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
