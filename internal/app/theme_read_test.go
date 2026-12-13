package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func paletteObservationApp(mode string) *App {
	a := &App{prefs: defaults()}
	colors, _ := themeDefaults("ocean")
	definition := customTheme{ID: "custom:bench", Name: "Bench", Version: 1, Base: "ocean", Colors: colors}
	switch mode {
	case "builtin":
		a.prefs.Theme = "prism-light"
	case "missing":
		a.prefs.Theme = "custom:absent"
	case "sparse", "custom":
		if mode == "sparse" {
			definition.Colors = map[string]string{"ui.Background": "#123456"}
		}
		a.prefs.Theme = definition.ID
		a.prefs.CustomThemes = map[string]customTheme{definition.ID: definition}
	case "preview":
		a.themeEditor.Open = true
		a.themeEditor.Preview = true
		a.themeEditor.Draft = definition
	}
	a.refreshTheme()
	return a
}
func TestThemeReadTracksPreviewSavedEditsAndFallbacks(t *testing.T) {
	a := paletteObservationApp("custom")
	fallback := ui.Hex("#010203")
	key := "widget.icon"
	saved := a.prefs.CustomThemes[a.prefs.Theme]
	saved.Colors[key] = "#102030"
	check := func(want ui.Color) {
		t.Helper()
		if got := a.themeColor(key, fallback); got != want {
			t.Fatalf("color %#v, want %#v", got, want)
		}
	}
	check(ui.Hex("#102030"))
	a.themeEditor.Open = true
	a.themeEditor.Preview = true
	a.themeEditor.Draft = cloneTheme(saved)
	a.themeEditor.Draft.Colors[key] = "#33669944"
	check(ui.Hex("#33669944"))
	a.themeEditor.Draft.Colors[key] = ""
	check(fallback)
	a.themeEditor.Draft.Colors[key] = "#0f0"
	check(fallback)
	a.themeEditor.Draft.Base = "missing"
	check(ui.Hex("#102030"))
	a.themeEditor.Preview = false
	saved.Colors[key] = "#aBCdEf"
	check(ui.Hex("#abcdef"))
	delete(saved.Colors, key)
	check(fallback)
	saved.Colors[key] = "#aBCdEf"
	saved.ID = "custom:other"
	a.prefs.CustomThemes[a.prefs.Theme] = saved
	check(fallback)
	a.prefs.Theme = "system"
	check(fallback)
}

func TestThemeWidgetColorOnlyForMatchingPalette(t *testing.T) {
	a := paletteObservationApp("custom")
	a.prefs.CustomThemes[a.prefs.Theme].Colors["widget.icon"] = "#102030"
	var decorated bool
	var role ui.Color
	active := true
	tt := ui.NewTester(func(c *ui.Context) {
		theme := *a.theme
		if !active {
			theme.TextMuted = ui.Hex("#aa2233")
		}
		c.SetTheme(&theme)
		decorated = widgetDecorated(c, "icon", a)
		role = paletteWidget(c, "icon", a)
	}, 260, 200)
	if !decorated || role != ui.Hex("#102030") {
		t.Fatal("custom role missing", decorated, role)
	}
	active = false
	tt.Frame()
	if decorated || role != ui.Hex("#aa2233") {
		t.Fatal("mismatched palette borrowed custom color", decorated, role)
	}
}

func BenchmarkThemeReads(b *testing.B) {
	for _, mode := range []string{"builtin", "custom", "preview", "missing", "sparse"} {
		b.Run(mode+"/color", func(b *testing.B) {
			a := paletteObservationApp(mode)
			b.ReportAllocs()
			for b.Loop() {
				a.themeColor("region.sidebar", ui.Color{})
			}
		})
		b.Run(mode+"/palette", func(b *testing.B) {
			a := paletteObservationApp(mode)
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(a.theme)
				for name := range appIcons {
					paletteIcon(c, name, a)
					if widgetDecorated(c, "icon", a) {
						paletteWidget(c, "icon", a)
					}
				}
			}, 320, 640)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Frame()
			}
		})
		b.Run(mode+"/frame", func(b *testing.B) {
			a := paletteObservationApp(mode)
			_, s := sidebarScaleFixture(1)
			a.sessions.Append(s)
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.renderSidebar(c, s) }, 320, 640)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Frame()
			}
		})
	}
}
