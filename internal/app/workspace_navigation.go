package app

// Cross-feature coordination. Bind visits to live worktrees and native selection lifetimes.

import (
	"fmt"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/workspace"
)

type savedTrail = navigator.SavedTrail[savedPage]

const largeVisitTips = workspace.LargeVisitTips

func (p *savedPage) visitTips() workspace.VisitTips {
	tips := workspace.VisitTips{Applied: p.Query.Tips}
	if p.RequestedQuery != nil {
		tips.Requested = p.RequestedQuery.Query.Tips
	}
	if p.FailedQuery != nil {
		tips.Failed = p.FailedQuery.Query.Tips
	}
	return tips
}
func (p *savedPage) installVisitTips(v workspace.VisitTips) {
	p.Query.Tips = v.Applied
	if p.RequestedQuery != nil {
		p.RequestedQuery.Query.Tips = v.Requested
	}
	if p.FailedQuery != nil {
		p.FailedQuery.Query.Tips = v.Failed
	}
}
func (p *savedPage) shareFrozenTips(previous []string) {
	p.installVisitTips(p.visitTips().Shared(previous))
}
func shareDecodedTips(t *savedTrail) {
	var pool workspace.TipPool
	for i := range t.Visits {
		p := &t.Visits[i]
		p.installVisitTips(pool.Share(p.PageID, p.Path, p.visitTips()))
	}
}

// These lifetimes distinguish a continuous selection from a return to the
// same repository and page. Only foreground navigation needs this witness.
type navigationFocus struct{ repository, page uint64 }

func (a *App) navigationFocus() navigationFocus {
	f := navigationFocus{repository: a.sessions.Selection()}
	if s := a.current(); s != nil {
		f.page = s.pages.Selection()
	}
	return f
}

// Native widget keys include both selection lifetimes. Returning to the same
// page, even between two renders, creates a new input and gesture scope.
func (a *App) pageMountScene(surface string, owner *session, p *page) string {
	return fmt.Sprintf("%s:%s:%p:%d:%p:%d:%d:%d", a.commandRun(), surface, owner, owner.commandEpoch, p, p.commandInstance, a.sessions.Selection(), owner.pages.Selection())
}

// Only the globally selected page can contribute a user-visible visit.
func (a *App) foregroundPage(s *session, p *page) bool {
	return s != nil && p != nil && a.current() == s && s.current() == p
}
