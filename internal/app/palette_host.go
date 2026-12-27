package app

// Cross-feature coordination. Bind definitions, workspace, focus and panel transitions to one
// original execution.

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/palette"
	"xggit/internal/operation"
)

type paletteHost struct{ featureHost }

func (h paletteHost) Window() palette.Window { return h.a.commandWindow() }
func (a *App) commandWindow() palette.Window {
	w := palette.Window{Book: a.commandBook.Book, Library: a.commandLibrary, Panel: a.commandPanel.State, Run: a.commandRun(), Registry: commandSchemas(), Text: a.tr, Stored: a.commandBook.store != nil, Storage: fmt.Sprintf("%p", a.commandBook.store)}
	if doc := a.commandPanel.output; doc != nil {
		w.OutputID, w.Output = doc.identity, doc.index
	}
	return w
}
func (h paletteHost) Prefill(id string) (string, []cmdexec.FormField, error) {
	return h.a.recordedCommandForm(id)
}
func (h paletteHost) Defaults(id string) map[string]string { return h.a.commandFormDefaults(id) }
func (h paletteHost) Arguments(id string) json.RawMessage {
	spec, _ := h.a.formDefinition(id)
	return h.a.panelCommandArguments(spec)
}
func (h paletteHost) Matching() []string         { return h.a.commandLibraryState().Matching }
func (h paletteHost) Capture(scope string) error { return h.a.captureCommandNativeReading(scope) }
func (h paletteHost) Mount(id string) (palette.SourceReading, error) {
	m, err := h.a.readerMount(readerInput{Scope: "definition", Source: id, Target: "source"})
	if err != nil {
		return palette.SourceReading{}, err
	}
	return palette.SourceReading{Identity: m.identity, Reading: m.reading}, nil
}
func (h paletteHost) Coordinate(change *palette.Change) (feature.Intent[palette.Host], error) {
	a := h.a
	v := a.paletteIntent(change)
	if open, operation := change.Opening(); open {
		plan := &panelOpenIntent{panel: "commands", close: []string{"command-library", "catalog"}}
		if operation {
			plan.operationStore = a.actions
			if a.operations.State.Open() {
				plan.close = append(plan.close, "operations")
			}
		}
		if v.kind != "" {
			plan.form = v
		}
		var err error
		v, err = a.finishPanelOpen(plan)
		if err != nil {
			return nil, err
		}
	}
	return coordinateAuxiliary[palette.Host](a, v), nil
}

// Install a change on the same auxiliary execution. Persist the library before
// publishing its new version. Native documents track only accepted changes.
func (a *App) paletteIntent(change *palette.Change) *auxiliaryIntent {
	before, after, kind, changed := change.Effect()
	v := &auxiliaryIntent{before: before, after: after, kind: kind, changed: changed}
	if change.Guarded() {
		v.validate = func() error { return change.Check(a.commandWindow(), a.closing) }
	}
	var key string
	if change.Writes() {
		v.persist = func() error {
			var err error
			key, err = change.Persist(a.commandBook.store)
			return err
		}
	}
	update, remove, find, output := change.Native()
	var doc *commandText
	if output != nil {
		doc = &commandText{index: output, lifetime: operation.Token(), identity: operation.Token()}
	}
	v.swap = func() {
		a.commandBook.Book, a.commandLibrary, a.commandPanel.State = change.Apply(a.commandBook.Book, a.commandLibrary, a.commandPanel.State, key)
		if change.BindPage() {
			a.bindPanelPage()
		}
		if doc != nil {
			a.commandPanel.output = doc
		}
		if remove != "" {
			delete(a.commandBook.texts, remove)
		}
		if update != "" {
			a.definitionText(a.commandBook.Draft(update))
		}
		if find {
			if m, err := a.readerMount(readerInput{Scope: "definition", Source: update, Target: "source"}); err == nil {
				a.requestReaderFocus(m.identity, "find")
			}
		}
	}
	return v
}

// A close command captures the final native layout before installing the
// session recorded in its receipt. Yielding to another panel instead uses
// the window's own session and leaves a window that was closed alone.
func (a *App) dismissCommandWindow(panel string, session uint64) {
	a.captureCommandLayout()
	switch panel {
	case "command-library":
		a.commandLibrary = a.commandLibrary.Close(session)
	case "commands":
		a.commandPanel.State = a.commandPanel.WithVisibility(false, session)
	}
}
func (a *App) yieldCommandWindow(panel string) {
	switch panel {
	case "command-library":
		a.commandLibrary = a.commandLibrary.Closed()
	case "commands":
		a.commandPanel.State = a.commandPanel.Closed()
	}
}
func (a *App) showCommandPanel(session uint64) {
	a.commandPanel.State = a.commandPanel.WithVisibility(true, session)
}
