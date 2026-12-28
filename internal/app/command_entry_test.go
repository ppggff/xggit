package app

import (
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
)

// These fixture helpers submit the same formal requests as product controls.
// Each caller still checks its actual state/payload/recovery behavior.
func toggleFavoriteForTest(t *testing.T, a *App, s *session, b bookmark.Bookmark) {
	t.Helper()
	ensureUndoStorage(t, a)
	r := a.ExecuteUICommand(a.pageExportRequest("favorite.set", referenceMenuInput{Repository: a.repositoryCommandKey(s), Kind: b.Kind, Target: b.Target, Path: b.Path, Name: b.Label, Enabled: cmdexec.Bool(bookmark.Index(a.prefs.Stars[s.repo.Identity()], b) < 0)}))
	if r.Status != "completed" {
		t.Fatal("formal favorite failed", r.Status, r.Error)
	}
}
func closePageForTest(t *testing.T, a *App, s *session) {
	t.Helper()
	r := a.ExecuteUICommand(a.pageExportRequest("page.close", cmdexec.Address{Repository: a.repositoryCommandKey(s), Page: s.current().ID()}))
	if r.Status != "completed" {
		t.Fatal("formal page close failed", r.Status, r.Error)
	}
}
func closeRepositoryForTest(t *testing.T, a *App) {
	t.Helper()
	r := a.ExecuteUICommand(a.pageExportRequest("repo.close", cmdexec.Address{Repository: a.repositoryCommandKey(a.current())}))
	if r.Status != "completed" {
		t.Fatal("formal repository close failed", r.Status, r.Error)
	}
}
