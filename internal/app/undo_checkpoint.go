package app

// Cross-feature coordination. Rebind saved inverse groups and their receipt identities to
// each restored session.

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureSessionUndo(s *session, v *savedSession) {
	stacks := s.undo.Save()
	v.Undo, v.Redo = saveUndo(stacks.Undo), saveUndo(stacks.Redo)
}

func installSessionUndo(s *session, v *savedSession) {
	s.undo = restoredUndoHistory(loadUndo(v.Undo), loadUndo(v.Redo)).Normalized()
}

func encodeSessionUndo(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.Undo = workspacecodec.Slice(v.Undo, encodeAppSavedUndo)
	out.Redo = workspacecodec.Slice(v.Redo, encodeAppSavedUndo)
}

func decodeSessionUndo(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.Undo = workspacecodec.Slice(v.Undo, decodeAppSavedUndo)
	out.Redo = workspacecodec.Slice(v.Redo, decodeAppSavedUndo)
}

func encodeAppSavedUndo(v savedUndo) workspacesnapshot.AppSavedUndo {
	var out workspacesnapshot.AppSavedUndo
	out.Group = workspacecodec.Pointer(v.Group, encodeAppUndoGroup)
	out.ID = v.ID
	out.Origin = workspacecodec.Pointer(v.Origin, encodeAppUndoReceiptReference)
	out.Latest = workspacecodec.Pointer(v.Latest, encodeAppUndoReceiptReference)
	out.Kind = v.Kind
	out.PageID = v.PageID
	out.Worktree = v.Worktree
	out.Before = encodeAppFilterState(v.Before)
	out.After = encodeAppFilterState(v.After)
	out.Bookmark = workspacecodec.EncodeBookmark(v.Bookmark)
	out.WasStarred = v.WasStarred
	out.StarIndex = v.StarIndex
	out.Closed = workspacecodec.Optional(v.Closed, checkpoints.page.Encode)
	out.Index = v.Index
	return out
}

func decodeAppSavedUndo(v workspacesnapshot.AppSavedUndo) savedUndo {
	var out savedUndo
	out.Group = workspacecodec.Pointer(v.Group, decodeAppUndoGroup)
	out.ID = v.ID
	out.Origin = workspacecodec.Pointer(v.Origin, decodeAppUndoReceiptReference)
	out.Latest = workspacecodec.Pointer(v.Latest, decodeAppUndoReceiptReference)
	out.Kind = v.Kind
	out.PageID = v.PageID
	out.Worktree = v.Worktree
	out.Before = decodeAppFilterState(v.Before)
	out.After = decodeAppFilterState(v.After)
	out.Bookmark = workspacecodec.DecodeBookmark(v.Bookmark)
	out.WasStarred = v.WasStarred
	out.StarIndex = v.StarIndex
	out.Closed = workspacecodec.Optional(v.Closed, checkpoints.page.Decode)
	out.Index = v.Index
	return out
}

func encodeAppUndoGroup(v undoGroup) workspacesnapshot.AppUndoGroup {
	var out workspacesnapshot.AppUndoGroup
	out.Root = v.Root
	out.Definition = v.Definition
	out.Revision = v.Revision
	out.Name = v.Name
	out.Count = v.Count
	return out
}

func decodeAppUndoGroup(v workspacesnapshot.AppUndoGroup) undoGroup {
	var out undoGroup
	out.Root = v.Root
	out.Definition = v.Definition
	out.Revision = v.Revision
	out.Name = v.Name
	out.Count = v.Count
	return out
}

func encodeAppUndoReceiptReference(v UndoReceiptReference) workspacesnapshot.AppUndoReceiptReference {
	var out workspacesnapshot.AppUndoReceiptReference
	out.Version = v.Version
	out.OperationID = v.OperationID
	out.ExecutionID = v.ExecutionID
	out.CommandID = v.CommandID
	out.Sequence = v.Sequence
	out.Effect = v.Effect
	out.Token = encodeAppUIStateToken(v.Token)
	out.PayloadKey = v.PayloadKey
	return out
}

func decodeAppUndoReceiptReference(v workspacesnapshot.AppUndoReceiptReference) UndoReceiptReference {
	var out UndoReceiptReference
	out.Version = v.Version
	out.OperationID = v.OperationID
	out.ExecutionID = v.ExecutionID
	out.CommandID = v.CommandID
	out.Sequence = v.Sequence
	out.Effect = v.Effect
	out.Token = decodeAppUIStateToken(v.Token)
	out.PayloadKey = v.PayloadKey
	return out
}

// The candidate is detached. Saving it cannot advance the live stacks or
// claim that an inverse receipt already exists.
func (s *session) capturePendingUndo(next *savedSession, cmd undoCommand) {
	candidate := &session{undo: restoredUndoHistory(loadUndo(next.Undo), loadUndo(next.Redo)), undoRun: undoRuntime{busy: s.undoRun.busy}}
	candidate.pushUndo(cmd)
	stacks := candidate.undo.Save()
	next.Undo, next.Redo = saveUndo(stacks.Undo), saveUndo(stacks.Redo)
}
