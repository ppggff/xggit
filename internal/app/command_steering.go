package app

// Cross-feature coordination. Only foreground admission can change which command controls
// page navigation.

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
	if staysOnPage(e) && !a.inFront(owner, e.Kernel.Guard.Owner.PageID) {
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
	alone := staysInRepository(e)
	if cancelOf(e) == nil && clipboardOf(e) == nil && exportOf(e) == nil && auxiliaryOf(e) == nil && !e.ApplicationControl && !featureAlone(e) {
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
				if v.change.Activates() {
					affected = affected || s == a.current()
				}
				if !affected {
					continue
				}
			}
			if s.undoRun.cancel != nil {
				s.undoRun.cancel()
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

// staysInRepository reports a command that changes what is kept for one
// repository, or how one of its pages is read. It leaves the undo of the others
// alone.
func staysInRepository(e *cmdexec.Execution) bool {
	d, ok := findCommand(e.Result.CommandID)
	return ok && d.contract.state == feature.StateRepositoryPreferences || staysOnPage(e)
}

// staysOnPage reports a feature's command that changes how a page is read and
// opens no other one.
func staysOnPage(e *cmdexec.Execution) bool {
	d, ok := findCommand(e.Result.CommandID)
	// A selection may lead to a new comparison. A page read coordinates
	// its own activation and undo scope, even for a feature-owned command.
	return ok && d.page && d.admission != feature.AdmitForeground && (d.contract.state == stateHistory || d.contract.state == stateTabLayout) &&
		locateOf(e) == nil && selectionOf(e) == nil && lifecycleOf(e) == nil
}

func (a *App) inFront(s *session, page string) bool {
	return s != nil && a.current() == s && s.current() != nil && s.current().ID() == page
}
