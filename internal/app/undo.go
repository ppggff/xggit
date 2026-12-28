package app

// Cross-feature coordination. Connect the repository undo stack to live pages and
// feature-specific inverse actions.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/undo"
	"xggit/internal/operation"
)

// These commands are created only from live UI state. Persisted activity records
// are descriptive data, never executable undo instructions.
const undoCapacity = undo.Capacity

type undoHistory = undo.State[undoCommand]

// Only the UI thread owns the in-flight execution. These fields never
// participate in restoration or determine which records can be replayed.
type undoRuntime struct {
	busy       bool
	cancel     func()
	notice     string
	current    *undoReplayIntent
	generation uint64
}

func (s *session) pushUndo(cmd undoCommand) bool {
	if s.undoRun.busy {
		return false
	}
	if cmd.ID == "" {
		cmd.ID = operation.Token()
	}
	var accepted bool
	s.undo, accepted = s.undo.Push(cmd)
	s.undoRun.notice = ""
	if !accepted {
		s.undoRun.notice = "此操作状态过大，未加入撤销历史"
	}
	return accepted
}

func (a *App) undoReady(s *session, redo bool) (undoCommand, string) {
	if s == nil || s.repo == nil {
		return undoCommand{}, "没有可撤销的操作"
	}
	cmd, action, reason := undo.Ready(s.undo, redo, s.undoRun.busy, func(kind string) (inverseAction, bool) { return inverseRegistry.Lookup(kind) })
	if reason != "" {
		return cmd, reason
	}
	return cmd, action.ready(a, s, cmd, redo)
}
func findUndoPage(s *session, id string) *page {
	for _, p := range s.pages.All() {
		if p.ID() == id {
			return p
		}
	}
	return nil
}

// The owning feature recognizes the endpoint and supplies a prepared
// publication. No caller can substitute a log effect for an inverse payload.
type inverseAction interface {
	feature.Inverse
	ready(*App, *session, undoCommand, bool) string
	target(*App, *session, undoCommand, *cmdkernel.Target)
	prepareInverse(*App, *undoReplayIntent) (inversePlan, error)
}
type inversePlan interface {
	applyInverse(*App, *cmdexec.Execution, *undoReplayIntent) error
}

func (s *session) sealUndoGroup(entries []string, group undo.Group) {
	s.undo = s.undo.Seal(entries, group)
}

func (s *session) bindUndoRead(p *page) {
	s.undoRun.cancel = func() { p.stopPrimaryRead() }
}
