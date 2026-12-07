package app

import "xggit/internal/collaboration"

func (a *App) retainWorkingDraftAnchor(s *session, p *page, anchor collaboration.Anchor) bool {
	if !isWorkingComment(anchor) || p.collaboration.Editing != anchorEditor(anchor) || !detailMatchesSnapshot(p) || p.currentPath != p.detailSnapshot.currentPath {
		return false
	}
	if anchor.Kind != "working" && (anchor.Kind != "line" || anchor.Path != p.currentPath) {
		return false
	}
	input, ok := a.captureCollaborationInput(s, p)
	return ok && input.Editing == p.collaboration.Editing && sameCollaborationAnchor(input.Request.Anchor, anchor) && input.Document == a.fileBodyDocumentIdentity(p)
}
