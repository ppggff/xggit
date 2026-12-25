package app

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/detailview"
	viewstate "xggit/internal/viewstate"
)

func detailMountPage(display *page) *page {
	if live := display.detailDisplayOwner; display.loadingSnapshot && live != nil && live.detail.shown == display {
		return live
	}
	return display
}

func infoDocumentIdentity(p *page) string {
	if p.explicitCommitComparison() {
		return cmdkernel.Key(p.comparisonCommitPair()) + comparisonIdentity(p)
	}
	return cmdkernel.Key(p.commit)
}
func (p *page) infoReadingValue() detailview.Reading {
	if p != nil && p.infoSource.owner == p {
		pose, ok := p.infoSource.native.Read()
		if ok && pose.Ready && pose.Version == p.infoReadingVersion && pose.Scene == p.infoSource.scene && pose.DocumentID == p.infoSource.document && pose.DocumentID == infoDocumentIdentity(p) && viewstate.ValidCoordinate(float64(pose.X)) && viewstate.ValidCoordinate(float64(pose.Y)) {
			return detailview.Reading{X: pose.X, Y: pose.Y}
		}
	}
	if p == nil {
		return detailview.Reading{}
	}
	return detailview.Reading{X: p.infoX, Y: p.infoY}
}
func (p *page) captureInfoComponentPose() {
	if p == nil {
		return
	}
	pose := p.infoReadingValue()
	p.infoX, p.infoY = pose.X, pose.Y
}

// A target may already have changed while its old, consistent snapshot is
// still displayed. Archive the last native pose to that exact document only.
func (p *page) archiveDisplayedInfoPose(display *page) {
	if p == nil || display == nil || p == display || p.infoSource.owner != p || p.infoReadingVersion != display.infoReadingVersion {
		return
	}
	pose, ok := p.infoSource.native.Read()
	if ok && pose.Ready && pose.Version == display.infoReadingVersion && pose.Scene == p.infoSource.scene && pose.DocumentID == p.infoSource.document && pose.DocumentID == infoDocumentIdentity(display) && viewstate.ValidCoordinate(float64(pose.X)) && viewstate.ValidCoordinate(float64(pose.Y)) {
		display.infoX, display.infoY = pose.X, pose.Y
	}
}

// The previous document and rows remain on screen while the next selection
// reads. Keep their last native positions with their original snapshot.
func (p *page) archiveDisplayedFilePose(display *page) {
	if display == nil || display != p.detail.shown || !display.loadingSnapshot ||
		p.currentPath != display.currentPath || p.bodyDocumentVersion != display.bodyDocumentVersion {
		return
	}
	if report, ok := p.fileBodyComponentPose(); ok {
		display.installBodyComponentPose(report)
	}
	if report, ok := p.filesComponentPose(); ok && report.Rows == fileTreeRowsToken(display) {
		display.filesPosition, display.filesAnchor = report.Reading.Position, report.Reading.Anchor
		display.filesPositionKnown = true
	}
}
