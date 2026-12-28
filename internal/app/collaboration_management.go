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
		if applied.DiscardID != "" {
			for _, s := range a.sessions.All() {
				if a.collaborationSpace(s) != applied.DiscardSpace {
					continue
				}
				for _, p := range s.pages.All() {
					if p.notes.Editing() != "" && p.ID()+"/"+p.notes.Editing() == applied.DiscardID {
						p.finishEditor("")
					}
				}
			}
		}
		return a.uiStateToken()
	})
	if err == nil {
		e.Result.Data = v.change.Data()
	}
	return err
}
