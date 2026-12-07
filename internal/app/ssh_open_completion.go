package app

import (
	"fmt"
	"maps"
	"xggit/internal/gitread"
)

// An SSH open owns the endpoint it actually discovered. Preference persistence
// and optional dismissal are consequences of that execution, never UI roots.
type sshOpenCompletion struct {
	requestedLocation, location, repository string
	cfg                                     gitread.SSHConfig
	dialog                                  bool
	dialogSession, generation               uint64
	owner                                   *session
	page                                    *page
	guard                                   commandKernelGuard
	saving, persisted, closed               bool
	through                                 int
}
type commandKernelSSHConnection struct {
	Endpoint string `json:"endpoint"`
	Key      string `json:"key"`
	Exists   bool   `json:"exists"`
}

func cleanSSHConnection(cfg gitread.SSHConfig) gitread.SSHConfig {
	return gitread.SSHConfig{Host: cfg.Host, User: cfg.User, Port: cfg.Port, Git: cfg.Git, Python: cfg.Python, Adapter: cfg.Adapter}
}
func (a *App) prepareSSHOpenCompletion(e *uiCommandExecution, location string, cfg gitread.SSHConfig, dialog bool, dialogSession uint64) *sshOpenCompletion {
	if cfg.Host == "" {
		return nil
	}
	v := &sshOpenCompletion{requestedLocation: location, cfg: cleanSSHConnection(cfg), dialog: dialog, dialogSession: dialogSession}
	e.lifecycle.sshOpen = v
	prior := e.kernel.onTerminal
	e.kernel.onTerminal = func() {
		if prior != nil {
			prior()
		}
		v.owner = nil
		v.page = nil
		if e.lifecycle != nil {
			e.lifecycle.sshOpen = nil
		}
	}
	return v
}
func sshConnectionFact(values map[string]gitread.SSHConfig, id string) commandKernelSSHConnection {
	cfg, exists := values[id]
	key := ""
	if exists {
		key = preferenceKey(cleanSSHConnection(cfg))
	}
	return commandKernelSSHConnection{Endpoint: id, Key: key, Exists: exists}
}
func (a *App) coordinateSSHOpenCompletion(e *uiCommandExecution) {
	if e.lifecycle == nil || e.lifecycle.sshOpen == nil || e.kernel.result.Error != nil {
		return
	}
	v := e.lifecycle.sshOpen
	if v.saving || v.repository == "" || a.openJob.seq != v.generation || a.openJob.location != v.requestedLocation {
		return
	}
	for v.through < len(e.kernel.result.Receipts) {
		receipt := e.kernel.result.Receipts[v.through]
		v.through++
		for _, effect := range receipt.Effects {
			if v.owner != nil || effect.After.Lifecycle == nil || effect.After.Lifecycle.Repository != v.repository || effect.After.Lifecycle.Location != v.location || effect.Kind != "repository.installed" && effect.Kind != "repository.activated" && effect.Kind != "repository.worktree.applied" {
				continue
			}
			for _, s := range a.sessions.All() {
				if s.repo != nil && s.repo.Identity() == v.repository && s.repo.Location() == v.location {
					for _, p := range s.pages.All() {
						if p.id == effect.After.Lifecycle.PageID {
							v.owner, v.page = s, p
							v.guard = a.historyOwnerGuard(s, p)
							break
						}
					}
				}
			}
		}
	}
	if v.owner == nil || v.page == nil || !v.guard.matches(a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: v.page})) {
		return
	}
	if !v.persisted {
		v.saving = true
		before := sshConnectionFact(a.prefs.SSHProfiles, v.cfg.ID())
		candidate := a.prefs
		candidate.SSHProfiles = maps.Clone(a.prefs.SSHProfiles)
		if candidate.SSHProfiles == nil {
			candidate.SSHProfiles = map[string]gitread.SSHConfig{}
		}
		candidate.SSHProfiles[v.cfg.ID()] = v.cfg
		after := sshConnectionFact(candidate.SSHProfiles, v.cfg.ID())
		if before != after {
			if err := a.persistPrefs(candidate); err != nil {
				v.saving = false
				e.fail("settings_save_failed", fmt.Sprintf("保存 SSH 连接失败：%v", err))
				return
			}
			if err := e.kernel.commitGuard(commandKernelGuard{}, commandKernelGuard{}, []commandKernelEffect{{Kind: "ssh.connection.saved", Before: commandKernelTarget{SSHConnection: &before}, After: commandKernelTarget{SSHConnection: &after}}}, func() UIStateToken { a.prefs = candidate; return a.uiStateToken() }); err != nil {
				v.saving = false
				e.fail("publication_failed", err.Error())
				return
			}
		}
		v.persisted = true
		v.saving = false
	}
	if v.closed || !v.dialog || !panelNavigationReady(v.page) {
		return
	}
	v.closed = true
	if a.ssh.Open && a.sshDialogSession == v.dialogSession {
		a.coordinatePanelClose(e, "ssh")
	}
}
