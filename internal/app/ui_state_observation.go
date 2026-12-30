package app

// Cross-feature coordination. Compare live command and history projections on their owner
// thread.

import (
	"xggit/internal/feature/palette"

	"xggit/internal/cmdkernel"
)

func (a *App) uiStateToken() cmdkernel.StateToken { return a.observeUIState(false).Token }

type commandObservation = palette.CommandList

func (a *App) commandObservationSpecs() commandObservation {
	// All builtins describe the same foreground in this observation. A form
	// or a later observation resolves its own owner and arguments again.
	foreground := a.foregroundAvailability(commandInput{})
	return palette.ObserveCommands(commandObservationCount(), func(i int) (string, string, string, bool) {
		d := commandObservationDefinition(i)
		return d.ID, a.tr(d.Title), foreground.disabled(d), commandBinding(d.handler).Query
	}, func() []UICommandSpec { return a.commandWindow().UserSpecs(userCommandContract, a.sequenceDisabled) })
}
