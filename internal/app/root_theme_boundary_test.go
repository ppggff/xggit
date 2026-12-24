package app

import (
	"testing"
	"xggit/internal/themeedit"

	"github.com/egoist/mygo/ui"
)

func TestRootNativeThemeCannotWriteCorePalette(t *testing.T) {
	a, _, _ := readingFixture(t)
	a.prefs.CustomThemes = map[string]themeedit.Definition{"custom:own": {Version: 1, ID: "custom:own", Name: "Own", Base: "gitweb", Colors: map[string]string{"icon.branch": "#10c3f5", "widget.icon": "#f652a2"}}}
	a.prefs.Theme = "custom:own"
	a.refreshTheme()
	before := *a.colors.Theme()
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		if *c.Theme() != before || !a.paint(c).Decorated("icon") || a.paint(c).Icon("branch") != ui.Hex("#10c3f5") {
			t.Fatal("root palette was shared or lost explicit Core projection scope")
		}
		// Native widgets have this capability. A hostile or accidental edit
		// must affect only the current render tree, never installed business.
		c.Theme().Text = ui.Hex("#010203")
		c.Theme().FontSize = 99
	}, 1000, 700)
	tt.Frame()
	if *a.colors.Theme() != before || a.prefs.FontSize == 99 {
		t.Fatal("native theme mutation reached Core palette or settings")
	}
}
