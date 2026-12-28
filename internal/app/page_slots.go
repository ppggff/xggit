package app

// Cross-feature coordination. Follow reads shared by the main list, page restore and detail.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/pages"
	"xggit/internal/readwait"
)

// A page reads its primary content, such as the history list, before the
// detail that depends on it. The pages feature owns their waiting states.
// The shown half stays in the page's own fields: primaryReady with the list,
// and detail.shown. Replacing what the primary content selects parks a new
// detail target, so a detail read for the old one can no longer publish.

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
	var blame bool
	p.primary, blame = p.primary.ResetForRestore(p.Kind())
	p.installSearchState(p.search.NotWaiting())
	p.installPendingDetail(p.detail.Park(p.detail.Next()))
	if blame {
		p.awaitBlame(*saved)
		return
	}
	p.primary = p.primary.Park(primaryTarget{saved: saved, unverified: true})
}

// awaitList makes the next history read rebuild a reading of a repository that
// is already open.
func (p *page) awaitList(saved *savedPage) { p.primary = p.primary.Park(primaryTarget{saved: saved}) }

// beginPrimary follows the read that primaryJob has just started. A saved
// target outlives a failed read.
func (p *page) beginPrimary(next primaryTarget, failed func(error)) {
	read := p.primaryJob.Seq
	var started bool
	p.primary, started = p.primary.Start(next, read, p.primaryJob.Busy, next.saved != nil)
	if !started {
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
	p.primary = p.primary.Finish(read, p.primary.Next().saved != nil)
}

// parkedReading returns a saved page whose read has not started.
func (p *page) parkedReading() *savedPage {
	if p.primary.Phase() == readwait.Parked && p.primary.Next().unverified {
		return p.primary.Next().saved
	}
	return nil
}

// listTarget returns the saved reading a history list has yet to rebuild.
func (p *page) listTarget() *savedPage {
	if p.primary.Next().unverified {
		return nil
	}
	return p.primary.Next().saved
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
	return p.primary.Next().unverified || waiting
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
	if v := p.primary.Next(); v.unverified {
		return v.saved.Path
	}
	next, _ := p.blame.Restoring()
	return next.Location
}

// restoreSnapshot returns the saved page whose repository is not confirmed yet.
func (p *page) restoreSnapshot() *savedPage {
	v := p.primary.Next()
	return pages.PendingSnapshot(v.unverified, v.saved, func() bool { _, waiting := p.blame.Restoring(); return waiting }, func() savedPage { return pageSnapshot(p) })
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
func (p *page) clearPrimaryTarget() { p.primary = p.primary.Clear() }
