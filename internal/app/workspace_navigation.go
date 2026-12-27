package app

// Cross-feature coordination. Bind visits to live worktrees and native selection lifetimes.

import (
	"fmt"
	"slices"
)

type savedTrail struct {
	Visits []savedPage
	Index  int
}

// A branch traversal can carry thousands of ordered starting IDs in
// its applied query, its request and each stop on the same page. Only
// detached, immutable navigation snapshots may use the same backing array.
const largeVisitTips = 128

func (p *savedPage) shareFrozenTips(previous []string) {
	if len(p.Query.Tips) < largeVisitTips {
		return
	}
	if slices.Equal(p.Query.Tips, previous) {
		p.Query.Tips = previous
	}
	p.Query.Tips = slices.Clip(p.Query.Tips)
	for _, request := range []*QueryFailure{p.RequestedQuery, p.FailedQuery} {
		if request != nil && slices.Equal(request.Query.Tips, p.Query.Tips) {
			request.Query.Tips = p.Query.Tips
		}
	}
}

// Apply only to newly decoded, privately owned trails. Keep at most
// one candidate per page during the pass. The wire schema stays unchanged.
func (t *savedTrail) shareDecodedTips() {
	type owner struct{ page, path string }
	var last map[owner][]string
	for i := range t.Visits {
		p := &t.Visits[i]
		if len(p.Query.Tips) < largeVisitTips || p.PageID == "" {
			continue
		}
		if last == nil {
			last = make(map[owner][]string)
		}
		key := owner{p.PageID, p.Path}
		p.shareFrozenTips(last[key])
		last[key] = p.Query.Tips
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
