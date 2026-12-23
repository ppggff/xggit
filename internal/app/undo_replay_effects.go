package app

// Scalar association and actual stack transition only; the inverse remains in
// savedUndo and is never reconstructed from this public target.
type commandKernelUndo struct {
	EntryID    string                `json:"entryId"`
	Kind       string                `json:"kind"`
	Repository string                `json:"repository"`
	Position   string                `json:"position"`
	Past       int                   `json:"pastCount"`
	Future     int                   `json:"futureCount"`
	PayloadKey string                `json:"payloadKey"`
	StateKey   string                `json:"stateKey"`
	Origin     *undoReceiptReference `json:"origin,omitempty"`
}

func (v commandKernelUndo) clone() commandKernelUndo {
	v.Origin = cloneUndoReference(v.Origin)
	return v
}
func undoReplayCommand(id string) bool { return id == "history.undo" || id == "history.redo" }
func (a *App) undoBusinessTarget(s *session, c undoCommand) commandKernelTarget {
	v := commandKernelTarget{Undo: &commandKernelUndo{Kind: c.kind, Repository: s.repo.Identity(), PayloadKey: undoPayloadKey(c)}}
	switch c.kind {
	case "favorite":
		v.Favorite = favoriteSummary(a.prefs.Stars[s.repo.Identity()], c.bookmark)
		v.Undo.StateKey = v.Favorite.Key
	case "scope":
		p := findUndoPage(s, c.pageID)
		if p == nil {
			return v
		}
		applied := p.historyBaseline(s)
		scope := referenceScopeValue(applied.Included, applied.Hidden, applied.ReferenceMode)
		v.ReferenceScope = &scope
		v.Undo.StateKey = scope.Key
	case "close-page":
		v.Workspace = a.workspaceTabs(s).value(a, s, findUndoPage(s, c.pageID))
		v.Undo.StateKey = preferenceKey(v.Workspace.PageOpen)
	default:
		if p := findUndoPage(s, c.pageID); p != nil {
			v.Undo.StateKey = preferenceKey(appliedFilter(s, p))
		}
	}
	return v
}
