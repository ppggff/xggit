package app

// Cross-feature coordination. Resolve a live repository and page for a command and its
// completion.

import (
	"sync/atomic"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/workspace"
	"xggit/internal/workspacenav"
)

func (a *App) commandOwnerPageByID(args cmdexec.Address, accepts func(*page) bool) (*session, *page, error) {
	return workspace.ByID(args, a.sessions,
		func(s *session) workspacenav.Tabs[*page] { return s.pages },
		func(p *page) string { return p.ID() }, accepts,
		func(s *session, p *page, key string) bool {
			context := *s
			context.repo = p.repo
			return a.catalogSessionMatches(&context, key)
		})
}

func (a *App) commandOwnerPage(args cmdexec.Address, accepts func(*page) bool) (*session, *page, error) {
	return pages.ResolveOwner(args, accepts, a.commandOwnerPageByID, a.commandOwner, (*session).current)
}

// commandOwner is the open repository with this identity, or the one in front.
// It is nil when there is none.
func (a *App) commandOwner(repository string) (*session, error) {
	return workspace.Repository(a.sessions, repository, true, a.catalogSessionMatches)
}

var historyCommandIdentity atomic.Uint64

func (a *App) historyOwner(s *session, p *page) cmdkernel.Owner {
	owner := cmdkernel.Owner{RepoIdentity: p.repo.Identity(), Worktree: p.repo.Path, PageID: p.ID()}
	if ref, ok := a.catalogLookup(p.repo.Location()); ok {
		owner.SourceID = ref.SourceID
	}
	return owner
}

func (a *App) historyOwnerGuard(s *session, p *page) cmdkernel.Guard {
	s.commandIdentity()
	p.commandIdentity()
	return cmdkernel.Guard{Owner: a.historyOwner(s, p), SourceEpoch: s.commandEpoch, PageIncarnation: p.commandInstance}
}

func (a *App) liveHistoryGuard(owner *session, page *page) cmdkernel.Guard {
	for _, s := range a.sessions.All() {
		if s == owner {
			for _, p := range s.pages.All() {
				if p == page {
					return a.historyOwnerGuard(s, p)
				}
			}
			for _, p := range s.workPages {
				if p == page {
					return a.historyOwnerGuard(s, p)
				}
			}
		}
	}
	return cmdkernel.Guard{}
}

func (a *App) liveOpenPageGuard(s *session, p *page) cmdkernel.Guard {
	for _, candidate := range a.sessions.All() {
		if candidate == s {
			for _, q := range s.pages.All() {
				if q == p {
					return a.historyOwnerGuard(s, p)
				}
			}
		}
	}
	return cmdkernel.Guard{}
}

func (a *App) invokePageCommand(id, source string, s *session, p *page, input cmdexec.Scoped) {
	args := input.WithOwner(a.pageCommandArguments(s, p))
	a.invokeCommand(id, source, args)
}
