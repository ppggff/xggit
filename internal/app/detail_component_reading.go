package app

// Native mount. Capture the details component's position against the displayed document
// identity.

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/detailview"
	viewstate "xggit/internal/viewstate"
)

func infoDocumentIdentity(p *page) string {
	if p.comparison().Explicit() {
		return cmdkernel.Key(p.comparison().Commits()) + comparisonIdentity(p)
	}
	return cmdkernel.Key(p.Commit())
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
	return detailview.Reading{X: p.info.X(), Y: p.info.Y()}
}
func (p *page) captureInfoComponentPose() {
	if p == nil {
		return
	}
	pose := p.infoReadingValue()
	p.info = p.info.At(pose.X, pose.Y)
}

// A target may already have changed while its old, consistent snapshot is
// still displayed. Archive the last native pose to that exact document only.
func (p *page) archiveDisplayedInfoPose(display *page) {
	if p == nil || display == nil || p == display || p.infoSource.owner != p || p.infoReadingVersion != display.infoReadingVersion {
		return
	}
	pose, ok := p.infoSource.native.Read()
	if ok && pose.Ready && pose.Version == display.infoReadingVersion && pose.Scene == p.infoSource.scene && pose.DocumentID == p.infoSource.document && pose.DocumentID == infoDocumentIdentity(display) && viewstate.ValidCoordinate(float64(pose.X)) && viewstate.ValidCoordinate(float64(pose.Y)) {
		display.info = display.info.At(pose.X, pose.Y)
	}
}
