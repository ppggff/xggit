package app

// Cross-feature coordination. Coordinate worktree identity, source pages and the selected
// repository.

import (
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// A worktree owns exactly one first-slot page. The remaining visible pages
// keep their order and worktree membership when the slot changes.
func (s *session) installWorktreeMain(r *gitread.Repo, main *page, selectMain bool) {
	if s.workPages == nil {
		s.workPages = map[string]*page{}
	}
	s.workPages[s.repo.Path] = s.pages.At(0)
	s.workPages[r.Path] = main
	s.repo = r
	main.installPageState(main.withRepo(r))
	if s.pages.At(0) != main {
		s.pages.Replace(0, main)
	}
	s.updateWorktreeRepository(r)
	if selectMain {
		s.pages.Select(main)
	}
}

func (a *App) worktreeMain(s *session, r *gitread.Repo) *page {
	if p := s.workPages[r.Path]; p != nil {
		return p
	}
	p := newPage(r, "历史", pagekind.History)
	a.initializePageReadingOptions(p, nil)
	return p
}

// Metadata discovery is scoped to the worktree. An ordinary tab may be
// selected while viewing a different worktree in the first slot.
func (s *session) updateWorktreeRepository(r *gitread.Repo) {
	if readtarget.SameRepository(s.repo, r) {
		s.repo = r
	}
	update := func(p *page) {
		if p != nil && readtarget.SameRepository(p.repo, r) {
			p.installPageState(p.withRepo(r))
		}
	}
	for _, p := range s.pages.All() {
		update(p)
	}
	for _, main := range s.workPages {
		update(main)
	}
}

// Install visible order and remembered mains as a single navigation snapshot.
// Keeping the same live selected page preserves its continuous selection.
func (s *session) installSourcePages(pages []*page, active int, mains map[string]*page) {
	s.pages.Install(pages, active)
	s.workPages = mains
	s.workPages[s.repo.Path] = pages[0]
}

func (a *App) selectRepository(s *session) {
	a.sessions.Select(s)
}

func (a *App) installRepositoryOrder(order []*session, active *session) {
	a.sessions.Install(order, slices.Index(order, active))
	a.releaseRemovedExternalOwner()
}

// Recovered placeholders retain their order. A live duplicate contributes
// its open pages and worktree registry before the final selection is installed.
func (a *App) installSessionState(s *session, path string, restoring, activate bool) {
	previous := a.current()
	a.initializeSessionReadingOptions(s)
	a.finishStartupPaths(path, s.repo.Location())
	var order []*session
	replaced := false
	for _, old := range a.sessions.All() {
		switch {
		case !replaced && old.unavailable.Present() && (old.repo.Location() == path || old.repo.Location() == s.repo.Location()):
			order = append(order, s)
			replaced = true
		case restoring && !old.unavailable.Present() && old.repo.Identity() == s.repo.Identity():
			if s.workPages == nil {
				s.workPages = map[string]*page{s.repo.Path: s.pages.At(0)}
			}
			for key, p := range old.workPages {
				if s.workPages[key] == nil {
					s.workPages[key] = p
				}
			}
			if old.repo.Path != s.repo.Path && s.workPages[old.repo.Path] == nil && old.pages.Len() > 0 {
				s.workPages[old.repo.Path] = old.pages.At(0)
			}
			if old.pages.Len() > 1 {
				s.pages.Append(old.pages.Snapshot()[1:]...)
			}
			s.inheritVisits(old)
		default:
			order = append(order, old)
		}
	}
	if !replaced {
		order = append(order, s)
	}
	if activate || !slices.Contains(order, previous) {
		previous = s
	}
	a.installRepositoryOrder(order, previous)
}

func preserveMergedReading(s, old *session) {
	if old.pages.Len() > 0 {
		s.installWorktreeMain(old.repo, old.pages.At(0), false)
		s.pages.Select(old.current())
	}
}
