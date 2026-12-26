// Cross-feature coordination. Combine the built-in registry and observed user definitions for this window.
package app

import (
	"xggit/internal/commandschema"
	"xggit/internal/feature"
)

func (a *App) commandLibraryToken() string { return a.commandWindow().LibraryToken() }
func (a *App) libraryCommandsByID(specs []UICommandSpec) map[string]UICommandSpec {
	return a.commandWindow().CommandsByID(specs)
}
func (a *App) matchCommandLibrary(specs commandObservation, withTitles bool) (UICommandLibraryState, map[string]string) {
	return a.commandWindow().Match(specs.builtins, specs.users, withTitles)
}
func (a *App) commandLibraryState() UICommandLibraryState {
	return a.commandLibraryStateFrom(a.commandObservationSpecs())
}

func (a *App) commandLibraryStateFrom(specs commandObservation) UICommandLibraryState {
	state, _ := a.matchCommandLibrary(specs, false)
	return state
}

// Forms receive detached value schemas, never the registry's executable route.
func (a *App) formDefinition(id string) (UICommandSpec, bool) {
	if d, ok := findCommand(id); ok {
		spec := d.UICommandSpec
		spec.Definition = commandDefinitionInfo(d)
		return spec, true
	}
	if e := a.commands.definitions.Entry(id); e != nil && e.Record != nil {
		return UICommandSpec{ID: id, Title: e.Record.Name, Parameters: commandschema.Parameters(e.Record.Parameters), Definition: UICommandDefinitionInfo{Version: e.Record.Version, Revision: e.Record.Revision, Kind: e.Kind, Origin: "user", Contract: contract(availableUserSequence, stateDefinitions, feature.ResultSequence).info()}}, true
	}
	return UICommandSpec{}, false
}
