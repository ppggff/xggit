// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/feature/detail"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureMessageWindow(a *App, v *savedPanels) {
	pose := a.messageReadingValue()
	msg := a.messagePanel.At(pose.X, pose.Y).Save()
	v.Message, v.MessageCommit, v.MessageX, v.MessageY = msg.Message, msg.MessageCommit, msg.MessageX, msg.MessageY
}

func installMessageWindow(a *App, v *savedPanels) {
	a.messagePanel = a.messagePanel.Restored(detail.SavedPanel{MessageX: v.MessageX, MessageY: v.MessageY, Message: v.Message, MessageCommit: v.MessageCommit})
}

func encodeMessageWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.Message = v.Message
	out.MessageX = v.MessageX
	out.MessageY = v.MessageY
	out.MessageCommit = workspacecodec.EncodeCommit(v.MessageCommit)
}

func decodeMessageWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.Message = v.Message
	out.MessageX = v.MessageX
	out.MessageY = v.MessageY
	out.MessageCommit = workspacecodec.DecodeCommit(v.MessageCommit)
}

func captureInfoReading(p *page, v *pageReading) {
	p.captureInfoComponentPose()
	info := p.info.Scroll().Save()
	v.InfoX, v.InfoY = info.InfoX, info.InfoY
}

func installInfoReading(p *page, v *pageReading) {
	p.infoReadingVersion++
	p.info = p.info.Positioned(detail.RestorePosition(detail.SavedPosition{InfoX: v.InfoX, InfoY: v.InfoY}))
}

func encodeInfoReading(v *pageReading, out *workspacesnapshot.AppPageReading) {
	out.InfoX = v.InfoX
	out.InfoY = v.InfoY
}

func decodeInfoReading(v *workspacesnapshot.AppPageReading, out *pageReading) {
	out.InfoX = v.InfoX
	out.InfoY = v.InfoY
}

func installResetDetail(p *page, v *savedPage) {
	p.detail.clear()
}

func captureDetailPage(p *page, v *savedPage) {
	info := p.info.Save()
	v.DetailFocus, v.Parent, v.StashPart = info.DetailFocus, info.Parent, info.StashPart
	v.InfoOpen, v.DetailsHidden = info.InfoOpen, info.DetailsHidden
}

func installDetailPage(p *page, v *savedPage) {
	p.info = p.info.Restored(detail.Saved{DetailFocus: v.DetailFocus, Parent: v.Parent, StashPart: v.StashPart, InfoOpen: v.InfoOpen, DetailsHidden: v.DetailsHidden})
}

func encodeDetailPage(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.DetailFocus = v.DetailFocus
	out.Parent = v.Parent
	out.StashPart = v.StashPart
	out.InfoOpen = v.InfoOpen
	out.DetailsHidden = v.DetailsHidden
}

func decodeDetailPage(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.DetailFocus = v.DetailFocus
	out.Parent = v.Parent
	out.StashPart = v.StashPart
	out.InfoOpen = v.InfoOpen
	out.DetailsHidden = v.DetailsHidden
}

func captureUnpublishedFile(p *page, v *savedPage) {
	if p.detail.next.selected || !detailFileBelongsToSelection(p) {
		v.CurrentPath, v.SourceRev, v.Preview = "", "", 0
		if v.Reading != nil {
			reading := *v.Reading
			reading.Code, reading.Diff = nil, nil
			reading.SourceDigest, reading.DiffDigest = "", ""
			reading.Files = stdwidgets.ListPosition{}
			reading.FilesAnchor = ""
			reading.ImageX, reading.ImageY, reading.InfoX, reading.InfoY = 0, 0, 0, 0
			reading.MarkdownX, reading.MarkdownY = 0, 0
			reading.TOCOpen, reading.TOCFilter = false, ""
			v.Reading = &reading
		}
	}
}
