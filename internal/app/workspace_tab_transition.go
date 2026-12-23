package app

import (
	"slices"

	"xggit/internal/cmdkernel"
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
	switch v.id {
	case "repo.activate":
		tabs.repositories.Select(v.owner)
	case "page.activate":
		tabs.repositories.Select(v.owner)
		tabs.pages.Select(v.page)
	case "repo.close":
		return tabs.closeRepositories([]*session{v.owner})
	case "page.close":
		original := tabs.pages.Current()
		for _, target := range slices.Backward(v.close) {
			tabs = tabs.closePage(target)
		}
		if slices.Contains(v.close, original) && tabs.pages.Contains(v.page) {
			tabs.pages.Select(v.page)
		}
		return tabs
	}
	return tabs
}

// Targets are in repository order. Removing from the end preserves the next
// surviving neighbor, or the previous one when closing the tail.
func (tabs workspaceTabs) closeRepositories(targets []*session) workspaceTabs {
	for _, target := range slices.Backward(targets) {
		tabs.repositories.CloseAt(tabs.repositories.IndexOf(target), workspacenav.SelectNext)
	}
	return tabs
}

func (tabs workspaceTabs) closePage(p *page) workspaceTabs {
	tabs.pages.CloseAt(tabs.pages.IndexOf(p), workspacenav.SelectPrevious)
	return tabs
}

func (tabs workspaceTabs) reopenPage(p *page, index int) workspaceTabs {
	tabs.pages.Reopen(min(index, tabs.pages.Len()), p)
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

func (tabs workspaceTabs) value(a *App, s *session, p *page) *cmdkernel.Workspace {
	pages := s.pages
	if tabs.owner == s {
		pages = tabs.pages
	}
	w := &cmdkernel.Workspace{RepositoryOpen: tabs.repositories.Contains(s)}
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
