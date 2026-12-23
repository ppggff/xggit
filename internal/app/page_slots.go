package app

// A page reads its primary content, such as the history list, before the
// detail that depends on it. Each has a slot whose waiting half is a slotWait.
// The shown half stays in the page's own fields: primaryReady with the list,
// and detail.shown. Replacing what the primary content selects parks a new
// detail target, so a detail read for the old one can no longer publish.

// primaryTarget is what a page rebuilds from a saved reading. An ordinary read
// has none: its query is recorded by requestedQuery. Unverified marks a saved
// location whose repository has not been opened yet.
type primaryTarget struct {
	saved      *savedPage
	unverified bool
}

// detailTarget is the detail a page has yet to show. Selected says that the
// page already names the new commits while the old detail stays on screen; mode
// is asked for while the page keeps its current one. Path is the file to open.
type detailTarget struct {
	selected bool
	mode     *int
	path     string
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

// awaitList makes the next history read rebuild a reading of a repository that
// is already open.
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

// listTarget returns the saved reading a history list has yet to rebuild.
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

// restoreUnfinished also covers the list that is read after that.
func (p *page) restoreUnfinished() bool { return p.restorePending() || p.listTarget() != nil }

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

// retargetDetail waits for a detail in the current mode. The file to open is
// kept: a canceled or failed restore can still be read again.
func (p *page) retargetDetail(selected bool) {
	p.detail.park(detailTarget{selected: selected, path: p.detail.next.path})
}

// dropDetailMode withdraws a requested mode and the file it was asked for.
func (p *page) dropDetailMode() {
	p.detail.park(detailTarget{selected: p.detail.next.selected})
}
