package app

import "xggit/internal/stdwidgets"

import (
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/blameui"
	"xggit/internal/blameview"
	"xggit/internal/gitread"
)

// Canonical rows and selection belong to Core. Native lists and provisional
// candidates live exclusively in blameui; only bounded posture is archived.
func installBlameData(p *page, lines []gitread.BlameLine, tokens [][]editor.Token, saved savedPage) {
	p.captureBlameComponentPose()
	p.blame, p.blameTokens, p.primaryReady = lines, tokens, true
	p.blameDocument = blameview.Document{}
	p.blameReadingVersion++
	p.blameDelivery = blameview.Delivery{}
	if saved.Reading != nil {
		p.restoreBlamePosition(saved.Reading.Blame)
	}
	restoreBlameSelection(p, saved)
}
func (p *page) restoreBlamePosition(position stdwidgets.ListPosition) {
	position.Row = max(0, position.Row)
	if !validHistoryCoordinate(position.Offset) {
		position.Offset = 0
	}
	p.blamePosition = position
	p.blameReadingVersion++
	p.blameDelivery = blameview.Delivery{}
}
func requestBlameReveal(p *page, row int) {
	p.captureBlameComponentPose()
	p.blameReadingVersion++
	p.blameDelivery = blameview.Delivery{Version: p.blameReadingVersion, Row: row}
}
func (p *page) blameComponentPose() (blameui.Report, bool) {
	if p == nil || p.blameSource.owner != p {
		return blameui.Report{}, false
	}
	report, ok := p.blameSource.native.Read()
	if !ok || !report.Ready || report.Scene != p.blameSource.scene || report.DocumentID != p.blameSource.document || report.DocumentID != resultProjectionToken(p) || report.ReadingVersion != p.blameReadingVersion || report.Position.Row < 0 || !validHistoryCoordinate(report.Position.Offset) {
		return blameui.Report{}, false
	}
	// An unpainted reveal must not overwrite the last durable viewport.
	if p.blameDelivery.Version != 0 && report.DeliveryConsumed != p.blameDelivery.Version {
		return blameui.Report{}, false
	}
	return report, true
}
func (p *page) blameViewport() stdwidgets.ListPosition {
	if report, ok := p.blameComponentPose(); ok {
		return report.Position
	}
	return p.blamePosition
}
func (p *page) captureBlameComponentPose() {
	if p != nil {
		p.blamePosition = p.blameViewport()
	}
}
