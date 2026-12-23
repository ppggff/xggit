package app

import "xggit/internal/blamestate"

// showBlame is the only way content reaches the page.
func (p *page) showBlame(next blamestate.Target, content blamestate.Content) {
	p.captureBlameComponentPose()
	p.blame.Show(next, content)
}

// awaitBlame turns a saved page into a waiting state. Page-wide values are
// installed at once and stay editable during the read.
func (p *page) awaitBlame(v savedPage) {
	if p.inputsRestored {
		applyRestoredPageInputs(p, v)
	} else {
		applyPageInputs(p, v)
	}
	p.blame.Park(blamestate.Target{Location: v.Path, Revision: v.SourceRev, Path: v.CurrentPath, Line: v.BlameLine, Row: v.BlameRow, Reveal: v.Reading == nil, Unverified: true})
}

// saveWaitingBlame keeps a page that has shown nothing yet as it was saved.
func (p *page) saveWaitingBlame(v *savedPage) {
	next, ok := p.blame.Restoring()
	if !ok {
		return
	}
	v.Path, v.BlameLine, v.BlameRow = next.Location, next.Line, next.Row
	if next.Reveal {
		v.Reading = nil
	}
}
