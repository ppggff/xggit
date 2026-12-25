package app

import (
	"xggit/internal/blameui"
	"xggit/internal/stdwidgets"
	viewstate "xggit/internal/viewstate"
)

func requestBlameReveal(p *page, row int) {
	p.captureBlameComponentPose()
	p.blame.Reveal(row)
}
func (p *page) blameComponentPose() (blameui.Report, bool) {
	if p == nil || p.blameSource.owner != p {
		return blameui.Report{}, false
	}
	report, ok := p.blameSource.native.Read()
	if !ok || !report.Ready || report.Scene != p.blameSource.scene || report.DocumentID != p.blameSource.document || report.DocumentID != resultProjectionToken(p) || report.ReadingVersion != p.blame.Version() || report.Position.Row < 0 || !viewstate.ValidCoordinate(report.Position.Offset) {
		return blameui.Report{}, false
	}
	// An unpainted reveal must not overwrite the last durable viewport.
	if delivery := p.blame.Delivery().Version; delivery != 0 && report.DeliveryConsumed != delivery {
		return blameui.Report{}, false
	}
	return report, true
}
func (p *page) blameViewport() stdwidgets.ListPosition {
	if report, ok := p.blameComponentPose(); ok {
		return report.Position
	}
	return p.blame.Position()
}
func (p *page) captureBlameComponentPose() {
	if p != nil {
		p.blame.Scrolled(p.blameViewport())
	}
}
