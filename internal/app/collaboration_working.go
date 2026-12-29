package app

// Cross-feature coordination. Keep draft anchors attached to the displayed worktree.

import (
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
)

func (a *App) retainWorkingDraftAnchor(s *session, p *page, anchor collaboration.Anchor) bool {
	return discussion.DraftAt(anchor, p.notes.Editing(), p.CurrentPath(), func() bool { return detailMatchesSnapshot(p) && p.CurrentPath() == p.detail.shown.CurrentPath() }, func() (string, collaboration.Anchor, string, bool) {
		input, ok := a.captureCollaborationInput(s, p)
		return input.Editing, input.Request.Anchor, input.Document, ok
	}, func() string { return a.fileBodyDocumentIdentity(p) })
}
