package app

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/searchui"
	"xggit/internal/searchview"
	"xggit/internal/stdwidgets"
	viewstate "xggit/internal/viewstate"
)

func (p *page) restoreSearchPosition(position stdwidgets.ListPosition) {
	position.Row = max(0, position.Row)
	if !viewstate.ValidCoordinate(position.Offset) {
		position.Offset = 0
	}
	p.searchPosition = position
	p.searchReadingVersion++
	p.searchDelivery = searchview.Delivery{}
}
func requestSearchReveal(p *page, row int) {
	p.captureSearchComponentPose()
	p.searchReadingVersion++
	p.searchDelivery = searchview.Delivery{Version: p.searchReadingVersion, Row: row}
}
func searchContextIdentity(p *page) string {
	return cmdkernel.Key([]any{resultProjectionToken(p), p.sourceRev, p.searchReading.row, p.searchReading.path, p.searchReading.job.Seq, p.searchReading.lines != nil})
}

func installedSearchContext(p *page) searchContextDisplay {
	v := &p.searchReading
	if v.row < 0 || v.row >= len(p.matches) || v.lines == nil || p.matches[v.row].Path != v.path {
		return searchContextDisplay{}
	}
	return searchContextDisplay{searchContextIdentity(p), p.matches[v.row], v.lines, v.hits, p.searchContextX, p.searchContextY}
}

func displayedSearchContext(p *page) searchContextDisplay {
	if current := installedSearchContext(p); current.id != "" {
		return current
	}
	return p.searchReading.previous
}
func (p *page) searchComponentPose() (searchui.Report, bool) {
	if p == nil || p.searchSource.owner != p {
		return searchui.Report{}, false
	}
	report, ok := p.searchSource.native.Read()
	if !ok || !report.Ready || report.Scene != p.searchSource.scene || report.DocumentID != p.searchSource.document || report.DocumentID != resultProjectionToken(p) || report.Version != p.searchReadingVersion || report.Position.Row < 0 || !viewstate.ValidCoordinate(report.Position.Offset) {
		return searchui.Report{}, false
	}
	if p.searchDelivery.Version != 0 && report.DeliveryConsumed != p.searchDelivery.Version {
		return searchui.Report{}, false
	}
	return report, true
}
func (p *page) searchViewport() stdwidgets.ListPosition {
	if report, ok := p.searchComponentPose(); ok {
		return report.Position
	}
	return p.searchPosition
}
func (p *page) captureSearchComponentPose() {
	if p == nil {
		return
	}
	if report, ok := p.searchComponentPose(); ok {
		p.searchPosition = report.Position
		if report.ContextID == searchContextIdentity(p) && report.ContextReady && viewstate.ValidCoordinate(float64(report.ContextX)) && viewstate.ValidCoordinate(float64(report.ContextY)) {
			p.searchContextX, p.searchContextY = report.ContextX, report.ContextY
		}
	}
}

// Ready belongs to the accepted result target, never the previous cursor's body.
func searchContextReady(p *page) bool {
	return p.matchRow >= 0 && p.matchRow < len(p.matches) && p.searchReading.row == p.matchRow && p.searchReading.path == p.matches[p.matchRow].Path && p.searchReading.lines != nil
}
