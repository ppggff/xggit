package app

// Cross-feature coordination. Keep draft anchors attached to the displayed worktree.

import (
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
)

func (a *App) retainWorkingDraftAnchor(s *session, p *page, anchor collaboration.Anchor) bool {
	if !discussion.Working(anchor) || p.notes.Editing() != anchorEditor(anchor) || !detailMatchesSnapshot(p) || p.CurrentPath() != p.detail.shown.CurrentPath() {
		return false
	}
	if anchor.Kind != "working" && (anchor.Kind != "line" || anchor.Path != p.CurrentPath()) {
		return false
	}
	input, ok := a.captureCollaborationInput(s, p)
	return ok && input.Editing == p.notes.Editing() && discussion.SameAnchor(input.Request.Anchor, anchor) && input.Document == a.fileBodyDocumentIdentity(p)
}
