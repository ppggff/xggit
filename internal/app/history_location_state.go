package app

// Cross-feature coordination. Expose the destination of the active location alongside page
// task state.

type UILocationRequest struct {
	RequestID         string `json:"requestId"`
	Reference         string `json:"reference,omitempty"`
	Commit            string `json:"commit,omitempty"`
	SourcePageID      string `json:"sourcePageId"`
	DestinationPageID string `json:"destinationPageId"`
	Phase             string `json:"phase"`
}

func (a *App) locationRequestState(s *session) *UILocationRequest {
	for i := a.commands.Len() - 1; i >= 0; i-- {
		e := a.commands.Execution(a.commands.RequestID(i))
		if e == nil || locateOf(e) == nil || locateOf(e).owner != s || !e.Kernel.Running() {
			continue
		}
		v := locateOf(e)
		state := &UILocationRequest{RequestID: e.Result.RequestID, Reference: v.reference, Commit: v.oid, SourcePageID: v.source.ID(), DestinationPageID: v.history.ID(), Phase: "locating"}
		if selectionOf(e) != nil && len(selectionOf(e).chosen) > 0 {
			state.DestinationPageID = selectionOf(e).page.ID()
			state.Commit = selectionOf(e).chosen[0].OID
			state.Phase = "reading"
			if !selectionOf(e).page.detail.Next().Selected && !selectionOf(e).page.detailJob.Busy && !selectionOf(e).page.fileJob.Busy {
				state.Phase = "ready"
			}
		}
		return state
	}
	return nil
}
