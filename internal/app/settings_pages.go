package app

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
	return func() { s.a.prefs = stored }, nil
}

type settingsGit struct{ a *App }

func (g settingsGit) Verifying() bool { return g.a.connections.VerifiesSettings() }
func (g settingsGit) Forget()         { g.a.connections.ForgetProgram() }
