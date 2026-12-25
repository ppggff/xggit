package app

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/favorites"
)

// Scalar association and actual stack transition only; the inverse remains in
// savedUndo and is never reconstructed from this public target.
type undoSummary struct {
	EntryID    string                `json:"entryId"`
	Kind       string                `json:"kind"`
	Repository string                `json:"repository"`
	Position   string                `json:"position"`
	Past       int                   `json:"pastCount"`
	Future     int                   `json:"futureCount"`
	PayloadKey string                `json:"payloadKey"`
	StateKey   string                `json:"stateKey"`
	Origin     *UndoReceiptReference `json:"origin,omitempty"`
}

var undoFact = cmdkernel.NewFactWith(200, "undo", undoSummary.clone, undoSummary.equal)

func (v undoSummary) clone() undoSummary {
	v.Origin = cloneUndoReference(v.Origin)
	return v
}

func (v undoSummary) equal(other undoSummary) bool { return cmdkernel.Key(v) == cmdkernel.Key(other) }

func undoReplayCommand(id string) bool { return id == "history.undo" || id == "history.redo" }
func (a *App) undoBusinessTarget(s *session, c undoCommand) cmdkernel.Target {
	v := cmdkernel.Target{Facts: cmdkernel.Facts{undoFact.Of(&undoSummary{Kind: c.kind, Repository: s.repo.Identity(), PayloadKey: undoPayloadKey(c)})}}
	switch c.kind {
	case "favorite":
		favorites.FavoriteFact.Set(&v, favorites.Describe(a.prefs.Stars[s.repo.Identity()], c.bookmark))
		undoFact.In(v).StateKey = favorites.FavoriteFact.In(v).Key
	case "scope":
		p := findUndoPage(s, c.pageID)
		if p == nil {
			return v
		}
		applied := p.historyBaseline(s)
		scope := referenceScopeValue(applied.Included, applied.Hidden, applied.ReferenceMode)
		referenceScopeFact.Set(&v, &scope)
		undoFact.In(v).StateKey = scope.Key
	case "close-page":
		workspaceFact.Set(&v, a.workspaceTabs(s).value(a, s, findUndoPage(s, c.pageID)))
		undoFact.In(v).StateKey = cmdkernel.Key(workspaceFact.In(v).PageOpen)
	default:
		if p := findUndoPage(s, c.pageID); p != nil {
			undoFact.In(v).StateKey = cmdkernel.Key(appliedFilter(s, p))
		}
	}
	return v
}
