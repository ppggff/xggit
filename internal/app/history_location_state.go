package app

type UILocationRequest struct {
	RequestID         string `json:"requestId"`
	Reference         string `json:"reference,omitempty"`
	Commit            string `json:"commit,omitempty"`
	SourcePageID      string `json:"sourcePageId"`
	DestinationPageID string `json:"destinationPageId"`
	Phase             string `json:"phase"`
}

func (a *App) locationRequestState(s *session) *UILocationRequest {
	for i := len(a.commands.order) - 1; i >= 0; i-- {
		e := a.commands.executions[a.commands.order[i]]
		if e == nil || e.locate == nil || e.locate.owner != s || !e.kernel.running() {
			continue
		}
		v := e.locate
		state := &UILocationRequest{RequestID: e.result.RequestID, Reference: v.reference, Commit: v.oid, SourcePageID: v.source.id, DestinationPageID: v.history.id, Phase: "locating"}
		if e.selection != nil && len(e.selection.chosen) > 0 {
			state.DestinationPageID = e.selection.page.id
			state.Commit = e.selection.chosen[0].OID
			state.Phase = "reading"
			if !e.selection.page.detail.next.selected && !e.selection.page.detailJob.busy && !e.selection.page.fileJob.busy {
				state.Phase = "ready"
			}
		}
		return state
	}
	return nil
}
