package app

// Cross-feature coordination. Restore the form and refresh a read-only state snapshot without
// executing it.

import (
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sequence"
)

func (a *App) snapshotCommandPanel() savedCommandPanel { return a.commandPanel.Save() }
func (a *App) restoreCommandPanel(v savedCommandPanel) {
	values, ok := palette.SavedFields(v, a.formDefinition, sequence.UserCommand, func(id string) func(map[string]string) { return commandFormFor(id).normalize })
	if !ok {
		return
	}
	p := &a.commandPanel
	p.State = p.Restore(v, values)
	a.bindPanelPage()
	if p.Open() {
		state := a.UIState()
		a.setCommandPanelResult(palette.RestoredState(UICommandSchema, state.Token, commandOrigin(&state), state))
		p.State = p.RestoreReading(v)
		if palette.RebuildOutput(p.State, v) {
			p.output = newCommandText(p.Document())
		}
	}
}
