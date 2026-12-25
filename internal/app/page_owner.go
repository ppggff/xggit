package app

import (
	"fmt"
	"sync/atomic"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func (a *App) commandOwnerPageByID(args cmdexec.Args, accepts func(*page) bool) (*session, *page, error) {
	if args.Page == "" {
		return nil, nil, fmt.Errorf("请明确指定页面 ID")
	}
	var owner *session
	var target *page
	for _, s := range a.sessions.All() {
		for _, p := range s.pages.All() {
			if p == nil || p.id != args.Page {
				continue
			}
			if target != nil {
				return nil, nil, fmt.Errorf("页面目标不唯一")
			}
			owner, target = s, p
		}
	}
	if target == nil || !accepts(target) {
		return nil, nil, fmt.Errorf("目标页面已关闭或不支持此阅读操作")
	}
	context := *owner
	context.repo = target.repo
	if args.Repository != "" && !a.catalogSessionMatches(&context, args.Repository) {
		return nil, nil, fmt.Errorf("页面与指定仓库来源不匹配")
	}
	return owner, target, nil
}

func (a *App) commandOwnerPage(args cmdexec.Args, accepts func(*page) bool) (*session, *page, error) {
	if args.Page != "" {
		return a.commandOwnerPageByID(args, accepts)
	}
	// Repository-scoped navigation and preference commands can resolve their
	// repository context here. Formal page commands reject missing PageID before
	// reaching this resolver; they never take this convenience path.
	owner, err := a.commandOwner(args.Repository)
	if err != nil {
		return nil, nil, err
	}
	if owner != nil && owner.current() != nil && accepts(owner.current()) {
		return owner, owner.current(), nil
	}
	return nil, nil, fmt.Errorf("当前页面不支持此阅读操作")
}

// commandOwner is the open repository with this identity, or the one in front.
// It is nil when there is none.
func (a *App) commandOwner(repository string) (*session, error) {
	if repository == "" {
		return a.current(), nil
	}
	var owner *session
	for _, s := range a.sessions.All() {
		if !a.catalogSessionMatches(s, repository) {
			continue
		}
		if owner != nil {
			return nil, fmt.Errorf("仓库目标不唯一，请指定页面")
		}
		owner = s
	}
	return owner, nil
}

var historyCommandIdentity atomic.Uint64

func (a *App) historyOwner(s *session, p *page) cmdkernel.Owner {
	owner := cmdkernel.Owner{RepoIdentity: p.repo.Identity(), Worktree: p.repo.Path, PageID: p.id}
	if ref, ok := a.catalogLookup(p.repo.Location()); ok {
		owner.SourceID = ref.SourceID
	}
	return owner
}

// commandIdentity numbers the sessions; no two have ever had the same one.
func (s *session) commandIdentity() uint64 {
	if s.commandEpoch == 0 {
		s.commandEpoch = historyCommandIdentity.Add(1)
	}
	return s.commandEpoch
}

// commandIdentity numbers the pages the same way.
func (p *page) commandIdentity() uint64 {
	if p.commandInstance == 0 {
		p.commandInstance = historyCommandIdentity.Add(1)
	}
	return p.commandInstance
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

func (a *App) invokePageCommand(id, source string, s *session, p *page, args cmdexec.Args) {
	args.Repository, args.Page = a.repositoryCommandKey(s), p.id
	a.invokeCommand(id, source, args)
}
