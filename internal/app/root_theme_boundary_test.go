package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRootNativeThemeCannotWriteCorePalette(t *testing.T) {
	a, _, _ := readingFixture(t)
	a.refreshTheme()
	before, base := *a.theme, *a.themeBase
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		if c.Theme() == a.theme || c.Theme() == a.themeBase || *c.Theme() != before || paletteApp(c, []*App{a}) != a {
			t.Fatal("root palette was shared or lost explicit Core projection scope")
		}
		// Native widgets have this capability. A hostile or accidental edit
		// must affect only the current render tree, never installed business.
		c.Theme().Text = ui.Hex("#010203")
		c.Theme().FontSize = 99
	}, 1000, 700)
	tt.Frame()
	if *a.theme != before || *a.themeBase != base || a.prefs.FontSize == 99 {
		t.Fatal("native theme mutation reached Core palette or settings")
	}
}
