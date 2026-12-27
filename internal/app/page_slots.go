package app

// Cross-feature coordination. Follow reads shared by the main list, page restore and detail.

import (
	"xggit/internal/cmdexec"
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

func (w slotWait[S]) phase() readwait.Phase    { return w.wait.Phase() }
func (w slotWait[S]) reading(read uint64) bool { return w.wait.Reading(read) }
func (w slotWait[S]) owns(read uint64) bool    { return w.wait.Owns(read) }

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

// awaitRestore replaces what a page shows with a saved reading that has yet to
// be read. Nothing starts until the page is in front or a command asks.
func (p *page) awaitRestore(saved *savedPage) {
	p.primary.clear()
	p.installSearchState(p.search.NotWaiting())
	p.parkDetail(p.detail.next)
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
	p.primaryJob.Observe(func(err error) {
		if err != nil {
			p.endPrimary(read)
			if failed != nil {
				failed(err)
			}
		}
	})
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
	return p.search.Pending()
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

// retirePage stops the work of a page that is closed.
func (a *App) retirePage(s *session, p *page) {
	a.cancelLocationPageCommands(p)
	if s.current() == p {
		cancelResultOpen(s)
		s.stopWorktreeRead()
		s.stopLocateRead()
	}
	s.removeVisitedPage(p)
	stopPreviewResources(p)
	p.sourceJob.Stop()
	p.stopLocationRead()
	p.stopMetadataRead()
	p.stopHistoryWorkers()
	p.stopReferenceRead()
	p.primaryJob.Stop()
	p.stopSearchRead()
	p.stopDetailRead()
	p.stopStatsRead()
	p.stopFileRead()
	p.stopTreeRead()
}

func (p *page) invalidatePrimaryRead(status string) { p.primaryJob.Invalidate(status) }
func (p *page) observePrimaryRead(done func(error)) { p.primaryJob.Observe(done) }
func (p *page) settlePrimaryRead(status string, completed bool, message string) {
	p.primaryJob.SetOutcome(status, completed, message)
}
func (p *page) stopPrimaryRead()               { p.primaryJob.Stop() }
func (p *page) primaryReadSlot() *cmdexec.Slot { return &p.primaryJob }
func (p *page) sourceReadSlot() *cmdexec.Slot  { return &p.sourceJob }

func (p *page) markPrimaryReady()   { p.primaryReady = true }
func (p *page) clearPrimaryTarget() { p.primary.clear() }
