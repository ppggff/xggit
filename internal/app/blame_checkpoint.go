package app

// Cross-feature coordination. Preserve blame selection and scrolling across a pending page
// restore.

import (
	"xggit/internal/feature/blame"
)

func captureBlameReading(p *page, v *pageReading) {
	v.savedBlame = p.blame.WithPosition(p.blameViewport()).Save()
}

func installBlameReading(p *page, v *pageReading) {
	p.blame = p.blame.MovedTo(blame.Restore(v.savedBlame).Position())
}

func captureBlameSelection(p *page, v *savedPage) {
	v.savedBlameLine = p.blame.Selection().Save()
}

func installBlameSelection(p *page, v *savedPage) {
	p.blame = p.blame.WithSelection(blame.RestoreSelection(v.savedBlameLine))
}

func captureWaitingBlame(p *page, v *savedPage) {
	p.saveWaitingBlame(v)
}
