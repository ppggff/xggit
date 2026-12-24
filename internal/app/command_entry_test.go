package app

import "xggit/internal/cmdexec"

import "testing"

// These fixture helpers submit the same formal requests as product controls.
// Each caller still checks its actual state/payload/recovery behavior.
func toggleFavoriteForTest(t *testing.T, a *App, s *session, b Bookmark) {
	t.Helper()
	ensureUndoStorage(t, a)
	r := a.ExecuteUICommand(a.pageExportRequest("favorite.set", cmdexec.Args{Repository: a.repositoryCommandKey(s), Kind: b.Kind, Target: b.Target, Path: b.Path, Name: b.Label, Enabled: cmdexec.Bool(bookmarkIndex(a.prefs.Stars[s.repo.Identity()], b) < 0)}))
	if r.Status != "completed" {
		t.Fatal("formal favorite failed", r.Status, r.Error)
	}
}
func closePageForTest(t *testing.T, a *App, s *session) {
	t.Helper()
	r := a.ExecuteUICommand(a.pageExportRequest("page.close", cmdexec.Args{Repository: a.repositoryCommandKey(s), Page: s.current().id}))
	if r.Status != "completed" {
		t.Fatal("formal page close failed", r.Status, r.Error)
	}
}
func closeRepositoryForTest(t *testing.T, a *App) {
	t.Helper()
	r := a.ExecuteUICommand(a.pageExportRequest("repo.close", cmdexec.Args{Repository: a.repositoryCommandKey(a.current())}))
	if r.Status != "completed" {
		t.Fatal("formal repository close failed", r.Status, r.Error)
	}
}
