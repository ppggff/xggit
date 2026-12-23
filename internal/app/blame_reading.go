package app

import (
	"xggit/internal/blameui"
	"xggit/internal/blameview"
	"xggit/internal/stdwidgets"
)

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
