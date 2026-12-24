package app

import (
	"testing"
	"xggit/internal/colors"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

func TestThemeCaretsVisibleInActualInput(t *testing.T) {
	for _, choice := range colors.Builtin {
		t.Run(choice.ID, func(t *testing.T) {
			theme := colors.Theme(choice.ID)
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
