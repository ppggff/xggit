package app

// Native mount. Reveal the selected lane in the measured horizontal viewport.

import "xggit/internal/historyview"

func (a *App) revealGraphLane(p *page) {
	if native, ok := p.historyComponentPose(); ok && native.Reading.GraphVersion == p.historyGraphReadingVersion {
		p.timeline = p.timeline.WithGraphX(native.Reading.GraphX)
	}
	before := p.timeline.GraphX()
	defer func() {
		if p.timeline.GraphX() != before {
			p.historyGraphReadingVersion++
		}
	}()
	if p.timeline.Row() < 0 || p.timeline.Row() >= p.timeline.Visible() {
		return
	}
	width := p.graphViewport
	if width <= 0 {
		width = 140
	}
	spacing := a.prefs.GraphLaneSpacing
	x := historyview.GraphLaneX(p.timeline.Lane(p.timeline.Row()), spacing)
	if x < p.timeline.GraphX()+historyview.GraphInset {
		p.timeline = p.timeline.WithGraphX(max(0, x-historyview.GraphInset))
	}
	if x > p.timeline.GraphX()+width-historyview.GraphTail {
		p.timeline = p.timeline.WithGraphX(max(0, x-width+historyview.GraphTail))
	}
	p.timeline = p.timeline.WithGraphX(min(p.timeline.GraphX(), max(0, historyview.GraphCanvasWidth(p.timeline.Lanes(), spacing)-width)))
}
