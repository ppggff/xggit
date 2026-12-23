package app

// A page reads its primary content, such as the history list, before the
// detail that depends on it. Each has a slot whose waiting half is a slotWait.
// The shown half stays in the page's own fields: primaryReady with the list,
// and detail.shown. Replacing what the primary content selects parks a new
// detail target, so a detail read for the old one can no longer publish.

// primaryTarget is what a page rebuilds from a saved reading: a history list or
// search results. An ordinary read has none. Unverified marks a saved
// location whose repository has not been opened yet.
type primaryTarget struct {
	saved      *savedPage
	unverified bool
}

// detailTarget is the detail a page has yet to show. Selected says that the
// page already names the new commits while the old detail stays on screen; mode
// and side are asked for while the page keeps its current ones. Path is the
// file to open, and reading the saved place to return to in it. A side is
// read by fileJob, so only its pointer tells which request a result answers.
type detailTarget struct {
	selected   bool
	mode, side *int
	path       string
	reading    *savedPage
}

type detailSlot struct {
	slotWait[detailTarget]
	shown *page
}

// awaitRestore replaces what a page shows with a saved reading that has yet to
// be read. Nothing starts until the page is in front or a command asks.
func (p *page) awaitRestore(saved *savedPage) {
	p.primary.clear()
	p.detail.park(p.detail.next)
	if p.kind == "blame" {
		p.awaitBlame(*saved)
		return
	}
	p.primary.park(primaryTarget{saved: saved, unverified: true})
}

// awaitList makes the next history or search read rebuild a reading of a
// repository that is already open.
func (p *page) awaitList(saved *savedPage) { p.primary.park(primaryTarget{saved: saved}) }

// beginPrimary follows the read that historyJob has just started. A saved
// target outlives a failed read.
func (p *page) beginPrimary(next primaryTarget, failed func(error)) {
	read := p.historyJob.seq
	p.primary.begin(next, read)
	if !p.historyJob.busy {
		p.endPrimary(read)
		return
	}
	p.historyJob.onResult = func(err error) {
		if err != nil {
			p.endPrimary(read)
			if failed != nil {
				failed(err)
			}
		}
	}
}

func (p *page) endPrimary(read uint64) {
	if p.primary.next.saved != nil {
		p.primary.stop(read)
	} else {
		p.primary.drop(read)
	}
}

// parkedReading returns a saved page whose read has not started.
func (p *page) parkedReading() *savedPage {
	if p.primary.phase == slotParked && p.primary.next.unverified {
		return p.primary.next.saved
	}
	return nil
}

// listTarget returns the saved reading a list has yet to rebuild.
func (p *page) listTarget() *savedPage {
	if p.primary.next.unverified {
		return nil
	}
	return p.primary.next.saved
}

// restoreParked reports a saved reading whose read has not started.
func (p *page) restoreParked() bool {
	_, waiting := p.blameRestore()
	return p.parkedReading() != nil || waiting && p.blame.phase == slotParked
}

// restoring reports a saved reading being read, or whose read ended without a result.
func (p *page) restoring() bool { return p.restorePending() && !p.restoreParked() }

// restorePending reports a saved page whose repository is not confirmed yet.
func (p *page) restorePending() bool {
	_, waiting := p.blameRestore()
	return p.primary.next.unverified || waiting
}

// restoreUnfinished also covers the history list that is read after that. A
// search page stays usable then: a new search can replace the saved one.
func (p *page) restoreUnfinished() bool {
	return p.restorePending() || p.kind != "search" && p.listTarget() != nil
}

func (p *page) restoreLocation() string {
	if v := p.primary.next; v.unverified {
		return v.saved.Path
	}
	next, _ := p.blameRestore()
	return next.Location
}

// restoreSnapshot returns the saved page whose repository is not confirmed yet.
func (p *page) restoreSnapshot() *savedPage {
	if v := p.primary.next; v.unverified {
		return v.saved
	}
	if _, waiting := p.blameRestore(); waiting {
		v := pageSnapshot(p)
		return &v
	}
	return nil
}

// reopenFile names the file the next detail read opens.
func (p *page) reopenFile(path string) {
	next := p.detail.next
	next.path = path
	p.detail.park(next)
}

// reopenAt also returns to the saved place in that file.
func (p *page) reopenAt(saved *savedPage) {
	p.reopenFile(saved.CurrentPath)
	p.detail.next.reading = saved
}

// placePending reports a saved place whose file is still to be read. A file
// that was read but only shows a notice, such as one too large to load, keeps
// its place for a later read without waiting for one.
func (p *page) placePending() bool {
	return p.detail.next.reading != nil && p.detail.phase != slotIdle
}

// settleFile ends the wait for a file that was read on its own, by fileJob.
func (p *page) settleFile() {
	if next := p.detail.next; p.detail.phase != slotReading && !next.selected && next.mode == nil {
		p.detail.clear()
		p.detail.next.reading = next.reading
	}
}

func (p *page) dropReading() { p.detail.next.reading = nil }

// retargetDetail waits for a detail in the current mode. The file to open and
// the place in it are kept: a canceled or failed restore can be read again. A
// detail that is already shown does not start to wait.
func (p *page) retargetDetail(selected bool) {
	settled := p.detail.phase == slotIdle && !selected
	p.detail.park(detailTarget{selected: selected, path: p.detail.next.path, reading: p.detail.next.reading})
	if settled {
		p.detail.phase = slotIdle
	}
}

// dropDetailMode withdraws a requested mode and the file it was asked for.
func (p *page) dropDetailMode() {
	p.detail.park(detailTarget{selected: p.detail.next.selected})
}
