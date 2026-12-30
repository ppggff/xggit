package app

// Cross-feature coordination. Bind a closed-page inverse to the saved workspace and its
// eligible restoration target.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/undo"
	"xggit/internal/feature/workspace"
)

type closedPageInverse struct{ workspace.ClosedPage }

func (r closedPageInverse) ValidEntry(c undoCommand, execute bool) bool {
	return workspace.ValidClosed(c.PageID, c.Closed, c.Index, execute, func(v *savedPage) string { return v.PageID })
}
func sameClosedPage(a, b savedPage) bool {
	sameSidebar := sidebar.SameIntent(a.Sidebar, b.Sidebar)
	query := history.SamePageQuery(a.Query, b.Query)
	return workspace.SamePage(checkpoints.page.Encoded(a), checkpoints.page.Encoded(b), sameSidebar, query)
}
func (r closedPageInverse) ready(_ *App, s *session, c undoCommand, redo bool) string {
	p := findUndoPage(s, c.PageID)
	active := redo && p != nil && s.pages.IndexOf(p) > 0 && s.current() == p
	return r.Blocked(redo, p != nil, active, active && sameClosedPage(pageSnapshot(p), *c.Closed))
}
func (closedPageInverse) target(a *App, s *session, c undoCommand, t *cmdkernel.Target) {
	feature.WorkspaceFact.Set(t, a.workspaceTabs(s).value(a, s, findUndoPage(s, c.PageID)))
	undo.UndoFact.In(*t).StateKey = cmdkernel.Key(feature.WorkspaceFact.In(*t).PageOpen)
}
func (r closedPageInverse) prepareInverse(_ *App, v *undoReplayIntent) (inversePlan, error) {
	v.watchFocus = true
	saved, err := workspace.Reopening(v.redo, v.command.Closed, cloneCatalogPageReading)
	if err != nil {
		return nil, err
	}
	if saved == nil {
		v.page = findUndoPage(v.owner, v.command.PageID)
		return r, nil
	}
	repo := workspace.PageRepository(saved.Path, v.owner.repo)
	v.page = newPage(repo, saved.Title, saved.Kind)
	applyPageInputs(v.page, *saved)
	v.page.awaitRestore(saved)
	v.creating, v.reads = true, true
	return r, nil
}
func (closedPageInverse) applyInverse(a *App, e *cmdexec.Execution, v *undoReplayIntent) error {
	s, p := v.owner, v.page
	after := v.before.Clone()
	next := workspaceTabs{a.sessions, s, workspace.Inverse(s.pages, v.redo, p, v.command.Index)}
	feature.WorkspaceFact.Set(&after, next.value(a, s, p))
	undo.UndoFact.In(after).StateKey = cmdkernel.Key(feature.WorkspaceFact.In(after).PageOpen)
	return a.commitInverse(e, v, after, func() {
		if v.redo {
			a.retirePage(s, p)
		}
		next.install(a)
	})
}
