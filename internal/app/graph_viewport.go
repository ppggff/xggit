package app

// Native mount. Reveal the selected lane in the measured horizontal viewport.

func (a *App) revealGraphLane(p *page) {
	if native, ok := p.historyComponentPose(); ok && native.Reading.GraphVersion == p.historyGraphReadingVersion {
		p.timeline = p.timeline.WithGraphX(native.Reading.GraphX)
	}
	offset, changed := p.timeline.RevealLane(p.graphViewport, a.prefs.GraphLaneSpacing)
	if changed {
		p.timeline = p.timeline.WithGraphX(offset)
		p.historyGraphReadingVersion++
	}
}
