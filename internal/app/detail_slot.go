package app

// Cross-feature coordination. Keep the pending file target separate from the displayed detail
// and retire old requests.

import (
	"xggit/internal/readwait"
)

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

// Park before the page is restored or a comparison is reconfigured.
// The displayed file remains readable while the new target is pending.
func (p *page) parkDetail(next detailTarget)        { p.detail.park(next) }
func (p *page) expectDetailSelection(selected bool) { p.detail.next.selected = selected }

// A new selection supersedes a requested mode but keeps the requested file.
func (p *page) changeDetailSelection() {
	p.detail.next.selected, p.detail.next.mode = true, nil
}
