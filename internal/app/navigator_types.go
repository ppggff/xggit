package app

// Cross-feature coordination. Only the application interprets the opaque session and page
// keys carried by the navigator.

import (
	"xggit/internal/feature/navigator"
)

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
