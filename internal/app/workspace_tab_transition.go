package app

// Cross-feature coordination. Bind value-only candidates to live tabs on commit.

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

func (tabs workspaceTabs) closeRepositories(targets []*session) workspaceTabs {
	tabs.repositories = workspace.Remove(tabs.repositories, targets)
	return tabs
}
func (tabs workspaceTabs) value(a *App, s *session, p *page) *workspaceSummary {
	return workspace.Describe(tabs.repositories, tabs.owner, tabs.pages, s, p,
		func(s *session) workspacenav.Tabs[*page] { return s.pages },
		func(current *session) (string, string) {
			identity := current.repo.Identity()
			if ref, ok := a.catalogRefForSession(current); ok {
				return identity, ref.SourceID
			}
			return identity, ""
		},
		func(active *page) string { return active.ID() })
}
