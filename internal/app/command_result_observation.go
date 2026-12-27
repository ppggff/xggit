package app

// Cross-feature coordination. Poll the original execution without executing it again or
// replacing a newer result.

import (
	"time"
	"xggit/internal/cmdexec"
)

// Command-result display observes one admitted execution. It neither executes
// a user intent nor owns a task, and cannot replace a later panel or result.
type commandPanelObservation struct {
	run, request string
	session      uint64
	result       cmdexec.Result
}

func (a *App) maintainCommandPanelResult(now time.Time) {
	p := &a.commandPanel
	if a.closing || !p.Open() || p.result.Status != "accepted" || p.result.RequestID == "" || now.Sub(p.lastPoll) <= time.Second {
		return
	}
	observation := commandPanelObservation{run: a.commandRun(), session: p.Session(), request: p.result.RequestID}
	p.lastPoll = now
	result, ok := a.UICommandResult(observation.request)
	if !ok {
		return
	}
	observation.result = result
	a.publishCommandPanelObservation(observation)
}

func (a *App) publishCommandPanelObservation(v commandPanelObservation) bool {
	p := &a.commandPanel
	if a.closing || !p.Open() || v.request == "" || a.commandRun() != v.run || p.Session() != v.session || p.result.RequestID != v.request || p.result.Status != "accepted" || v.result.RequestID != v.request {
		return false
	}
	a.setCommandPanelResult(v.result)
	return true
}
