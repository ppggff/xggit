package app

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"
	"xggit/internal/pageview"
)

func tagDocumentIdentity(p *page) string {
	return cmdkernel.Key([]any{p.sourceRev, p.tagName, p.primaryJob.Seq})
}
func (p *page) tagReadingValue() pageview.Reading {
	if p != nil && p.kind == pagekind.Tag && p.tagSource.owner == p {
		pose, ok := p.tagSource.native.Read()
		if ok && pose.Ready && pose.Version == p.tagReadingVersion && pose.Scene == p.tagSource.scene && pose.DocumentID == p.tagSource.document && pose.DocumentID == tagDocumentIdentity(p) && validHistoryCoordinate(float64(pose.X)) && validHistoryCoordinate(float64(pose.Y)) {
			return pageview.Reading{X: pose.X, Y: pose.Y}
		}
	}
	if p == nil {
		return pageview.Reading{}
	}
	return pageview.Reading{X: p.tagX, Y: p.tagY}
}
func (p *page) captureTagComponentPose() {
	if p == nil {
		return
	}
	reading := p.tagReadingValue()
	p.tagX, p.tagY = reading.X, reading.Y
}
