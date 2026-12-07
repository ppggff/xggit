package app

import "xggit/internal/historyview"

func (a *App) revealGraphLane(p *page) {
	if native, ok := p.historyComponentPose(); ok && native.Reading.GraphVersion == p.historyGraphReadingVersion {
		p.graphX = native.Reading.GraphX
	}
	before := p.graphX
	defer func() {
		if p.graphX != before {
			p.historyGraphReadingVersion++
		}
	}()
	if p.row < 0 || p.row >= len(p.graph.Rows) {
		return
	}
	width := p.graphViewport
	if width <= 0 {
		width = 140
	}
	spacing := a.prefs.GraphLaneSpacing
	x := historyview.GraphLaneX(p.graph.Rows[p.row].Lane, spacing)
	if x < p.graphX+historyview.GraphInset {
		p.graphX = max(0, x-historyview.GraphInset)
	}
	if x > p.graphX+width-historyview.GraphTail {
		p.graphX = max(0, x-width+historyview.GraphTail)
	}
	p.graphX = min(p.graphX, max(0, historyview.GraphCanvasWidth(p.graph.Lanes, spacing)-width))
}
