package app

import "xggit/internal/stdreader"

import (
	"slices"
	"xggit/internal/cmdexec"
)

type savedCommandPanel struct {
	OutputExpanded bool
	Open           bool
	ID             string
	Values         map[string]string
	Reading        *stdreader.ReadingState
	ScrollY        float32
}

func (a *App) snapshotCommandPanel() savedCommandPanel {
	p := &a.commands.panel
	v := savedCommandPanel{OutputExpanded: p.outputExpanded, Open: p.open, ID: p.id, Values: map[string]string{}, ScrollY: p.scroll.Y}
	for key, value := range p.values {
		v.Values[key] = value
	}
	v.Reading = cloneCommandReading(p.outputReading)
	return v
}
func (a *App) restoreCommandPanel(v savedCommandPanel) {
	if v.ID == "" {
		return
	}
	if _, ok := a.formDefinition(v.ID); !ok {
		return
	}
	p := &a.commands.panel
	p.inputSession++
	p.panelSession++
	p.readingVersion++
	p.bodyFocusSerial = 0
	p.bodyReveal = false
	p.open = v.Open
	p.id = v.ID
	p.values = commandValuesFor(a, v.ID, v.Values)
	p.formRevision++
	p.scroll.Y = v.ScrollY
	p.outputReading = cloneCommandReading(v.Reading)
	p.outputExpanded = v.OutputExpanded

	// Restoring a form never executes its mutation. Refreshing the read-only state
	// provides current data rather than replaying an old command or stale result.
	if p.open {
		state := a.UIState()
		a.setCommandPanelResult(cmdexec.Result{Version: UICommandSchema, CommandID: "ui.state", Status: "completed", BeforeToken: state.Token, AfterToken: state.Token, OriginContext: commandOrigin(state), Data: state})
		if v.OutputExpanded && p.outputLimited {
			p.outputExpanded = true
			p.output = commandOutputDocument(p.resultJSON, true)
		}
		if v.Reading != nil {
			p.outputReading = cloneCommandReading(v.Reading)
		}
	}
}

func cloneCommandReading(v *stdreader.ReadingState) *stdreader.ReadingState {
	if v == nil {
		return nil
	}
	x := *v
	x.Selections = slices.Clone(v.Selections)
	x.FindScope = slices.Clone(v.FindScope)
	x.Folds = slices.Clone(v.Folds)
	if v.GoToOrigin != nil {
		origin := *v.GoToOrigin
		x.GoToOrigin = &origin
	}
	return &x
}
