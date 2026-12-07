package app

func (a *App) prepareCommandSteering(e *uiCommandExecution, kind string, owner *session) {
	if e == nil || e.kernel == nil || !e.kernel.running() || a.commands.active != e {
		return
	}
	// Admission owns steering. Background continuations never reenter this
	// coordinator and cannot veto their original requested navigation.
	steering := e.workspace == nil
	if e.lifecycle != nil && e.lifecycle.owner != nil && !e.lifecycle.activate {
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
	if e.cancel == nil && e.clipboard == nil && e.export == nil && e.auxiliary == nil && !e.applicationControl {
		for _, s := range a.sessions.All() {
			if e.preferences != nil && s != e.preferences.owner {
				continue
			}
			if e.lifecycle != nil && !e.lifecycle.application && s != e.lifecycle.owner {
				continue
			}
			if e.workspace != nil {
				v := e.workspace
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

func (a *App) prepareCommandInvocation(e *uiCommandExecution, kind string, owner *session) {
	e.operationKind = kind
	if e.lifecycle != nil && e.lifecycle.origin != nil {
		e.filterReferences = captureFilterReferences(e.lifecycle.origin)
	} else if owner != nil {
		e.filterReferences = captureFilterReferences(owner.current())
	}
	e.domainOwner = owner
	terminal := e.kernel.onTerminal
	e.kernel.onTerminal = func() {
		if terminal != nil {
			terminal()
		}
		e.operationKind = ""
		e.filterReferences = nil
		e.domainOwner = nil
	}
}

// The domain binding changes independently of whether recording is enabled.
func (a *App) bindCommandRepository(s *session) {
	e := a.commands.active
	if e == nil || s == nil || s.repo == nil {
		return
	}
	e.domainOwner = s
	a.recordCommandRepository(e, s)
}
