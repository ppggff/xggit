package app

import "xggit/internal/cmdexec"

import "time"

// Command-result display observes one admitted execution. It neither executes
// a user intent nor owns a task, and cannot replace a later panel or result.
type commandPanelObservation struct {
	run, request string
	session      uint64
	result       cmdexec.Result
}

func (a *App) maintainCommandPanelResult(now time.Time) {
	p := &a.commands.panel
	if a.closing || !p.open || p.result.Status != "accepted" || p.result.RequestID == "" || now.Sub(p.lastPoll) <= time.Second {
		return
	}
	observation := commandPanelObservation{run: a.commandRun(), session: p.panelSession, request: p.result.RequestID}
	p.lastPoll = now
	result, ok := a.UICommandResult(observation.request)
	if !ok {
		return
	}
	observation.result = result
	a.publishCommandPanelObservation(observation)
}

func (a *App) publishCommandPanelObservation(v commandPanelObservation) bool {
	p := &a.commands.panel
	if a.closing || !p.open || v.request == "" || a.commandRun() != v.run || p.panelSession != v.session || p.result.RequestID != v.request || p.result.Status != "accepted" || v.result.RequestID != v.request {
		return false
	}
	a.setCommandPanelResult(v.result)
	return true
}
