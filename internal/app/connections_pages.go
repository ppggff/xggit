package app

// Cross-feature coordination. Connect connection checks to saved profiles, Git bindings and
// SSH page opening.

import (
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"

	"xggit/internal/feature"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
)

// connectionsHost serves what decides how Git is reached.
type connectionsHost struct{ featureHost }

func (a *App) connectionsHost() connections.Host { return connectionsHost{featureHost{a}} }

func (h connectionsHost) Connections() *connections.Engine { return &h.a.connections }
func (h connectionsHost) Settings() connections.Settings   { return connectionSettings{h.a} }
func (h connectionsHost) Catalog() connections.Catalog     { return sharedProfiles{h.a} }
func (h connectionsHost) Windowed() bool                   { return h.a.win != nil || h.a.uiPost != nil }
func (h connectionsHost) Browser() func(string) error      { return h.a.openExternal }
func (h connectionsHost) Bind(executor gitread.Executor) (*gitread.Binding, error) {
	return h.a.bindingForTask(executor)
}

// gitExecutor is the configured program, for sources that name none.
func (a *App) gitExecutor() gitread.Executor {
	return a.connections.State.Executor(a.prefs.GitExecutable)
}

// sshOpening is a command that opens a repository on an SSH server. The server
// it has reached is saved, and the window it came from closes, once the page
// that it opened can be read. Both belong to that command.
type sshOpening struct {
	requested, location, repository string // the location asked for, and what was found
	config                          gitread.SSHConfig
	fromWindow                      bool
	session, generation             uint64 // of the window and of the opening task
	owner                           *session
	page                            *page
	guard                           cmdkernel.Guard
	saving, saved, closed           bool
	through                         int // receipts that have been read
}

func (a *App) beginSSHOpening(e *cmdexec.Execution, location string, cfg gitread.SSHConfig, fromWindow bool, session uint64) *sshOpening {
	if cfg.Host == "" {
		return nil
	}
	v := &sshOpening{requested: location, config: connections.Plain(cfg), fromWindow: fromWindow, session: session}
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

func (a *App) coordinateSSHOpening(e *cmdexec.Execution) {
	if lifecycleOf(e) == nil || lifecycleOf(e).sshOpen == nil || e.Kernel.Result.Error != nil {
		return
	}
	v := lifecycleOf(e).sshOpen
	if v.saving || v.repository == "" || a.openJob.Seq != v.generation || a.openJob.Location != v.requested {
		return
	}
	for v.through < len(e.Kernel.Result.Receipts) {
		receipt := e.Kernel.Result.Receipts[v.through]
		v.through++
		for _, effect := range receipt.Effects {
			if v.owner == nil {
				a.findSSHPage(v, effect)
			}
		}
	}
	if v.owner == nil || v.page == nil || !v.guard.Matches(a.liveHistoryGuard(v.owner, v.page)) {
		return
	}
	if !v.saved {
		v.saving = true
		ok := a.rememberSSHServer(e, v.config)
		v.saving = false
		if !ok {
			return
		}
		v.saved = true
	}
	if v.closed || !v.fromWindow || !panelNavigationReady(v.page) {
		return
	}
	v.closed = true
	if s := a.connections.State; s.Open() && s.Session() == v.session {
		a.coordinatePanelClose(e, "ssh")
	}
}

func (a *App) findSSHPage(v *sshOpening, effect cmdkernel.Effect) {
	fact := feature.LifecycleFact.In(effect.After)
	if fact == nil || fact.Repository != v.repository || fact.Location != v.location || !slices.Contains([]string{"repository.installed", "repository.activated", "repository.worktree.applied"}, effect.Kind) {
		return
	}
	for _, s := range a.sessions.All() {
		if s.repo == nil || s.repo.Identity() != v.repository || s.repo.Location() != v.location {
			continue
		}
		for _, p := range s.pages.All() {
			if p.ID() == fact.PageID {
				v.owner, v.page = s, p
				v.guard = a.historyOwnerGuard(s, p)
				break
			}
		}
	}
}

func (a *App) rememberSSHServer(e *cmdexec.Execution, cfg gitread.SSHConfig) bool {
	effects, install, err := connections.Remember(a.connectionsHost(), cfg)
	if err != nil {
		e.Fail("settings_save_failed", fmt.Sprintf("保存 SSH 连接失败：%v", err))
		return false
	}
	if len(effects) == 0 {
		return true
	}
	if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
		install()
		return a.uiStateToken()
	}); err != nil {
		e.Fail("publication_failed", err.Error())
		return false
	}
	return true
}

// stopSSHWindow ends what the SSH window has started. Once the repository has
// been found, the first reading of its page belongs to the same command. A
// command that closes the window itself, because it is done, goes on.
func (a *App) stopSSHWindow() {
	for _, e := range a.commands.All() {
		if lifecycleOf(e) == nil || lifecycleOf(e).sshOpen == nil {
			continue
		}
		v := lifecycleOf(e).sshOpen
		if !v.fromWindow || v.closed || v.session != a.connections.State.Session() {
			continue
		}
		e.Kernel.Cancel("panel_closed", "SSH 对话框已关闭")
		for _, ref := range a.commandJobRefs() {
			if ref.job.Busy && ref.job.Command != nil && ref.job.Command.Execution == e {
				ref.job.Stop()
			}
		}
	}
	if a.openJob.Busy && a.openJob.Seq == a.connections.State.Opening() {
		a.stopRepositoryOpen()
	}
	a.connections.StopWindow()
}

// sshWindowGone reports whether the result of an opening has lost the window it
// was for, and marks its task as canceled then.
func (a *App) sshWindowGone(fromWindow bool, session uint64) bool {
	if s := a.connections.State; !fromWindow || s.Open() && s.Session() == session {
		return false
	}
	a.settleRepositoryOpen("canceled", false, "")
	if task := a.commands.activeTask; task != nil {
		task.Override = "canceled"
	}
	return true
}

func (a *App) setSSHForm(next connections.Form) {
	a.connections.State = a.connections.State.WithForm(next)
}

func (a *App) noteSSHOpening() {
	a.connections.State = a.connections.State.WithOpening(a.openJob.Seq)
}

func (a *App) setSSHWindow(form connections.Form, session uint64) {
	a.connections.State = a.connections.State.WithWindow(form, session)
}
