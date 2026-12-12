package app

import (
	"github.com/egoist/mygo/ui"
	"math"
)

func themeWarnings(t customTheme) string {
	uiTheme := appTheme(t.Base)
	applyThemeFields(uiTheme, "ui.", t.Colors)
	if themeContrast(uiTheme.Text, uiTheme.Background) < 4.5 || themeContrast(uiTheme.Text, uiTheme.Surface) < 4.5 || themeContrast(uiTheme.AccentText, uiTheme.Accent) < 4.5 {
		return "文字对比度偏低，请检查预览"
	}
	return ""
}

func themeContrast(a, b ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		linear := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + .05) / (y + .05)
}

// Dialog links are text on the background, never accent-filled selections.
func dialogLinkColor(theme *ui.Theme) ui.Color {
	if theme == nil {
		theme = appTheme("")
	}
	bg := theme.Background
	link := linkForeground(theme.Dark, false)
	if themeContrast(link, bg) >= 4.5 {
		return link
	}
	for _, candidate := range []ui.Color{linkForeground(!theme.Dark, false), theme.Text, ui.Hex("#000000")} {
		if themeContrast(candidate, bg) >= 4.5 {
			return candidate
		}
	}
	return ui.Hex("#ffffff")
}
