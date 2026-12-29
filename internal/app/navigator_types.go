package app

// Cross-feature coordination. Only the application interprets the opaque session and page
// keys carried by the navigator.

import (
	"xggit/internal/feature/navigator"
	"xggit/internal/gitread"
)

type navCandidate = navigator.Candidate[*session, *page]
type navMatch = navigator.Match[*session, *page]
type navigatorCommitSource = navigator.CommitSource[*session, *page]
type navigatorState = navigator.Model[*session, *page]
type navigatorSource = navigator.Source[*session, *page]

const navigatorVisibleLimit = navigator.VisibleLimit

func navigatorContext(s *session) navigator.Context[*session] {
	return navigator.ContextFor(s, func(owner *session) (*gitread.Repo, bool) { return owner.repo, owner.unavailable.Present() })
}
