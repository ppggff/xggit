package app

// Cross-feature coordination. Bind settings to preference storage, theme and Git services and
// the current reading.

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/settings"
	"xggit/internal/preferences"
)

// settingsHost serves the settings window and the commands that save a setting
// at once.
type settingsHost struct{ featureHost }

func (a *App) settingsHost() settings.Host { return settingsHost{featureHost{a}} }

func (h settingsHost) Settings() *settings.Engine { return &h.a.settings }
func (h settingsHost) Store() settings.Store      { return settingsStore{h.a} }
func (h settingsHost) Git() settings.Git          { return settingsGit{h.a} }

func (h settingsHost) Themes() []string {
	ids := []string{}
	for _, theme := range h.a.themeList(h.a.prefs.Language) {
		ids = append(ids, theme.ID)
	}
	return ids
}

// Reading is what the window shows, unless the state has moved it since.
func (h settingsHost) Reading(value settings.Reading) settings.Reading {
	if scene, reading, ok := h.a.settingsUI.Reading(); ok && scene == h.a.settingsReadingScene && reading.Version == value.Version {
		value.X, value.Y = reading.X, reading.Y
	}
	return value
}

type settingsStore struct{ a *App }

func (s settingsStore) Values() preferences.Values { return s.a.prefs.Values }
func (s settingsStore) Key() string                { return cmdkernel.Key(s.a.prefs) }

func (s settingsStore) Save(values preferences.Values) (func(), error) {
	stored := s.a.prefs
	stored.Values = values
	if err := s.a.persistPrefs(stored); err != nil {
		return nil, err
	}
	return func() { s.a.installPreferences(stored) }, nil
}

type settingsGit struct{ a *App }

func (g settingsGit) Verifying() bool { return g.a.connections.VerifiesSettings() }
func (g settingsGit) Forget()         { g.a.connections.ForgetProgram() }

func (a *App) rebaseSettingsSpacing(before, spacing int) {
	a.settings.State = a.settings.State.Rebased(before, spacing, a.tr)
}

func (a *App) installThemeChoice(open bool, session uint64, id string) {
	a.settings.State = a.settings.State.WithWindow(open, session).WithTheme(id)
}

func (a *App) showSettingsWindow(values *preferences.Values, session uint64) {
	if values != nil {
		a.settings.State = a.settings.State.Filled(*values, a.tr)
	}
	a.settings.State = a.settings.State.WithWindow(true, session)
}

func (a *App) dismissSettingsWindow(session uint64) {
	a.settings.State = a.settings.State.WithWindow(false, session)
}
