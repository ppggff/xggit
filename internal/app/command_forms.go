package app

// Registration. Attach the read-only form and sequence policies to their declarations.

import (
	"encoding/json"
	"xggit/internal/feature/sequence"

	"xggit/internal/commandschema"
)

// A command's private form policy is built once, alongside its parameter
// schema. Only the owning registration names commands. Consumers use the
// policy on the definition, including commands with no overrides.
type commandForm struct {
	// Window handoff, replay direction and the activation guard travel with
	// the original declaration, even when the caller presents a different ID.
	opensNavigator, closesCommands            bool
	cancelPage                                bool
	rebuildOnly                               bool
	keepOutput, previewState, navigatorDirect bool
	replay                                    sequence.Replay
	page                                      func(panel, scope, kind string) bool
	explicitContext, standalone, reversible   bool
	checkGroup                                func(map[string]json.RawMessage) error
	direct, hideVersion, hideTask             bool
	preferPage                                bool
	initial, defaults                         formDefaults
	visible                                   func(*App, string, map[string]string) bool
	includeEmpty                              func(string) bool
	extraChoice                               func(string) string
	normalize                                 func(map[string]string)
	suggest                                   func(*App, string, string) ([]string, bool)
	label                                     func(*App, string) string
}

type formDefaults func(*App, string, map[string]string)
type commandForms map[string]commandForm

func (r commandForms) register(set func(*commandForm), ids ...string) {
	for _, id := range ids {
		form := r[id]
		set(&form)
		r[id] = form
	}
}
func buildCommandForms() commandForms {
	forms := commandForms{}
	registerTargets(forms)
	registerFormFields(forms)
	registerDefaults(forms)
	registerSuggestions(forms)
	return forms
}
func (r commandForms) attach(commands []commandDefinition) {
	for i := range commands {
		id := commands[i].ID
		commands[i].form = r[id]
		delete(r, id)
	}
	for id := range r {
		panic("form registered without a command: " + id)
	}
}
func commandSchemas() commandschema.Registry {
	return commandschema.Registry{Lookup: lookupCommandSchema, Exists: builtinCommandExists}
}
func lookupCommandSchema(id string) (commandschema.Spec, bool) {
	d, ok := findCommand(id)
	if !ok {
		return commandschema.Spec{}, false
	}
	info := commandDefinitionInfo(d)
	return commandschema.Spec{Title: d.Title, Parameters: d.Parameters, Version: info.Version,
		ImplicitPage: commandNeedsPage(d, commandInput{}), Standalone: d.form.standalone, Reversible: info.Kind == "query" || d.form.reversible}, true
}

func commandNeedsForm(d commandDefinition) bool {
	if d.form.direct {
		return false
	}
	for _, p := range d.Parameters {
		if p.Name == "projectionToken" && d.form.hideVersion || p.Name == "taskToken" && d.form.hideTask {
			continue
		}
		return true
	}
	return false
}
