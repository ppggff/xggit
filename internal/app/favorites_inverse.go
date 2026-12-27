package app

// Cross-feature coordination. Bind bookmark inverses to the current repository and durable
// preferences.

import (
	"fmt"
	"maps"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/undo"
	"xggit/internal/operation"
)

type favoriteInverse struct{ favorites.Inverse }

func (r favoriteInverse) ready(a *App, s *session, c undoCommand, redo bool) string {
	return r.Blocked(a.prefs.Stars[s.repo.Identity()], c.bookmark, c.wasStarred, redo)
}
func (favoriteInverse) target(a *App, s *session, c undoCommand, t *cmdkernel.Target) {
	favorites.FavoriteFact.Set(t, favorites.Describe(a.prefs.Stars[s.repo.Identity()], c.bookmark))
	undo.UndoFact.In(*t).StateKey = favorites.FavoriteFact.In(*t).Key
}
func (r favoriteInverse) prepareInverse(_ *App, v *undoReplayIntent) (inversePlan, error) {
	v.page = v.owner.pages.At(0)
	v.repositoryOnly = true
	return r, nil
}
func (r favoriteInverse) applyInverse(a *App, e *cmdexec.Execution, v *undoReplayIntent) error {
	if err := e.Kernel.RequireEffects(undo.Applied(v.redo)); err != nil {
		return err
	}
	s, c := v.owner, v.command
	xs, ok := r.Restore(a.prefs.Stars[s.repo.Identity()], c.bookmark, c.wasStarred, v.redo, c.starIndex)
	if !ok {
		return fmt.Errorf("收藏已变化，无法恢复此操作")
	}
	stored := a.prefs
	stored.Stars = maps.Clone(a.prefs.Stars)
	stored.Stars[s.repo.Identity()] = xs
	if err := a.persistUndoFavorite(e, stored); err != nil {
		return err
	}
	after := v.before.Clone()
	favorites.FavoriteFact.Set(&after, favorites.Describe(xs, c.bookmark))
	undo.UndoFact.In(after).StateKey = favorites.FavoriteFact.In(after).Key
	return a.commitInverse(e, v, after, func() { a.installFavoriteLists(stored.Stars) })
}

// The settings file and inverse stack form a recoverable pair. A pending
// snapshot stores values only; restart never invokes this handler or any task.
func (a *App) persistUndoFavorite(e *cmdexec.Execution, stored prefs) error {
	v := undoOf(e)
	if v == nil || a.resume != v.workspace || a.resume == nil || a.resume.store != v.store {
		return fmt.Errorf("原逆向存储已变化")
	}
	pair, err := a.preparePairedPreferenceSnapshot(stored)
	if err != nil {
		return err
	}
	index := a.sessions.IndexOf(v.owner)
	if index < 0 || index >= len(pair.after.Sessions) {
		return fmt.Errorf("original inverse session missing from snapshot")
	}
	c := v.command
	if c.id == "" {
		if v.outputID == "" {
			v.outputID = operation.Token()
		}
		c.id = v.outputID
	}
	c.latest = nil // A not-yet-published receipt is never invented for recovery.
	next := &pair.after.Sessions[index]
	if v.redo {
		next.Redo = next.Redo[:len(next.Redo)-1]
		next.Undo = append(next.Undo, savedUndoFrom(c))
	} else {
		next.Undo = next.Undo[:len(next.Undo)-1]
		next.Redo = append(next.Redo, savedUndoFrom(c))
	}
	markPairedSequenceEffect(&pair.after, e.Result)
	return a.writePairedPreferenceSnapshot(pair)
}
