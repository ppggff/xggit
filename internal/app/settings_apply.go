package app

// Cross-feature coordination. Save connection settings and carry a pending Git choice through
// verification.

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
)

// connectionSettings gives the connections the settings they depend on.
type connectionSettings struct{ a *App }

func (s connectionSettings) Git() string                           { return s.a.prefs.GitExecutable }
func (s connectionSettings) Key() string                           { return cmdkernel.Key(s.a.prefs.Form()) }
func (s connectionSettings) Servers() map[string]gitread.SSHConfig { return s.a.prefs.SSHProfiles }

func (s connectionSettings) Form() connections.SettingsForm {
	a := s.a
	v := a.settings.State
	return connections.SettingsForm{Open: v.Open(), Session: v.Session(), Key: v.Key(a.tr), Git: v.Form().GitExecutable}
}

func (s connectionSettings) SaveGit(executable string) (connections.Written, error) {
	candidate := s.a.prefs
	candidate.GitExecutable = executable
	return s.write(candidate)
}

func (s connectionSettings) SaveServers(servers map[string]gitread.SSHConfig) (func(), error) {
	candidate := s.a.prefs
	candidate.SSHProfiles = servers
	written, err := s.write(candidate)
	return written.Install, err
}

func (s connectionSettings) write(candidate prefs) (connections.Written, error) {
	if err := s.a.persistPrefs(candidate); err != nil {
		return connections.Written{}, err
	}
	return connections.Written{Key: cmdkernel.Key(candidate.Form()), Install: func() { s.a.installPreferences(candidate) }}, nil
}

// Pending captures the same settings that the user submitted. The connection
// feature decides whether the candidate Git executable still needs a probe.
func (s connectionSettings) Pending() (connections.Change, error) {
	a := s.a
	form, err := a.settings.Ready(a.settingsHost())
	if err != nil {
		return connections.Change{}, err
	}
	return connections.Change{Kind: "settings.applied", Closes: true, Save: func(executable string) (connections.Written, error) {
		candidate := a.prefs
		candidate.Values = candidate.With(form)
		candidate.GitExecutable = executable
		written, err := connectionSettings{a}.write(candidate)
		install, closed := written.Install, s.Form().Closed()
		written.Install = func() {
			for _, s := range a.sessions.All() {
				a.initializeSessionReadingOptions(s)
			}
			install()
			a.settings.State = a.settings.State.WithWindow(closed.Open, closed.Session)
		}
		written.Settled = a.syncReadingSettings
		return written, err
	}}, nil
}
