package app

// Cross-feature coordination. Publish the accepted workspace order and identify a specific
// page for projections.

import (
	"time"
	"xggit/internal/workspacenav"
)

// A short-lived projection context shares repository facts and binds a specific
// page. It is never installed as a session or used as a command owner.
func sidebarContext(s *session, p *page) session {
	v := *s
	v.pages = workspacenav.Of(p)
	v.repo = p.repo
	if p.repo.Path != s.repo.Path || p.repo.Head != s.repo.Head {
		v.modules = nil
	}
	return v
}

func (tabs workspaceTabs) install(a *App) {
	current := a.current()
	if current != tabs.repositories.Current() || tabs.owner != nil && current == tabs.owner && current.current() != tabs.pages.Current() {
		a.cancelKeyboardTransfer()
	}
	a.sessions = tabs.repositories
	a.releaseRemovedExternalOwner()
	if current != nil && a.sessions.Len() == 0 {
		a.heap.LastRepositoryClosed(time.Now())
	}
	if tabs.owner != nil {
		tabs.owner.pages = tabs.pages
	}
}

// Keep the selection witnesses bound to the live tabs, including when a
// repository or page is left and revisited during one text gesture.
func (a *App) readingLifetimes(owner *session) (workspacenav.Lifetime, workspacenav.Lifetime) {
	return a.sessions.Lifetime(), owner.pages.Lifetime()
}
