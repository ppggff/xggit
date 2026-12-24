package app

import (
	"fmt"
	"maps"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

type sshConnectionSummary struct {
	Endpoint string `json:"endpoint"`
	Key      string `json:"key"`
	Exists   bool   `json:"exists"`
}

var sshConnectionFact = cmdkernel.NewFact[sshConnectionSummary](10, "sshConnection")

// An SSH open owns the endpoint it actually discovered. Preference persistence
// and optional dismissal are consequences of that execution, never UI roots.
type sshOpenCompletion struct {
	requestedLocation, location, repository string
	cfg                                     gitread.SSHConfig
	dialog                                  bool
	dialogSession, generation               uint64
	owner                                   *session
	page                                    *page
	guard                                   cmdkernel.Guard
	saving, persisted, closed               bool
	through                                 int
}

func cleanSSHConnection(cfg gitread.SSHConfig) gitread.SSHConfig {
	return gitread.SSHConfig{Host: cfg.Host, User: cfg.User, Port: cfg.Port, Git: cfg.Git, Python: cfg.Python, Adapter: cfg.Adapter}
}
func (a *App) prepareSSHOpenCompletion(e *cmdexec.Execution, location string, cfg gitread.SSHConfig, dialog bool, dialogSession uint64) *sshOpenCompletion {
	if cfg.Host == "" {
		return nil
	}
	v := &sshOpenCompletion{requestedLocation: location, cfg: cleanSSHConnection(cfg), dialog: dialog, dialogSession: dialogSession}
	lifecycleOf(e).sshOpen = v
	prior := e.Kernel.OnTerminal
	e.Kernel.OnTerminal = func() {
		if prior != nil {
			prior()
		}
		v.owner = nil
		v.page = nil
		if lifecycleOf(e) != nil {
			lifecycleOf(e).sshOpen = nil
		}
	}
	return v
}
func sshConnectionValue(values map[string]gitread.SSHConfig, id string) sshConnectionSummary {
	cfg, exists := values[id]
	key := ""
	if exists {
		key = cmdkernel.Key(cleanSSHConnection(cfg))
	}
	return sshConnectionSummary{Endpoint: id, Key: key, Exists: exists}
}
func (a *App) coordinateSSHOpenCompletion(e *cmdexec.Execution) {
	if lifecycleOf(e) == nil || lifecycleOf(e).sshOpen == nil || e.Kernel.Result.Error != nil {
		return
	}
	v := lifecycleOf(e).sshOpen
	if v.saving || v.repository == "" || a.openJob.Seq != v.generation || a.openJob.Location != v.requestedLocation {
		return
	}
	for v.through < len(e.Kernel.Result.Receipts) {
		receipt := e.Kernel.Result.Receipts[v.through]
		v.through++
		for _, effect := range receipt.Effects {
			if v.owner != nil || lifecycleFact.In(effect.After) == nil || lifecycleFact.In(effect.After).Repository != v.repository || lifecycleFact.In(effect.After).Location != v.location || effect.Kind != "repository.installed" && effect.Kind != "repository.activated" && effect.Kind != "repository.worktree.applied" {
				continue
			}
			for _, s := range a.sessions.All() {
				if s.repo != nil && s.repo.Identity() == v.repository && s.repo.Location() == v.location {
					for _, p := range s.pages.All() {
						if p.id == lifecycleFact.In(effect.After).PageID {
							v.owner, v.page = s, p
							v.guard = a.historyOwnerGuard(s, p)
							break
						}
					}
				}
			}
		}
	}
	if v.owner == nil || v.page == nil || !v.guard.Matches(a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: v.page})) {
		return
	}
	if !v.persisted {
		v.saving = true
		before := sshConnectionValue(a.prefs.SSHProfiles, v.cfg.ID())
		candidate := a.prefs
		candidate.SSHProfiles = maps.Clone(a.prefs.SSHProfiles)
		if candidate.SSHProfiles == nil {
			candidate.SSHProfiles = map[string]gitread.SSHConfig{}
		}
		candidate.SSHProfiles[v.cfg.ID()] = v.cfg
		after := sshConnectionValue(candidate.SSHProfiles, v.cfg.ID())
		if before != after {
			if err := a.persistPrefs(candidate); err != nil {
				v.saving = false
				e.Fail("settings_save_failed", fmt.Sprintf("保存 SSH 连接失败：%v", err))
				return
			}
			if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "ssh.connection.saved", Before: cmdkernel.Target{Facts: cmdkernel.Facts{sshConnectionFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{sshConnectionFact.Of(&after)}}}}, func() cmdkernel.StateToken { a.prefs = candidate; return a.uiStateToken() }); err != nil {
				v.saving = false
				e.Fail("publication_failed", err.Error())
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
