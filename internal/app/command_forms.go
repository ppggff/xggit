package app

// Registration. Bind the form policy and project the installed step contract.

import (
	"xggit/internal/commandschema"
	"xggit/internal/feature"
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
	direct, hideVersion, hideTask             bool
	initial, defaults                         formDefaults
	visible                                   palette.Visibility
	includeEmpty                              func(string) bool
	extraChoice                               func(string) string
	normalize                                 func(map[string]string)
	adjust                                    func(*App) palette.FormAdjustment
	suggest                                   fieldOffer
	label                                     func(*App, string) string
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
		form := r[id]
		target := commands[i].target
		form.visible = form.visible.ForTarget(target)
		if target.Page == feature.CurrentIfOmitted {
			// Omitting the address is allowed for direct callers. A form that has
			// shown a page selector must not follow the foreground after it is cleared.
			prior := form.includeEmpty
			form.includeEmpty = func(name string) bool { return name == "page" || prior != nil && prior(name) }
		}
		commands[i].form = form
		delete(r, id)
	}
	for id := range r {
		panic("form registered without a command: " + id)
	}
}
func commandSchemas() commandschema.Registry {
	return commandschema.Registry{Lookup: lookupCommandSchema, Exists: builtinCommandExists, GroupLimit: undoCapacity}
}
func lookupCommandSchema(id string) (commandschema.Spec, bool) {
	d, ok := findCommand(id)
	if !ok {
		return commandschema.Spec{}, false
	}
	s := palette.Schema(d.UICommandSpec, commandDefinitionInfo(d), commandNeedsPage(d, commandInput{}))
	s.Refine, s.Group = d.bindingRule, d.group
	return s, true
}

func commandNeedsForm(d commandDefinition) bool {
	return palette.NeedsForm(d.Parameters, d.form.direct, d.form.hideVersion, d.form.hideTask)
}
