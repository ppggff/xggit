package app

// Cross-feature coordination. Only foreground admission can change which command controls
// page navigation.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/workspace"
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

	scope := commandScope(e)
	plan := workspace.Steering[*session]{Scope: scope, Owner: owner, Background: scope.Page && !a.inFront(owner, e.Kernel.Guard.Owner.PageID)}
	if v := lifecycleOf(e); v != nil {
		plan.LocalRead, plan.ReadOwner = !v.application, v.owner
		plan.Background = plan.Background || v.owner != nil && !v.activate
	}
	if v := workspaceOf(e); v != nil {
		plan.Workspace, plan.WorkspaceOwner, plan.Activates = true, v.owner, v.change.Activates()
	}
	if target, ok := plan.Replaces(kind, a.current()); ok {
		cancelResultOpen(target)
		a.retireFixedFileSource(target, e)
	}
	// Copy and export observe fixed data and do not interrupt inverse work.
	if cancelOf(e) != nil || clipboardOf(e) != nil || exportOf(e) != nil || auxiliaryOf(e) != nil || e.ApplicationControl {
		return
	}
	for _, s := range a.sessions.All() {
		if plan.AffectsUndo(s, a.current()) && s.undoRun.cancel != nil {
			s.undoRun.cancel()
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

func commandScope(e *cmdexec.Execution) workspace.CommandScope {
	d, ok := findCommand(e.Result.CommandID)
	return workspace.CommandContext{Known: ok, NeedsRepository: d.repository, NeedsPage: d.page, Interrupt: d.target.Interrupt, Admission: d.admission,
		Locate: locateOf(e) != nil, Selection: selectionOf(e) != nil, Lifecycle: lifecycleOf(e) != nil, Workspace: workspaceOf(e) != nil}.Scope()
}

func (a *App) inFront(s *session, page string) bool {
	return s != nil && a.current() == s && s.current() != nil && s.current().ID() == page
}
