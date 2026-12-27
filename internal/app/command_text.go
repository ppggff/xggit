package app

// Native mount. Preserve the native editor lifetime as accepted text replaces the immutable
// index.

import (
	"strings"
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
	return &commandText{index: readingcontrol.NewCodeText(path, text), lifetime: operation.Token(), identity: operation.Token()}
}

func (a *App) definitionText(d *definitionDraft) *commandText {
	r := &a.commandBook
	if r.texts == nil {
		r.texts = map[string]*commandText{}
	}
	text := palette.Source(d)
	document := r.texts[d.ID]
	if document == nil {
		document = newCommandText("definition.json", text)
		r.texts[d.ID] = document
	} else if document.index.String() != strings.ReplaceAll(text, "\r\n", "\n") {
		document.index = readingcontrol.NewCodeText("definition.json", text)
		document.identity = operation.Token()
	}
	return document
}
