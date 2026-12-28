package app

// Cross-feature coordination. Combine the built-in registry and observed user definitions for
// this window.

import (
	"xggit/internal/feature/palette"
)

func (a *App) commandLibraryState() UICommandLibraryState {
	return a.commandLibraryStateFrom(a.commandObservationSpecs())
}

func (a *App) commandLibraryStateFrom(specs commandObservation) UICommandLibraryState {
	state, _ := a.commandWindow().Match(specs.Builtins, specs.Users, false)
	return state
}

// Forms receive detached value schemas, never the registry's executable route.
func (a *App) formDefinition(id string) (UICommandSpec, bool) {
	return palette.FormDefinition(a.commandBook.Book, id, func(id string) (UICommandSpec, bool) {
		d, ok := findCommand(id)
		if !ok {
			return UICommandSpec{}, false
		}
		spec := d.UICommandSpec
		spec.Definition = commandDefinitionInfo(d)
		return spec, true
	}, userCommandContract)
}
