package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

// domainOwnerOf returns the repository a command was prepared for, or the one it
// has moved to since.
func domainOwnerOf(e *cmdexec.Execution) *session { return cmdexec.ValueOf[session](e) }

func (a *App) prepareCommandSteering(e *cmdexec.Execution, kind string, owner *session) {
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || a.commands.active != e {
		return
	}
	// Admission owns steering. Background continuations never reenter this
	// coordinator and cannot veto their original requested navigation.
	steering := workspaceOf(e) == nil
	if lifecycleOf(e) != nil && lifecycleOf(e).owner != nil && !lifecycleOf(e).activate {
		steering = false
	}
	if steering {
		switch kind {
		case "retry-query", "select-commit", "compare-commits", "select-file", "filter", "scope", "search", "replay-search", "search-navigation", "undo", "redo", "locate", "refresh", "switch-page", "close-page", "switch-repository", "switch-worktree", "navigate-history", "open-file", "open-working", "open-stash", "new-search-tab", "new-revision-tab":
			cancelResultOpen(owner)
			a.retireFixedFileSource(owner, e)
		case "open-repository":
			cancelResultOpen(a.current())
			a.retireFixedFileSource(a.current(), e)
		}
	}
	// Copy and export observe fixed data and must not steer or roll back reads.
	alone := keepsForRepository(e.Result.CommandID)
	if cancelOf(e) == nil && clipboardOf(e) == nil && exportOf(e) == nil && auxiliaryOf(e) == nil && !e.ApplicationControl && !featureAlone(e.Result.CommandID) {
		for _, s := range a.sessions.All() {
			if alone && s != owner {
				continue
			}
			if lifecycleOf(e) != nil && !lifecycleOf(e).application && s != lifecycleOf(e).owner {
				continue
			}
			if workspaceOf(e) != nil {
				v := workspaceOf(e)
				affected := s == v.owner
				if v.id == "repo.activate" || v.id == "page.activate" {
					affected = affected || s == a.current()
				}
				if !affected {
					continue
				}
			}
			if s.undo.cancel != nil {
				s.undo.cancel()
			}
		}
	}
}

func (a *App) prepareCommandInvocation(e *cmdexec.Execution, kind string, owner *session) {
	e.OperationKind = kind
	e.Attach(owner)
	terminal := e.Kernel.OnTerminal
	e.Kernel.OnTerminal = func() {
		if terminal != nil {
			terminal()
		}
		e.OperationKind = ""
		cmdexec.Detach[session](e)
	}
}

// The domain binding changes independently of whether recording is enabled.
func (a *App) bindCommandRepository(s *session) {
	e := a.commands.active
	if e == nil || s == nil || s.repo == nil {
		return
	}
	e.Attach(s)
	a.recordCommandRepository(e, s)
}

// keepsForRepository reports a command that changes what is kept for one
// repository, so it leaves the undo of the others alone.
func keepsForRepository(id string) bool {
	d, ok := findCommand(id)
	return ok && d.contract.state == feature.StateRepositoryPreferences
}
