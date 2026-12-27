package app

// Cross-feature coordination. Open a repository with its initial page and install discovery
// from accepted reads.

import (
	"context"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"
)

func newRepositorySession(prepared historyread.Repository) *session {
	r := prepared.Repo
	p := newPage(r, "历史", pagekind.History)
	p.initialSidebar()
	s := &session{repo: r, refs: prepared.Refs, worktrees: prepared.Worktrees, stashes: prepared.Stashes, pages: workspacenav.Of(p), workPages: map[string]*page{r.Path: p}}
	s.commandIdentity()
	return s
}

// A placeholder gets its repository identity before its first page.
func placeholderRepository(r *gitread.Repo) *session {
	s := &session{repo: r}
	s.commandIdentity()
	return s
}

func (s *session) installPlaceholder() {
	s.pages = workspacenav.Of(newPage(s.repo, "历史", pagekind.History))
}

func (s *session) installDisplayName(name string)    { s.displayName = name }
func (s *session) installTemporary(temporary string) { s.temporary = temporary }

// A source change swaps the whole discovery result at the original commit.
func (s *session) acceptSource(next *session) {
	s.repo, s.refs, s.worktrees, s.stashes = next.repo, next.refs, next.worktrees, next.stashes
}

func (s *session) installReferences(fresh historyread.Repository) {
	s.refs, s.worktrees, s.stashes = fresh.Refs, fresh.Worktrees, fresh.Stashes
}

// Another worktree can share these lists while keeping its own descriptor.
func (s *session) receivePageMetadata(fresh historyread.Repository) {
	if s.repo.Path == fresh.Repo.Path {
		s.repo = fresh.Repo
	}
	s.installReferences(fresh)
}

func (a *App) loadModules(s *session) {
	r := s.repo
	s.modules = nil
	a.taskRepo(s.moduleReadSlot(), r, "load-submodules", func(ctx context.Context) (func(), error) {
		if r.Head == "" {
			return nil, nil
		}
		files, err := r.Tree(ctx, r.Head)
		if err != nil {
			return nil, err
		}
		var modules []gitread.File
		for _, f := range files {
			if f.Mode == "160000" {
				modules = append(modules, f)
			}
		}
		return func() { s.modules = modules }, nil
	})
}
