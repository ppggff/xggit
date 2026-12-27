package app

import (
	"testing"
	"xggit/internal/colors"
	"xggit/internal/themeedit"

	"github.com/egoist/mygo/ui"
)

func paletteObservationApp(mode string) *App {
	a := &App{prefs: defaults()}
	roles, _ := colors.Defaults("ocean")
	definition := themeedit.Definition{ID: "custom:bench", Name: "Bench", Version: 1, Base: "ocean", Colors: roles}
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
		a.prefs.CustomThemes = map[string]themeedit.Definition{definition.ID: definition}
	case "preview":
		changeTheme(a, func(e *themeedit.State) { *e = themeedit.State{Open: true, Preview: true, Draft: definition} })
	}
	a.refreshTheme()
	return a
}
func TestThemeReadTracksPreviewSavedEditsAndFallbacks(t *testing.T) {
	a := paletteObservationApp("custom")
	fallback := ui.Hex("#010203")
	key := "widget.icon"
	saved := themeedit.Clone(a.prefs.CustomThemes[a.prefs.Theme])
	check := func(want ui.Color) {
		t.Helper()
		a.refreshTheme()
		if got := a.colors.Own(key, fallback); got != want {
			t.Fatalf("color %#v, want %#v", got, want)
		}
	}
	keep := func(id string, change func(*themeedit.Definition)) {
		next := themeedit.Clone(saved)
		change(&next)
		a.prefs.CustomThemes = map[string]themeedit.Definition{id: next}
	}
	preview := func(color string) {
		changeTheme(a, func(e *themeedit.State) {
			*e = themeedit.State{Open: true, Preview: true, Draft: themeedit.Clone(saved)}
			e.Draft.Colors[key] = color
		})
	}
	colored := func(color string) func(*themeedit.Definition) {
		return func(d *themeedit.Definition) { d.Colors[key] = color }
	}
	keep(saved.ID, colored("#102030"))
	check(ui.Hex("#102030"))
	preview("#33669944")
	check(ui.Hex("#33669944"))
	preview("")
	check(fallback)
	preview("#0f0")
	check(fallback)
	changeTheme(a, func(e *themeedit.State) { e.Draft.Base = "missing" })
	check(ui.Hex("#102030"))
	changeTheme(a, func(e *themeedit.State) { e.Preview = false })
	keep(saved.ID, colored("#aBCdEf"))
	check(ui.Hex("#abcdef"))
	keep(saved.ID, func(d *themeedit.Definition) { delete(d.Colors, key) })
	check(fallback)
	keep(saved.ID, func(d *themeedit.Definition) { d.ID = "custom:other" })
	check(fallback)
	a.prefs.Theme = "system"
	check(fallback)
}

func TestThemeWidgetColorOnlyForMatchingPalette(t *testing.T) {
	for _, choice := range colors.Builtin {
		a := &App{prefs: defaults()}
		a.prefs.Theme = choice.ID
		a.refreshTheme()
		ui.NewTester(func(c *ui.Context) {
			c.SetTheme(a.colors.Theme())
			actual, plain := a.paint(c), colors.Palette{}.In(c.Theme())
			if actual.Icon("branch") != plain.Icon("branch") || actual.Widget("input.border") != plain.Widget("input.border") || actual.Decorated("input.border") != plain.Decorated("input.border") {
				t.Fatal("built-in value projection changed when attaching its Core owner", choice.ID)
			}
		}, 420, 280)
	}

	a := paletteObservationApp("custom")
	a.prefs.CustomThemes[a.prefs.Theme].Colors["widget.icon"] = "#102030"
	a.refreshTheme()
	var decorated bool
	var role ui.Color
	active := true
	tt := ui.NewTester(func(c *ui.Context) {
		theme := *a.colors.Theme()
		if !active {
			theme.TextMuted = ui.Hex("#aa2233")
		}
		c.SetTheme(&theme)
		decorated = a.paint(c).Decorated("icon")
		role = a.paint(c).Widget("icon")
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
				a.colors.Own("region.sidebar", ui.Color{})
			}
		})
		b.Run(mode+"/palette", func(b *testing.B) {
			a := paletteObservationApp(mode)
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(a.colors.Theme())
				for name := range appIcons {
					a.paint(c).Icon(name)
					if a.paint(c).Decorated("icon") {
						a.paint(c).Widget("icon")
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
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.renderSidebar(c, s) }, 320, 640)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Frame()
			}
		})
	}
}
