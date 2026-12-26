// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/feature/blame"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureBlameReading(p *page, v *pageReading) {
	v.savedBlame = p.blame.WithPosition(p.blameViewport()).Save()
}

func installBlameReading(p *page, v *pageReading) {
	p.blame = p.blame.MovedTo(blame.Restore(v.savedBlame).Position())
}

func encodeBlameReading(v *pageReading, out *workspacesnapshot.AppPageReading) {
	out.Blame = workspacecodec.EncodeListPosition(v.Blame)
}

func decodeBlameReading(v *workspacesnapshot.AppPageReading, out *pageReading) {
	out.Blame = workspacecodec.DecodeListPosition(v.Blame)
}

func captureBlameSelection(p *page, v *savedPage) {
	v.savedBlameLine = p.blame.Selection().Save()
}

func installBlameSelection(p *page, v *savedPage) {
	p.blame = p.blame.WithSelection(blame.RestoreSelection(v.savedBlameLine))
}

func encodeBlameSelection(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.BlameLine = v.BlameLine
	out.BlameRow = v.BlameRow
}

func decodeBlameSelection(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.BlameLine = v.BlameLine
	out.BlameRow = v.BlameRow
}

func captureWaitingBlame(p *page, v *savedPage) {
	p.saveWaitingBlame(v)
}
