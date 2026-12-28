package discussion

import (
	"xggit/internal/workspacesnapshot"
)

func EncodePageDiscussion(v *Saved, out *workspacesnapshot.AppSavedPage) {
	out.Collaboration = workspacesnapshot.AppCollaborationView(v.Collaboration.Clone())
}

func DecodePageDiscussion(v *workspacesnapshot.AppSavedPage, out *Saved) {
	out.Collaboration = View(v.Collaboration).Clone()
}
