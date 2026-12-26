package app

import (
	"xggit/internal/pagekind"
	"xggit/internal/readwait"
)

// A page reads its primary content, such as the history list, before the
// detail that depends on it. Each has a slot whose waiting half is a slotWait.
// The shown half stays in the page's own fields: primaryReady with the list,
// and detail.shown. Replacing what the primary content selects parks a new
// detail target, so a detail read for the old one can no longer publish.

// slotWait is the waiting half of a slot: the target that replaces what is
// shown once its own read succeeds. Restoring a saved page is the same thing
// with nothing shown yet.
type slotWait[S any] struct {
	next S
	wait readwait.Wait
}

// park replaces any target without reading it.
func (w *slotWait[S]) park(next S) {
	w.next = next
	w.wait.Park()
}

// replace changes the target, but content that waits for nothing does not start
// to wait.
func (w *slotWait[S]) replace(next S) {
	if w.wait.Pending() {
		w.park(next)
	} else {
		w.clear()
		w.next = next
	}
}

func (w *slotWait[S]) begin(next S, read uint64) {
	w.next = next
	w.wait.Begin(read)
}

func (w *slotWait[S]) phase() readwait.Phase    { return w.wait.Phase() }
func (w *slotWait[S]) reading(read uint64) bool { return w.wait.Reading(read) }
func (w *slotWait[S]) owns(read uint64) bool    { return w.wait.Owns(read) }

func (w *slotWait[S]) stop(read uint64) { w.wait.Stop(read) }

// drop ends a read together with its target.
func (w *slotWait[S]) drop(read uint64) {
	if w.wait.Drop(read) {
		var none S
		w.next = none
	}
}

func (w *slotWait[S]) clear() { *w = slotWait[S]{} }

// primaryTarget is what a page rebuilds from a saved reading, such as a history
// list. An ordinary read has none. Unverified marks a saved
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
	p.search = p.search.NotWaiting()
	p.detail.park(p.detail.next)
	if p.kind == pagekind.Blame {
		p.awaitBlame(*saved)
		return
	}
	p.primary.park(primaryTarget{saved: saved, unverified: true})
}

// awaitList makes the next history read rebuild a reading of a repository that
// is already open.
func (p *page) awaitList(saved *savedPage) { p.primary.park(primaryTarget{saved: saved}) }

// beginPrimary follows the read that primaryJob has just started. A saved
// target outlives a failed read.
func (p *page) beginPrimary(next primaryTarget, failed func(error)) {
	read := p.primaryJob.Seq
	p.primary.begin(next, read)
	if !p.primaryJob.Busy {
		p.endPrimary(read)
		return
	}
	p.primaryJob.OnResult = func(err error) {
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
	if p.primary.phase() == readwait.Parked && p.primary.next.unverified {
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
	_, waiting := p.blame.Restoring()
	return p.parkedReading() != nil || waiting && p.blame.Phase() == readwait.Parked
}

// restoring reports a saved reading being read, or whose read ended without a result.
func (p *page) restoring() bool { return p.restorePending() && !p.restoreParked() }

// restorePending reports a saved page whose repository is not confirmed yet.
func (p *page) restorePending() bool {
	_, waiting := p.blame.Restoring()
	return p.primary.next.unverified || waiting
}

// restoreUnfinished also covers the history list that is read after that. A
// search page stays usable then: a new search can replace the saved one.
func (p *page) restoreUnfinished() bool {
	return p.restorePending() || p.listTarget() != nil
}

// searchWaiting reports a saved search that has yet to be run again.
func (p *page) searchWaiting() bool {
	_, waiting := p.search.Waiting()
	return waiting
}

// listWaiting reports a saved list, of commits or of matches, that has yet to
// be read again.
func (p *page) listWaiting() bool { return p.listTarget() != nil || p.searchWaiting() }

func (p *page) restoreLocation() string {
	if v := p.primary.next; v.unverified {
		return v.saved.Path
	}
	next, _ := p.blame.Restoring()
	return next.Location
}

// restoreSnapshot returns the saved page whose repository is not confirmed yet.
func (p *page) restoreSnapshot() *savedPage {
	if v := p.primary.next; v.unverified {
		return v.saved
	}
	if _, waiting := p.blame.Restoring(); waiting {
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
	return p.detail.next.reading != nil && p.detail.wait.Pending()
}

// settleFile ends the wait for a file that was read on its own, by fileJob.
func (p *page) settleFile() {
	if next := p.detail.next; p.detail.phase() != readwait.Reading && !next.selected && next.mode == nil {
		p.detail.clear()
		p.detail.next.reading = next.reading
	}
}

func (p *page) dropReading() { p.detail.next.reading = nil }

// retargetDetail waits for a detail in the current mode. The file to open and
// the place in it are kept: a canceled or failed restore can be read again. A
// detail that is already shown does not start to wait.
func (p *page) retargetDetail(selected bool) {
	next := detailTarget{selected: selected, path: p.detail.next.path, reading: p.detail.next.reading}
	if selected {
		p.detail.park(next)
	} else {
		p.detail.replace(next)
	}
}

// dropDetailMode withdraws a requested mode and the file it was asked for.
func (p *page) dropDetailMode() {
	p.detail.park(detailTarget{selected: p.detail.next.selected})
}

// retirePage stops the work of a page that is closed.
func (a *App) retirePage(s *session, p *page) {
	a.cancelLocationPageCommands(p)
	if s.current() == p {
		cancelResultOpen(s)
		s.workJob.Stop()
		s.locateJob.Stop()
	}
	s.navigation = s.navigation.WithoutPage(p)
	stopPreviewResources(p)
	p.sourceJob.Stop()
	p.locationJob.Stop()
	p.metadataJob.Stop()
	p.stopHistoryWorkers()
	p.referenceJob.Stop()
	p.primaryJob.Stop()
	p.searchJob.Stop()
	p.detailJob.Stop()
	p.statsJob.Stop()
	p.fileJob.Stop()
	p.treeJob.Stop()
}
