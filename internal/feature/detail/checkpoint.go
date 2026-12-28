package detail

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeInfoReading(v *SavedPosition, out *workspacesnapshot.AppPageReading) {
	out.InfoX = v.InfoX
	out.InfoY = v.InfoY
}

func DecodeInfoReading(v *workspacesnapshot.AppPageReading, out *SavedPosition) {
	out.InfoX = v.InfoX
	out.InfoY = v.InfoY
}

func EncodeDetailPage(v Saved, out *workspacesnapshot.AppSavedPage) {
	out.DetailFocus = v.DetailFocus
	out.Parent = v.Parent
	out.StashPart = v.StashPart
	out.InfoOpen = v.InfoOpen
	out.DetailsHidden = v.DetailsHidden
}

func DecodeDetailPage(v *workspacesnapshot.AppSavedPage) (out Saved) {
	out.DetailFocus = v.DetailFocus
	out.Parent = v.Parent
	out.StashPart = v.StashPart
	out.InfoOpen = v.InfoOpen
	out.DetailsHidden = v.DetailsHidden
	return out
}

func EncodeMessageWindow(v SavedPanel, out *workspacesnapshot.AppSavedPanels) {
	out.Message = v.Message
	out.MessageX = v.MessageX
	out.MessageY = v.MessageY
	out.MessageCommit = workspacecodec.EncodeCommit(v.MessageCommit)
}

func DecodeMessageWindow(v *workspacesnapshot.AppSavedPanels) (out SavedPanel) {
	out.Message = v.Message
	out.MessageX = v.MessageX
	out.MessageY = v.MessageY
	out.MessageCommit = workspacecodec.DecodeCommit(v.MessageCommit)
	return out
}
