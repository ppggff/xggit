package app

// Cross-feature coordination. Link message and information positions to the saved selection
// and unpublished file.

import (
	"xggit/internal/feature/detail"
	"xggit/internal/feature/pages"
)

func captureMessageWindow(a *App, v *savedPanels) {
	pose := a.messageReadingValue()
	writeMessageWindowFields(v, a.messagePanel.At(pose.X, pose.Y).Save())
}

func installMessageWindow(a *App, v *savedPanels) {
	a.messagePanel = a.messagePanel.Restored(readMessageWindowFields(v))
}

func captureInfoReading(p *page, v *pageReading) {
	p.captureInfoComponentPose()
	v.savedInfoPosition = p.info.Scroll().Save()
}

func installInfoReading(p *page, v *pageReading) {
	p.infoReadingVersion++
	p.info = p.info.Positioned(detail.RestorePosition(v.savedInfoPosition))
}

func installResetDetail(p *page, v *savedPage) {
	p.installPendingDetail(p.detail.Clear())
}

func captureDetailPage(p *page, v *savedPage) {
	writeDetailPageFields(v, p.info.Save())
}

func installDetailPage(p *page, v *savedPage) {
	p.info = p.info.Restored(readDetailPageFields(v))
}

func captureUnpublishedFile(p *page, v *savedPage) {
	mode, reading := pages.FileCheckpoint(p.detail.PendingDetail, readReaderModeFields(v), v.Reading,
		func() bool { return detailFileBelongsToSelection(p) }, func(r *pageReading) {
			r.setBodyFields(r.bodyFields().WithoutFile())
			writeFileTreeReadingFields(r, readFileTreeReadingFields(r).WithoutFile())
			r.savedInfoPosition = r.savedInfoPosition.WithoutFile()
		})
	writeReaderModeFields(v, mode)
	v.Reading = reading
}

func readDetailPageFields(v *savedPage) detail.Saved {
	return detail.Saved{
		DetailFocus: v.DetailFocus, Parent: v.Parent, StashPart: v.StashPart,
		InfoOpen: v.InfoOpen, DetailsHidden: v.DetailsHidden,
	}
}

func writeDetailPageFields(v *savedPage, s detail.Saved) {
	v.DetailFocus, v.Parent, v.StashPart = s.DetailFocus, s.Parent, s.StashPart
	v.InfoOpen, v.DetailsHidden = s.InfoOpen, s.DetailsHidden
}

func readMessageWindowFields(v *savedPanels) detail.SavedPanel {
	return detail.SavedPanel{
		Message: v.Message, MessageX: v.MessageX, MessageY: v.MessageY,
		MessageCommit: v.MessageCommit,
	}
}

func writeMessageWindowFields(v *savedPanels, s detail.SavedPanel) {
	v.Message, v.MessageX, v.MessageY = s.Message, s.MessageX, s.MessageY
	v.MessageCommit = s.MessageCommit
}
