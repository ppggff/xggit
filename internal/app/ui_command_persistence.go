// Cross-feature coordination. Restore the form and refresh a read-only state snapshot without executing it.
package app

import (
	"xggit/internal/cmdexec"
)

func (a *App) snapshotCommandPanel() savedCommandPanel { return a.commands.panel.Save() }
func (a *App) restoreCommandPanel(v savedCommandPanel) {
	if v.ID == "" {
		return
	}
	if _, ok := a.formDefinition(v.ID); !ok {
		return
	}
	p := &a.commands.panel
	p.State = p.Restore(v, commandValuesFor(a, v.ID, v.Values))
	if p.Open() {
		state := a.UIState()
		a.setCommandPanelResult(cmdexec.Result{Version: UICommandSchema, CommandID: "ui.state", Status: "completed", BeforeToken: state.Token, AfterToken: state.Token, OriginContext: commandOrigin(state), Data: state})
		p.State = p.RestoreReading(v)
		if v.OutputExpanded && p.Limited() {
			p.output = newCommandText(p.Document())
		}
	}
}
