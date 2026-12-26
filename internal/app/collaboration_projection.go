package app

import "xggit/internal/feature/discussion"

// Cross-feature coordination. The session owns a replaceable projection.
// Every page uses fresh drafts and grants, including failed local saves.
type collaborationProjection = discussion.Projection
type collaborationListCache = discussion.ListCache
type collaborationRowsCache = discussion.RowsCache
type collaborationIndex = discussion.BranchIndex
type todoFindCache = discussion.FindCache

func (a *App) collaborationViewState(s *session) (discussion.Published, *discussion.Projection) {
	state, projection := discussion.Current(s.collaborationProjection, a.collaboration.store, a.collaborationSpace(s), a.collaboration.local)
	s.collaborationProjection = projection
	return state, projection
}
