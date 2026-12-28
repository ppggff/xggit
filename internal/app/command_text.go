package app

// Native mount. Preserve the native editor lifetime as accepted text replaces the immutable
// index.

import (
	"xggit/internal/feature/palette"
	"xggit/internal/operation"
	"xggit/internal/readingcontrol"
)

// commandText identifies one displayed source lifetime. Source edits replace
// only its immutable index, preserving the UI editor and native undo history.
// Accepted text and reading remain in the draft or command-panel owner.
type commandText struct {
	index *readingcontrol.Text
	// Lifetime keeps one UI editor/undo owner across accepted source edits.
	// Identity changes with each actual text replacement, including ABA edits.
	// Neither token is saved or creates an operation root.
	lifetime, identity string
}

func newCommandText(path, text string) *commandText {
	return mountCommandText(readingcontrol.NewCodeText(path, text))
}
func mountCommandText(index *readingcontrol.Text) *commandText {
	return &commandText{index: index, lifetime: operation.Token(), identity: operation.Token()}
}

func (a *App) definitionText(d *definitionDraft) *commandText {
	r := &a.commandBook
	if r.texts == nil {
		r.texts = map[string]*commandText{}
	}
	doc := r.texts[d.ID]
	if doc == nil {
		doc = mountCommandText(palette.DefinitionIndex(d, nil))
		r.texts[d.ID] = doc
	} else if index := palette.DefinitionIndex(d, doc.index); index != doc.index {
		doc.index = index
		doc.identity = operation.Token()
	}
	return doc
}
