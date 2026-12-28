package app

// Cross-feature coordination. Connect stored undo entries to their metadata and detached
// feature payloads.

import (
	"xggit/internal/feature/history"
	"xggit/internal/feature/undo"
	"xggit/internal/workspacesnapshot"
)

// Only cross-feature values need host bindings. Receipt identity, detached
// copies and stack serialization are owned by the undo feature.
type savedUndo = undo.Stored[filterState, savedPage]
type undoCommand = undo.Candidate[filterState, savedPage, undoCodec]
type undoCodec struct{}

func (undoCodec) EncodeFilter(v filterState) workspacesnapshot.AppFilterState {
	return history.EncodeFilter(v)
}
func (undoCodec) DecodeFilter(v workspacesnapshot.AppFilterState) filterState {
	return history.DecodeFilter(v)
}
func (undoCodec) EncodePage(p *savedPage) *workspacesnapshot.AppSavedPage {
	return checkpoints.page.EncodeOptional(p)
}
func (undoCodec) DecodePage(v *workspacesnapshot.AppSavedPage) *savedPage {
	return checkpoints.page.DecodeOptional(v)
}
func (undoCodec) DetachedPage(p savedPage) savedPage {
	v := checkpoints.page.Detached(p)
	v.liveViewport = p.liveViewport
	return v
}

func loadUndo(xs []savedUndo) []undoCommand {
	return undo.LoadEntries[undoCodec](xs, func(kind string) (inverseAction, bool) { return inverseRegistry.Lookup(kind) })
}
