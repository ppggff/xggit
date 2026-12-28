package app

// Cross-feature coordination. Carry discussion drafts through the saved page and its pending
// replacement.

func capturePageDiscussion(p *page, v *savedPage) {
	v.Collaboration = p.savedCollaborationView()
}

func installPageDiscussion(p *page, v *savedPage) {
	p.restoreCollaborationView(v.Collaboration)
}

func captureWaitingDiscussion(p *page, v *savedPage) {
	if p.inputsRestored || p.listTarget() != nil {
		v.Collaboration = p.savedCollaborationView()
	}
}
