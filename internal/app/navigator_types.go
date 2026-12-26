package app

import (
	"path/filepath"
	"xggit/internal/feature/navigator"
)

// Cross-feature coordination. Only the application interprets the opaque
// session and page keys carried by the navigator.
type navCandidate = navigator.Candidate[*session, *page]
type navMatch = navigator.Match[*session, *page]
type navigatorCommitSource = navigator.CommitSource[*session, *page]
type navigatorState = navigator.Model[*session, *page]
type navigatorSource = navigator.Source[*session, *page]

const navigatorVisibleLimit = navigator.VisibleLimit

func navID(parts ...string) string { return navigator.ID(parts...) }
func navigatorContext(s *session) navigator.Context[*session] {
	if s == nil {
		return navigator.Context[*session]{}
	}
	return navigator.Context[*session]{Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path, Unavailable: s.unavailable.Present()}
}
func repoName(s *session) string {
	if s.displayName != "" {
		return s.displayName
	}
	if s.unavailable.Present() {
		name := filepath.Base(s.repo.Path)
		if s.repo.Endpoint.Host != "" {
			name += " · " + s.repo.Endpoint.Host
		}
		return name
	}
	name := filepath.Base(s.repo.Common)
	if name == ".git" {
		name = filepath.Base(filepath.Dir(s.repo.Common))
	}
	if s.repo.Endpoint.Host != "" {
		name += " · " + s.repo.Endpoint.Host
	}
	return name
}
