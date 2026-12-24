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
func (s connectionSettings) Key() string                           { return cmdkernel.Key(settingsDraftFor(s.a.prefs)) }
func (s connectionSettings) Servers() map[string]gitread.SSHConfig { return s.a.prefs.SSHProfiles }

func (s connectionSettings) Form() connections.SettingsForm {
	a := s.a
	return connections.SettingsForm{Open: a.settings, Session: a.settingsSession, Key: a.settingsDraftKey(a.settingsDraft, a.numberDrafts), Git: a.settingsDraft.GitExecutable}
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
	return connections.Written{Key: cmdkernel.Key(settingsDraftFor(candidate)), Install: func() { s.a.prefs = candidate }}, nil
}

// resolveSettingsApply saves what the settings window shows and closes it. The
// connections first verify the Git program if it is another one.
func (a *App) resolveSettingsApply(h connections.Host) (feature.Intent[connections.Host], error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if _, ok := parseAutoLimit(a.settingsDraft.autoLimitText, a.prefs.Language); !ok {
		return nil, fmt.Errorf("提交上限格式无效")
	}
	if !a.settingsDraft.avatars().DirectoryValid() {
		return nil, fmt.Errorf("请填写头像文件夹的绝对路径")
	}
	for _, number := range a.numberDrafts {
		if number != nil && number.Initialized && !number.Valid {
			return nil, fmt.Errorf("请完成数字输入，并保持在允许范围内")
		}
	}
	draft := cloneReadingPrefs(a.settingsDraft)
	return connections.ApplySettings(h, connections.Change{Kind: "settings.applied", Closes: true, Save: func(executable string) (connections.Written, error) {
		candidate := readingSettings(a.prefs, draft)
		candidate.GitExecutable = executable
		written, err := connectionSettings{a}.write(candidate)
		install := written.Install
		written.Install = func() {
			for _, s := range a.sessions.All() {
				a.initializeSessionReadingOptions(s)
			}
			install()
			a.settings = false
			a.settingsSession++
		}
		written.Settled = a.syncReadingSettings
		return written, err
	}})
}
