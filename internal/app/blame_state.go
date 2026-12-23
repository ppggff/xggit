package app

import (
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/blameview"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
)

// blameState is what a Blame page shows or waits to show. Line and Row name
// the selection; Row is live while shown, and Line finds it again in content
// that has been read anew. Unverified marks a saved location whose repository
// has not been opened yet. The viewport is reported by the component and is
// kept apart, so scrolling never replaces a state.
type blameState struct {
	Location, Revision, Path string
	Line, Row                int
	Reveal, Unverified       bool
}

type blameContent struct {
	lines  []gitread.BlameLine
	tokens [][]editor.Token
}

func (c blameContent) rowOf(v blameState) int {
	if v.Line > 0 {
		for i, line := range c.lines {
			if line.Line == v.Line {
				return i
			}
		}
		return -1
	}
	if v.Row >= 0 && v.Row < len(c.lines) {
		return v.Row
	}
	return -1
}

func (p *page) blameLines() []gitread.BlameLine { return p.blame.content.lines }
func (p *page) blameRow() int                   { return p.blame.state.Row }
func (p *page) selectBlameRow(row int)          { p.blame.state.Row = row }

func (p *page) selectedBlame() (gitread.BlameLine, bool) {
	row, lines := p.blameRow(), p.blameLines()
	if p.kind != "blame" || row < 0 || row >= len(lines) {
		return gitread.BlameLine{}, false
	}
	return lines[row], true
}

func selectedBlameLine(p *page) int {
	line, _ := p.selectedBlame()
	return line.Line
}

// showBlame is the only way content reaches the page. The viewport belongs to
// the page, not to the read: whatever was scrolled meanwhile stays.
func (p *page) showBlame(next blameState, content blameContent) {
	p.captureBlameComponentPose()
	next.Row = content.rowOf(next)
	reveal := next.Reveal && next.Row >= 0
	next.Line, next.Reveal, next.Unverified = 0, false, false
	p.blame.show(next, content)
	p.blameDocument = blameview.Document{}
	position := p.blamePosition
	if reveal {
		position = stdwidgets.ListPosition{Row: next.Row}
	}
	p.restoreBlamePosition(position)
}

// awaitBlame turns a saved page into a waiting state. Page-wide values are
// installed at once and stay editable during the read.
func (p *page) awaitBlame(v savedPage) {
	if p.inputsRestored {
		applyRestoredPageInputs(p, v)
	} else {
		applyPageInputs(p, v)
	}
	p.blame.park(blameState{Location: v.Path, Revision: v.SourceRev, Path: v.CurrentPath, Line: v.BlameLine, Row: v.BlameRow, Reveal: v.Reading == nil, Unverified: true})
}

func (p *page) blameRestore() (blameState, bool) {
	next, ok := p.blame.waiting()
	return next, ok && next.Unverified
}

// saveWaitingBlame keeps a page that has shown nothing yet as it was saved.
func (p *page) saveWaitingBlame(v *savedPage) {
	next, ok := p.blameRestore()
	if !ok {
		return
	}
	v.Path, v.BlameLine, v.BlameRow = next.Location, next.Line, next.Row
	if next.Reveal {
		v.Reading = nil
	}
}
