package app

// Cross-feature coordination. Keep the pending file target separate from the displayed detail
// and retire old requests.

import (
	"xggit/internal/feature/pages"
)

type detailTarget = pages.DetailTarget[savedPage]
type detailSlot struct {
	pages.PendingDetail[savedPage]
	shown *page
}

func (p *page) reopenAt(saved *savedPage) {
	p.installPendingDetail(p.detail.ReopenAt(saved.CurrentPath, saved))
}

// Install the next pending value from this page. This never touches the
// displayed reader or a task, both of which have separate owners.
func (p *page) installPendingDetail(next pages.PendingDetail[savedPage]) {
	p.detail.PendingDetail = next
}
