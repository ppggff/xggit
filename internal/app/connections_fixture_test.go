package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
)

func gitTask(a *App) *cmdexec.Slot { task, _ := a.connections.Slots(); return task }
func sshTask(a *App) *cmdexec.Slot { _, task := a.connections.Slots(); return task }

func gitProgram(a *App) connections.ProgramState { return a.connections.Program(a.prefs.GitExecutable) }

func sshForm(a *App) connections.Form { return a.connections.State.Form() }

// editSSH types into the SSH window, or shows and hides it without a command.
func editSSH(a *App, edit func(*connections.Form)) {
	form := sshForm(a)
	edit(&form)
	a.connections.State = a.connections.State.WithForm(form)
}

func showSSH(a *App, open bool) { editSSH(a, func(f *connections.Form) { f.Open = open }) }

// testedServer is what the last tried SSH server has answered.
func testedServer(a *App) *gitread.Capabilities {
	_, info := a.connections.State.Tested()
	return info
}

// catalogView draws the management of the catalog without the window around it.
func (a *App) catalogView(c *ui.Context) {
	if !a.catalog.panel.Open {
		return
	}
	frame := a.catalogFrame(c)
	report := a.connectionComponent().Catalog(c, frame.model)
	a.catalog.readingScene = frame.model.Values().Scene
	if err := a.consumeConnectionReport(frame, report); err != nil {
		a.error = err.Error()
	}
}

// holdProbe starts a test of an SSH server whose result waits in the queue.
func holdProbe(t *testing.T, a *App) {
	t.Helper()
	if r := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.probe", `{"host":"host-a"}`)); r.Status != "accepted" || !sshTask(a).Busy {
		t.Fatal("the test of the server has not started", r.Status, r.Error)
	}
}
