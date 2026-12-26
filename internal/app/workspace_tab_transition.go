// Cross-feature coordination. Bind value-only candidates to live tabs on commit.
package app

import (
	"xggit/internal/feature/workspace"

	"xggit/internal/workspacenav"
)

// A value snapshot of the repository order and, for page transitions, one
// repository's page order. The receipt and installation consume the same plan.
type workspaceTabs struct {
	repositories workspacenav.Tabs[*session]
	owner        *session
	pages        workspacenav.Tabs[*page]
}

func (a *App) workspaceTabs(owner *session) workspaceTabs {
	tabs := workspaceTabs{repositories: a.sessions, owner: owner}
	if owner != nil {
		tabs.pages = owner.pages
	}
	return tabs
}

func (tabs workspaceTabs) after(v *workspaceIntent) workspaceTabs {
	tabs.repositories, tabs.pages = workspace.Next(v.change, tabs.repositories, tabs.pages, v.owner, v.page, v.close)
	return tabs
}
func (tabs workspaceTabs) closeRepositories(targets []*session) workspaceTabs {
	tabs.repositories = workspace.Remove(tabs.repositories, targets)
	return tabs
}
func (tabs workspaceTabs) closePage(p *page) workspaceTabs {
	tabs.pages = workspace.Closed(tabs.pages, p)
	return tabs
}
func (tabs workspaceTabs) reopenPage(p *page, index int) workspaceTabs {
	tabs.pages = workspace.Reopened(tabs.pages, p, index)
	return tabs
}
func (tabs workspaceTabs) install(a *App) {
	current := a.current()
	if current != tabs.repositories.Current() || tabs.owner != nil && current == tabs.owner && current.current() != tabs.pages.Current() {
		a.cancelKeyboardTransfer()
	}
	a.sessions = tabs.repositories
	a.releaseRemovedExternalOwner()
	if current != nil && a.sessions.Len() == 0 {
		a.heap.lastRepositoryClosed()
	}
	if tabs.owner != nil {
		tabs.owner.pages = tabs.pages
	}
}

func (tabs workspaceTabs) value(a *App, s *session, p *page) *workspaceSummary {
	pages := s.pages
	if tabs.owner == s {
		pages = tabs.pages
	}
	w := &workspaceSummary{RepositoryOpen: tabs.repositories.Contains(s)}
	w.PageOpen = w.RepositoryOpen && pages.Contains(p)
	if current := tabs.repositories.Current(); current != nil {
		w.ActiveRepository = current.repo.Identity()
		if ref, ok := a.catalogRefForSession(current); ok {
			w.ActiveSourceID = ref.SourceID
		}
		active := current.current()
		if current == tabs.owner {
			active = tabs.pages.Current()
		}
		if active != nil {
			w.ActivePage = active.id
		}
	}
	return w
}
