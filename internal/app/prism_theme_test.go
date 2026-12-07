package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/viewui"
)

func TestThemeCaretsVisibleInActualInput(t *testing.T) {
	for _, choice := range themeChoices {
		t.Run(choice.id, func(t *testing.T) {
			theme := appTheme(choice.id)
			if ratio := colorContrast(theme.Text, theme.Surface); ratio < 4.5 {
				t.Fatalf("caret contrast %.2f", ratio)
			}
			value := ""
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(theme)
				viewui.TextInput(c, "test/entry", "test-instance", value, viewui.TextDecoration{}).Element.Width(200).Label("entry").AutoFocus()
			}, 240, 70)
			r, _ := tt.Find("entry")
			img := tt.Image()
			pixels := 0
			for y := int(r.Y) + 3; y < int(r.Y+r.H)-3; y++ {
				for x := int(r.X) + 3; x < int(r.X+r.W)-3; x++ {
					pixel := img.RGBAAt(x, y)
					if pixel.R == theme.Text.R && pixel.G == theme.Text.G && pixel.B == theme.Text.B {
						pixels++
					}
				}
			}
			if pixels < 8 {
				t.Fatalf("input caret not painted: %d pixels", pixels)
			}
		})
	}
}
func TestPrismRegionsAndIconsRemainReadable(t *testing.T) {
	for _, name := range []string{"prism-dark", "prism-light"} {
		theme := appTheme(name)
		distinct := map[ui.Color]bool{}
		for _, region := range []string{"toolbar", "sidebar", "detail"} {
			bg := themeRegion(theme, region)
			distinct[bg] = true
			for _, fg := range []ui.Color{theme.Text, theme.TextMuted} {
				if ratio := colorContrast(fg, bg); ratio < 4.5 {
					t.Fatalf("%s/%s text contrast %.2f", name, region, ratio)
				}
			}
			for _, icon := range []string{"file", "branch", "remote", "tag", "recent"} {
				if ratio := colorContrast(themeIconColor(theme, icon), bg); ratio < 4.5 {
					t.Fatalf("%s/%s/%s contrast %.2f", name, region, icon, ratio)
				}
			}
		}
		if len(distinct) != 3 {
			t.Fatal("region colors not distinct")
		}
	}
}
