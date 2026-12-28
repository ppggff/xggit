package app

// Cross-feature coordination. Exclude the live output reader from its own snapshot and
// replace only changed native documents.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/body"
)

func (a *App) setCommandPanelResult(result cmdexec.Result) {
	p := &a.commandPanel
	p.result = result
	if state, ok := result.Data.(UIStateSnapshot); ok {
		state.CommandOutput.ProjectionToken = ""
		state.Readers = body.RevisionReaders(state.Readers)
		result.Data = state
	}
	if state, doc := p.WithOutput(result); doc != nil {
		p.output = mountCommandText(doc)
		p.State = state
	}
}
