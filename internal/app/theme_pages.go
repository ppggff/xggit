package app

// Cross-feature coordination. Connect the theme editor to stored definitions, translations,
// file dialogs and repainting.

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/colors"
	"xggit/internal/feature/theme"
	"xggit/internal/themeedit"
)

// themeHost serves the editor of the user's own themes.
type themeHost struct{ featureHost }

func (a *App) themeHost() theme.Host { return themeHost{featureHost{a}} }

func (h themeHost) Themes() *theme.Engine                 { return &h.a.themes }
func (h themeHost) Settings() theme.Settings              { return themeSettings{h.a} }
func (h themeHost) Files() theme.Files                    { return themeFiles{h.a} }
func (h themeHost) Translate(language, key string) string { return localize(language, key) }
func (h themeHost) Repaint()                              { h.a.refreshTheme() }

// Reading is what the window shows, unless the state has moved it since.
func (h themeHost) Reading(value theme.Reading) theme.Reading {
	if scene, reading, ok := h.a.themeUI.Reading(); ok && scene == h.a.themeReadingScene && reading.Version == value.Version {
		return reading
	}
	return value
}

type themeSettings struct{ a *App }

func (s themeSettings) Applied() string                      { return s.a.prefs.Theme }
func (s themeSettings) Own() map[string]themeedit.Definition { return s.a.prefs.CustomThemes }
func (s themeSettings) System() string                       { return colors.System(s.a.systemDark) }
func (s themeSettings) Key() string                          { return cmdkernel.Key(s.a.prefs) }
func (s themeSettings) Verifying() bool                      { return s.a.connections.VerifiesSettings() }

func (s themeSettings) Save(chosen string, own map[string]themeedit.Definition) (func(), error) {
	stored := s.a.prefs
	stored.Theme, stored.CustomThemes = chosen, own
	if err := s.a.persistPrefs(stored); err != nil {
		return nil, err
	}
	return func() { s.a.installPreferences(stored) }, nil
}

func (s themeSettings) Form() theme.Form {
	v := s.a.settings.State
	return theme.Form{Open: v.Open(), Session: v.Session(), Theme: v.Form().Theme}
}

func (s themeSettings) FormKey(chosen string) string {
	return s.a.settings.State.WithTheme(chosen).Key(s.a.tr)
}

func (s themeSettings) Show(form theme.Form) {
	s.a.installThemeChoice(form.Open, form.Session, form.Theme)
}

type themeFiles struct{ a *App }

func (f themeFiles) Slot() *cmdexec.Slot { return f.a.chooserSlot() }
func (f themeFiles) Exporting() bool     { return f.a.exports.Slot().Busy }
func (f themeFiles) Windowed() bool      { return f.a.win != nil || f.a.uiPost != nil }

func (f themeFiles) Choose() func() (string, error) {
	options := mygo.OpenDialogOptions{Parent: f.a.win, Title: f.a.tr("导入主题"), Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}}
	open := mygo.Dialog.Open
	if f.a.themeOpen != nil {
		open = f.a.themeOpen
	}
	return func() (string, error) {
		paths, err := open(options)
		if err != nil || len(paths) == 0 {
			return "", err
		}
		return paths[0], nil
	}
}

func (a *App) themeList(locale string) []theme.Listed {
	return theme.List(themeSettings{a}, func(key string) string { return localize(locale, key) })
}

// refreshTheme makes the palette in use again, after what it depends on has
// changed: the chosen theme, the draft that is previewed, or the appearance of
// the system.
func (a *App) refreshTheme() {
	a.colors = a.themes.State.Palette(themeSettings{a})
	if a.win != nil {
		_ = a.win.SetBackgroundColor(a.windowBackground())
	}
}

// windowBackground is what the window shows before its first frame.
func (a *App) windowBackground() string {
	return colors.Hex(a.colors.Region(a.colors.Theme(), "toolbar"))
}

// paint is the palette for what is drawn here.
func (a *App) paint(c *ui.Context) colors.Palette { return a.colors.In(c.Theme()) }
