// Cross-feature coordination. Bind definitions, workspace, focus and panel transitions to one original execution.
package app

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
	r := &a.commands
	w := palette.Window{Book: r.definitions.Book, Library: r.library, Panel: r.panel.State, Run: a.commandRun(), Registry: commandSchemas(), Text: a.tr, Stored: r.definitions.store != nil, Storage: fmt.Sprintf("%p", r.definitions.store)}
	if doc := r.panel.output; doc != nil {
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
	m, err := h.a.readerMount(cmdexec.Args{Scope: "definition", Source: id, Target: "source"})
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
	return &linkedCommand[palette.Host, auxiliaryIntent]{value: v, start: a.beginAuxiliary, apply: a.applyAuxiliary}, nil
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
			key, err = change.Persist(a.commands.definitions.store)
			return err
		}
	}
	update, remove, find, output := change.Native()
	var doc *commandText
	if output != nil {
		doc = &commandText{index: output, lifetime: operation.Token(), identity: operation.Token()}
	}
	v.swap = func() {
		r := &a.commands
		r.definitions.Book, r.library, r.panel.State = change.Apply(r.definitions.Book, r.library, r.panel.State, key)
		if change.BindPage() {
			a.bindPanelPage()
		}
		if doc != nil {
			r.panel.output = doc
		}
		if remove != "" {
			delete(r.definitions.texts, remove)
		}
		if update != "" {
			a.definitionText(r.definitions.Draft(update))
		}
		if find {
			if m, err := a.readerMount(cmdexec.Args{Scope: "definition", Source: update, Target: "source"}); err == nil {
				a.readerFocus = readerFocusRequest{Token: m.identity, Kind: "find", Serial: a.readerFocus.Serial + 1}
			}
		}
	}
	return v
}
