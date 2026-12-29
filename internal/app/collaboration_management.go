package app

// Cross-feature coordination. A management command can outlive any page. Once the store
// accepted a discard, close matching editors in all sources.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func (a *App) applyPagelessCollaboration(e *cmdexec.Execution, v *collaborationIntent) error {
	if !e.Kernel.Running() {
		return cmdkernel.ErrClosed
	}
	effect, err := v.change.Commit(v.change.Target())
	if err != nil {
		return err
	}
	err = e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{effect}, func() cmdkernel.StateToken {
		applied := v.change.AppliedWithoutPage(a.noteManager, a.collaboration.local)
		a.noteManager, a.collaboration.local = applied.Management, applied.Local
		a.discussionWorkspaces().Discarded(applied, func(q *page) string { return q.notes.Editing() }, func(q *page) { q.finishEditor("") })
		return a.uiStateToken()
	})
	if err == nil {
		e.Result.Data = v.change.Data()
	}
	return err
}
