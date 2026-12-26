// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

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
