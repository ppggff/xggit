package app

// Cross-feature coordination. Exclude the live output reader from its own snapshot and
// replace only changed native documents.

import (
	"encoding/json"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/stdreader"
)

func (a *App) setCommandPanelResult(result cmdexec.Result) {
	p := &a.commandPanel
	p.result = result
	if state, ok := result.Data.(UIStateSnapshot); ok {
		state.CommandOutput.ProjectionToken = ""
		state.Readers = slices.DeleteFunc(slices.Clone(state.Readers), func(r UIReaderState) bool { return r.Scope == "command-output" })
		result.Data = state
	}

	data, _ := json.Marshal(result)

	state, changed := p.WithResult(data)
	if changed {
		p.output = newCommandText(state.Document())
		reading := p.output.index.View(stdreader.ReadingState{}).Reading
		p.State = state.WithReading(&reading)
	}
}
func (a *App) commandOutputToken() string {
	p := &a.commandPanel
	if p.output == nil {
		return ""
	}
	return p.OutputToken(a.commandRun(), p.output.identity, p.output.index != nil)
}
