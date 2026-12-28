package undo

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func encodeEntry[C Codec[F, P], F, P any](v Stored[F, P]) workspacesnapshot.AppSavedUndo {
	var codec C
	var out workspacesnapshot.AppSavedUndo
	out.Group = workspacecodec.Pointer(v.Group, encodeGroup)
	out.ID = v.ID
	out.Origin = workspacecodec.Pointer(v.Origin, encodeReference)
	out.Latest = workspacecodec.Pointer(v.Latest, encodeReference)
	out.Kind = v.Kind
	out.PageID = v.PageID
	out.Worktree = v.Worktree
	out.Before = codec.EncodeFilter(v.Before)
	out.After = codec.EncodeFilter(v.After)
	out.Bookmark = workspacecodec.EncodeBookmark(v.Bookmark)
	out.WasStarred = v.WasStarred
	out.StarIndex = v.StarIndex
	out.Closed = codec.EncodePage(v.Closed)
	out.Index = v.Index
	return out
}

func decodeEntry[C Codec[F, P], F, P any](v workspacesnapshot.AppSavedUndo) Stored[F, P] {
	var codec C
	var out Stored[F, P]
	out.Group = workspacecodec.Pointer(v.Group, decodeGroup)
	out.ID = v.ID
	out.Origin = workspacecodec.Pointer(v.Origin, decodeReference)
	out.Latest = workspacecodec.Pointer(v.Latest, decodeReference)
	out.Kind = v.Kind
	out.PageID = v.PageID
	out.Worktree = v.Worktree
	out.Before = codec.DecodeFilter(v.Before)
	out.After = codec.DecodeFilter(v.After)
	out.Bookmark = workspacecodec.DecodeBookmark(v.Bookmark)
	out.WasStarred = v.WasStarred
	out.StarIndex = v.StarIndex
	out.Closed = codec.DecodePage(v.Closed)
	out.Index = v.Index
	return out
}

func encodeGroup(v Group) workspacesnapshot.AppUndoGroup {
	var out workspacesnapshot.AppUndoGroup
	out.Root = v.Root
	out.Definition = v.Definition
	out.Revision = v.Revision
	out.Name = v.Name
	out.Count = v.Count
	return out
}

func decodeGroup(v workspacesnapshot.AppUndoGroup) Group {
	var out Group
	out.Root = v.Root
	out.Definition = v.Definition
	out.Revision = v.Revision
	out.Name = v.Name
	out.Count = v.Count
	return out
}

func encodeReference(v Reference) workspacesnapshot.AppUndoReceiptReference {
	var out workspacesnapshot.AppUndoReceiptReference
	out.Version = v.Version
	out.OperationID = v.OperationID
	out.ExecutionID = v.ExecutionID
	out.CommandID = v.CommandID
	out.Sequence = v.Sequence
	out.Effect = v.Effect
	out.Token = encodeToken(v.Token)
	out.PayloadKey = v.PayloadKey
	return out
}

func decodeReference(v workspacesnapshot.AppUndoReceiptReference) Reference {
	var out Reference
	out.Version = v.Version
	out.OperationID = v.OperationID
	out.ExecutionID = v.ExecutionID
	out.CommandID = v.CommandID
	out.Sequence = v.Sequence
	out.Effect = v.Effect
	out.Token = decodeToken(v.Token)
	out.PayloadKey = v.PayloadKey
	return out
}

func encodeToken(v cmdkernel.StateToken) workspacesnapshot.AppUIStateToken {
	var out workspacesnapshot.AppUIStateToken
	out.Run = v.Run
	out.Revision = v.Revision
	return out
}

func decodeToken(v workspacesnapshot.AppUIStateToken) cmdkernel.StateToken {
	var out cmdkernel.StateToken
	out.Run = v.Run
	out.Revision = v.Revision
	return out
}
func EncodeStack[C Codec[F, P], F, P any](v []Stored[F, P]) []workspacesnapshot.AppSavedUndo {
	return workspacecodec.Slice(v, encodeEntry[C, F, P])
}
func DecodeStack[C Codec[F, P], F, P any](v []workspacesnapshot.AppSavedUndo) []Stored[F, P] {
	return workspacecodec.Slice(v, decodeEntry[C, F, P])
}
