package app

// Cross-feature coordination. Expose the destination of the active location alongside page
// task state.

import (
	"xggit/internal/feature/history"
)

type UILocationRequest = history.LocationState

func (a *App) locationRequestState(s *session) *UILocationRequest {
	for i := a.commands.Len() - 1; i >= 0; i-- {
		e := a.commands.Execution(a.commands.RequestID(i))
		if e == nil || locateOf(e) == nil || locateOf(e).owner != s || !e.Kernel.Running() {
			continue
		}
		v := locateOf(e)
		state := history.LocationState{RequestID: e.Result.RequestID, Reference: v.reference, Commit: v.oid, SourcePageID: v.source.ID(), DestinationPageID: v.history.ID()}
		if chosen := selectionOf(e); chosen != nil && len(chosen.chosen) > 0 {
			p := chosen.page
			return state.Observed(chosen.chosen, p.ID(), p.detail.Next().Selected || p.detailJob.Busy || p.fileJob.Busy)
		}
		return state.Observed(nil, "", false)
	}
	return nil
}
