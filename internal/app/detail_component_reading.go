package app

// Native mount. Capture the details component's position against the displayed document
// identity.

import (
	"xggit/internal/detailview"
	"xggit/internal/feature/detail"
)

func (p *page) infoReadingValue() detailview.Reading {
	if p != nil && p.infoSource.owner == p {
		pose, ok := p.infoSource.native.Read()
		if ok && detail.AcceptInfo(pose, p.infoReadingVersion, p.infoSource.scene, p.infoSource.document, func() string { return p.comparison().InfoDocument() }) {
			return detailview.Reading{X: pose.X, Y: pose.Y}
		}
	}
	if p == nil {
		return detailview.Reading{}
	}
	return p.info.InfoReading()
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
	if ok && detail.AcceptInfo(pose, display.infoReadingVersion, p.infoSource.scene, p.infoSource.document, func() string { return display.comparison().InfoDocument() }) {
		display.info = display.info.At(pose.X, pose.Y)
	}
}
