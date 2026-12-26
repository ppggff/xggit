package app

// Cross-feature coordination. Bookmark state belongs to the repository.
func (a *App) isStarred(s *session, r sideRow) bool {
	for _, b := range a.prefs.Stars[s.repo.Identity()] {
		if b.Kind == r.Kind && b.Target == r.Target && b.Path == r.Path {
			return true
		}
	}
	return false
}
