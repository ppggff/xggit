package app

// Cross-feature coordination. Bind a closed-page inverse to the saved workspace and its
// eligible restoration target.

import (
	"reflect"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/undo"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
)

type closedPageInverse struct{ workspace.ClosedPage }

func (r closedPageInverse) valid(c undoCommand, execute bool) bool {
	return c.closed != nil && r.Valid(c.pageID, c.closed.PageID, c.index, execute)
}
func sameClosedPage(a, b savedPage) bool {
	sidebar := sameSidebarIntent(a.Sidebar, b.Sidebar)
	query := reflect.DeepEqual(a.Query.Tips, b.Query.Tips) && reflect.DeepEqual(filterQuery(a.Query), filterQuery(b.Query))
	return workspace.SamePage(encodeAppSavedPage(a), encodeAppSavedPage(b), sidebar, query)
}
func (r closedPageInverse) ready(_ *App, s *session, c undoCommand, redo bool) string {
	p := findUndoPage(s, c.pageID)
	active := redo && p != nil && s.pages.IndexOf(p) > 0 && s.current() == p
	return r.Blocked(redo, p != nil, active, active && sameClosedPage(pageSnapshot(p), *c.closed))
}
func (closedPageInverse) target(a *App, s *session, c undoCommand, t *cmdkernel.Target) {
	workspace.WorkspaceFact.Set(t, a.workspaceTabs(s).value(a, s, findUndoPage(s, c.pageID)))
	undo.UndoFact.In(*t).StateKey = cmdkernel.Key(workspace.WorkspaceFact.In(*t).PageOpen)
}
func (r closedPageInverse) prepareInverse(_ *App, v *undoReplayIntent) (inversePlan, error) {
	v.watchFocus = true
	if v.redo {
		v.page = findUndoPage(v.owner, v.command.pageID)
		return r, nil
	}
	saved, err := cloneCatalogPageReading(*v.command.closed)
	if err != nil {
		return nil, err
	}
	repo := gitread.Placeholder(saved.Path)
	repo.Common, repo.Endpoint = v.owner.repo.Common, v.owner.repo.Endpoint
	v.page = newPage(repo, saved.Title, saved.Kind)
	applyPageInputs(v.page, saved)
	v.page.awaitRestore(&saved)
	v.creating, v.reads = true, true
	return r, nil
}
func (closedPageInverse) applyInverse(a *App, e *cmdexec.Execution, v *undoReplayIntent) error {
	s, p := v.owner, v.page
	after := v.before.Clone()
	next := a.workspaceTabs(s)
	if v.redo {
		next = next.closePage(p)
	} else {
		next = next.reopenPage(p, v.command.index)
	}
	workspace.WorkspaceFact.Set(&after, next.value(a, s, p))
	undo.UndoFact.In(after).StateKey = cmdkernel.Key(workspace.WorkspaceFact.In(after).PageOpen)
	return a.commitInverse(e, v, after, func() {
		if v.redo {
			a.retirePage(s, p)
		}
		next.install(a)
	})
}
