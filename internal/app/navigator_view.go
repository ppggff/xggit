package app

// Cross-feature coordination. Supply live history and worktree details to the navigator.

import (
	"xggit/internal/feature/navigator"
	"xggit/internal/gitread"
)

func (a *App) navigatorSubtitle(v navCandidate, context *session) string {
	return v.Subtitle(context, navigator.SubtitleSource[*session, *page]{
		Repository: func(s *session) string { return repoName(s) + " · " + s.repo.Path },
		Worktrees:  func(s *session) []gitread.Worktree { return s.worktrees }, Refs: candidateReferences,
		Visibility: func(s *session, target string) (bool, bool, bool) {
			p := s.current()
			return p.timeline.Excludes(target), p.timeline.IncludedCount() > 0, p.timeline.Includes(target)
		},
		Page: func(p *page) (string, string, string, string) {
			return p.CurrentPath(), p.timeline.Criteria().Path, p.SourceRevision(), p.CommitID()
		},
		Short: a.short, Text: a.tr,
	})
}
