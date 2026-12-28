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
	return palette.ObserveCommands(commandObservationCount(), func(i int) (string, string, string, bool) {
		d := commandObservationDefinition(i)
		return d.ID, a.tr(d.Title), a.commandDisabled(d), d.handler.query()
	}, func() []UICommandSpec { return a.commandWindow().UserSpecs(userCommandContract, a.sequenceDisabled) })
}
