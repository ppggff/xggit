package app

// Cross-feature coordination. Connect stored undo entries to their metadata and detached
// feature payloads.

import (
	"xggit/internal/bookmark"
	"xggit/internal/feature/undo"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

// The v2 payload spans the saved page, history input and preferences.
// Neither records nor receipts may lend a mutable slice to a caller.
type undoCommand struct {
	group            *undoGroup
	id               string
	origin, latest   *UndoReceiptReference
	kind             string
	pageID, worktree string
	before, after    filterState
	bookmark         bookmark.Bookmark
	wasStarred       bool
	starIndex        int
	closed           *savedPage
	index            int
}

// The receipt payload key is persisted with workspace v2. Its shape must stay
// independent of new runtime/SDK fields, just like the workspace wire document.
func cmdState(cmd undoCommand) any {
	return struct {
		Kind, PageID, Worktree string
		Before, After          workspacesnapshot.AppFilterState
		Bookmark               workspacesnapshot.AppBookmark
		WasStarred             bool
		StarIndex              int
		Closed                 *workspacesnapshot.AppSavedPage
		Index                  int
	}{cmd.kind, cmd.pageID, cmd.worktree, encodeAppFilterState(cmd.before), encodeAppFilterState(cmd.after), workspacecodec.EncodeBookmark(cmd.bookmark), cmd.wasStarred, cmd.starIndex, workspacecodec.Optional(cmd.closed, checkpoints.page.Encode), cmd.index}
}

func (c undoCommand) Metadata() undo.Metadata {
	return undo.Metadata{ID: c.id, Kind: c.kind, Origin: c.origin, Latest: c.latest, Group: c.group}
}
func (c undoCommand) WithMetadata(m undo.Metadata) undoCommand {
	c.id, c.origin, c.latest, c.group = m.ID, undo.CloneReference(m.Origin), undo.CloneReference(m.Latest), undo.CloneGroup(m.Group)
	return c
}
func (c undoCommand) InversePayload() any { return cmdState(c) }
func (c undoCommand) SavedEntry() any     { return savedUndoFrom(c) }
func (c undoCommand) Detached() undoCommand {
	c = c.WithMetadata(c.Metadata())
	c.before, c.after = c.before.Clone(), c.after.Clone()
	if c.closed != nil {
		v := decodeAppSavedPage(encodeAppSavedPage(*c.closed))
		v.liveViewport = c.closed.liveViewport
		c.closed = &v
	}
	return c
}

func validInverse(rule inverseAction, c undoCommand, execute bool) bool {
	if c.starIndex < 0 || c.index < 0 {
		return false
	}
	if checked, ok := rule.(interface{ valid(undoCommand, bool) bool }); ok {
		return checked.valid(c, execute)
	}
	return true
}

type savedUndo struct {
	Group                  *undoGroup            `json:",omitempty"`
	ID                     string                `json:",omitempty"`
	Origin                 *UndoReceiptReference `json:",omitempty"`
	Latest                 *UndoReceiptReference `json:",omitempty"`
	Kind, PageID, Worktree string
	Before, After          filterState
	Bookmark               bookmark.Bookmark
	WasStarred             bool
	StarIndex              int
	Closed                 *savedPage
	Index                  int
}

func savedUndoFrom(c undoCommand) savedUndo {
	return savedUndo{Group: undo.CloneGroup(c.group), ID: c.id, Origin: undo.CloneReference(c.origin), Latest: undo.CloneReference(c.latest), Kind: c.kind, PageID: c.pageID, Worktree: c.worktree, Before: c.before, After: c.after, Bookmark: c.bookmark, WasStarred: c.wasStarred, StarIndex: c.starIndex, Closed: c.closed, Index: c.index}
}
func saveUndo(xs []undoCommand) []savedUndo {
	var out []savedUndo
	for _, c := range xs {
		out = append(out, savedUndoFrom(c))
	}
	return out
}
func loadUndo(xs []savedUndo) []undoCommand {
	return undo.Decode(xs, func(c savedUndo) (undoCommand, string) {
		v := undoCommand{group: undo.CloneGroup(c.Group), id: c.ID, origin: undo.CloneReference(c.Origin), latest: undo.CloneReference(c.Latest), kind: c.Kind, pageID: c.PageID, worktree: c.Worktree, before: c.Before, after: c.After, bookmark: c.Bookmark, wasStarred: c.WasStarred, starIndex: c.StarIndex, closed: c.Closed, index: c.Index}

		action, ok := inverseRegistry.Lookup(c.Kind)
		if !ok || !validInverse(action, v, false) {
			return undoCommand{}, ""
		}
		return v, action.Origin()
	})
}
