package app

import "xggit/internal/cmdkernel"

func undoReplayCommand(id string) bool { return id == "history.undo" || id == "history.redo" }
func (a *App) undoBusinessTarget(s *session, c undoCommand) cmdkernel.Target {
	v := cmdkernel.Target{Undo: &cmdkernel.Undo{Kind: c.kind, Repository: s.repo.Identity(), PayloadKey: undoPayloadKey(c)}}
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
		v.Undo.StateKey = cmdkernel.Key(v.Workspace.PageOpen)
	default:
		if p := findUndoPage(s, c.pageID); p != nil {
			v.Undo.StateKey = cmdkernel.Key(appliedFilter(s, p))
		}
	}
	return v
}
