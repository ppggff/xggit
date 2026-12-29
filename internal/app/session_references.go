package app

// Cross-feature coordination. Coordinate reference lookup and visible commit badges with the
// session's current snapshot.

import (
	"xggit/internal/feature/sidebar"
	"xggit/internal/historyrow"
	"xggit/internal/refname"
)

func (s *session) referenceLookup() *sidebar.ReferenceCache {
	s.references.Refresh(s.refs, s.worktrees)
	return &s.references
}

func (s *session) head() refname.Head {
	return refname.Head{Path: s.repo.Path, Branch: s.repo.Branch, OID: s.repo.Head}
}

func visibleCommitBadges(s *session, doc historyrow.Document) map[string][]refname.Badge {
	return s.referenceLookup().VisibleBadges(s.head(), doc.Count(), func(oid string) bool {
		_, ok := doc.Index(oid)
		return ok
	})
}

func commitRowBadges(s *session, oid string) []refname.Badge {
	return s.referenceLookup().Badges(s.head(), oid)
}
