package app

// Cross-feature coordination. Reveal a commit and retire the page restore that the new
// location supersedes.

import (
	"github.com/egoist/mygo/ui"
)

func revealCommit(p *page, id string) bool {
	next, ok := p.timeline.Revealed(id)
	if ok {
		p.timeline = next
		p.revealHistoryRow(next.Row(), ui.Center)
	}
	return ok
}

// Explicit location supersedes the saved row/file on a lazily restored history.
// Clear it before activation, so workspace cannot start a second restoration.
func clearRestoreForLocatedCommit(p *page) {
	p.stopPrimaryRead()
	p.clearPrimaryTarget()
	p.installPendingDetail(p.detail.ReopenFile(""))
}
