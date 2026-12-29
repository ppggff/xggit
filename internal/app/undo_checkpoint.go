package app

// Cross-feature coordination. Rebind saved inverse groups and their receipt identities to
// each restored session.

import (
	"xggit/internal/feature/undo"
	"xggit/internal/workspacesnapshot"
)

func captureSessionUndo(s *session, v *savedSession) {
	stacks := s.undo.Save()
	v.Undo, v.Redo = undo.SaveEntries(stacks.Undo), undo.SaveEntries(stacks.Redo)
}

func installSessionUndo(s *session, v *savedSession) {
	s.undo = undo.FromStacks[undoCommand](loadUndo(v.Undo), loadUndo(v.Redo)).Normalized()
}

func encodeSessionUndo(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.Undo = undo.EncodeStack[undoCodec](v.Undo)
	out.Redo = undo.EncodeStack[undoCodec](v.Redo)
}

func decodeSessionUndo(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.Undo = undo.DecodeStack[undoCodec, filterState, savedPage](v.Undo)
	out.Redo = undo.DecodeStack[undoCodec, filterState, savedPage](v.Redo)
}

// The candidate is detached. Saving it cannot advance the live stacks or
// claim that an inverse receipt already exists.
func (s *session) capturePendingUndo(next *savedSession, cmd undoCommand) {
	candidate := &session{undo: undo.FromStacks[undoCommand](loadUndo(next.Undo), loadUndo(next.Redo)), undoRun: undoRuntime{progress: s.undoRun.progress.ForCheckpoint()}}
	candidate.pushUndo(cmd)
	stacks := candidate.undo.Save()
	next.Undo, next.Redo = undo.SaveEntries(stacks.Undo), undo.SaveEntries(stacks.Redo)
}
