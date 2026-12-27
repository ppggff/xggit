package app

// Cross-feature coordination. Carry discussion drafts through the saved page and its pending
// replacement.

import (
	"xggit/internal/workspacesnapshot"
)

func capturePageDiscussion(p *page, v *savedPage) {
	v.Collaboration = p.savedCollaborationView()
}

func installPageDiscussion(p *page, v *savedPage) {
	p.restoreCollaborationView(v.Collaboration)
}

func encodePageDiscussion(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.Collaboration = workspacesnapshot.AppCollaborationView(v.Collaboration.Clone())
}

func decodePageDiscussion(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.Collaboration = collaborationView(v.Collaboration).Clone()
}

func captureWaitingDiscussion(p *page, v *savedPage) {
	if p.inputsRestored || p.listTarget() != nil {
		v.Collaboration = p.savedCollaborationView()
	}
}
