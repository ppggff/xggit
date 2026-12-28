package app

// Cross-feature coordination. Poll the original execution without executing it again or
// replacing a newer result.

import (
	"time"
	"xggit/internal/feature/palette"
)

// Command-result display observes one admitted execution. It neither executes
// a user intent nor owns a task, and cannot replace a later panel or result.
type commandPanelObservation = palette.ResultObservation

func (a *App) maintainCommandPanelResult(now time.Time) {
	p := &a.commandPanel
	observation, due := palette.PollResult(p.State, a.closing, p.result.Status, p.result.RequestID, p.lastPoll, now, a.commandRun)
	if !due {
		return
	}
	p.lastPoll = now
	result, ok := a.UICommandResult(observation.Request)
	if !ok {
		return
	}
	observation.Result = result
	a.publishCommandPanelObservation(observation)
}

func (a *App) publishCommandPanelObservation(v commandPanelObservation) bool {
	p := &a.commandPanel
	if !v.Current(p.State, a.closing, p.result.Status, p.result.RequestID, a.commandRun) {
		return false
	}
	a.setCommandPanelResult(v.Result)
	return true
}
