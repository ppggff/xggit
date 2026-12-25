package app

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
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
	return connections.Written{Key: cmdkernel.Key(candidate.Form()), Install: func() { s.a.prefs = candidate }}, nil
}

// resolveSettingsApply saves what the settings window shows and closes it. The
// connections first verify the Git program if it is another one.
func (a *App) resolveSettingsApply(h connections.Host) (feature.Intent[connections.Host], error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	form, err := a.settings.Ready(a.settingsHost())
	if err != nil {
		return nil, err
	}
	return connections.ApplySettings(h, connections.Change{Kind: "settings.applied", Closes: true, Save: func(executable string) (connections.Written, error) {
		candidate := a.prefs
		candidate.Values = candidate.With(form)
		candidate.GitExecutable = executable
		written, err := connectionSettings{a}.write(candidate)
		install := written.Install
		written.Install = func() {
			for _, s := range a.sessions.All() {
				a.initializeSessionReadingOptions(s)
			}
			install()
			a.settings.State = a.settings.State.WithWindow(false, a.settings.State.Session()+1)
		}
		written.Settled = a.syncReadingSettings
		return written, err
	}})
}
