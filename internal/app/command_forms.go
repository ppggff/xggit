package app

// Registration. Bind the complete form and sequence policy to each command once.

import (
	"encoding/json"

	"xggit/internal/commandschema"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sequence"
)

// A command's private form policy is built once, alongside its parameter
// schema. All overrides for an ID are bound together. Consumers use the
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
	visible                                   palette.Visibility
	includeEmpty                              func(string) bool
	extraChoice                               func(string) string
	normalize                                 func(map[string]string)
	adjust                                    palette.FormAdjustment
	suggest                                   fieldOffer
	label                                     func(*App, string) string
	// subject adds an object version only when this form operates on it.
	subject func(commandInput) commandSubject
}

type formDefaults func(*App, string, map[string]string)
type commandForms map[string]commandForm

// A feature group may supply complete policies, never inspect or mutate
// policies already installed by a different group.
type addForm func(string, commandForm)

// add binds one complete policy. A second registration must never silently
// replace a field or splice another callback into an existing command.
func (r commandForms) add(id string, policy commandForm) {
	if _, exists := r[id]; exists {
		panic("duplicate command form: " + id)
	}
	r[id] = policy
}
func (add addForm) share(policy commandForm, ids ...string) {
	for _, id := range ids {
		add(id, policy)
	}
}

func buildCommandForms() commandForms {
	r := commandForms{}
	historyForms(r.add)
	searchForms(r.add)
	fileForms(r.add)
	transferForms(r.add)
	navigationForms(r.add)
	sidebarForms(r.add)
	pageForms(r.add)
	catalogForms(r.add)
	panelForms(r.add)
	themeForms(r.add)
	operationForms(r.add)
	diagnosticForms(r.add)
	return r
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
	s := palette.Schema(d.UICommandSpec, commandDefinitionInfo(d), commandNeedsPage(d, commandInput{}), d.form.standalone, d.form.reversible)
	s.Refine = d.bindingRule
	return s, true
}

func commandNeedsForm(d commandDefinition) bool {
	return palette.NeedsForm(d.Parameters, d.form.direct, d.form.hideVersion, d.form.hideTask)
}
