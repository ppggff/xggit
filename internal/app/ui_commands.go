package app

// Registration. List each built-in once in its public order and attach its page and form
// requirements.

import (
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/feature/navigator"
)

type commandDefinition struct {
	group           feature.GroupCondition
	bindingRule     commandschema.BindingRule
	exports         feature.Exports
	navigationWords string
	form            commandForm
	handler         commandHandler
	formalRoute     commandRoute
	contract        commandContract
	admission       feature.Admission
	undo            commandUndo
	UICommandSpec
	repository, page, async, pageForm bool
	action                            string
	argumentLimit                     int
}

// Bind the order to one installation. Schema adjustments for the form must
// not modify the feature's original parameters or a sibling command.
func buildCommandDefinitions(features []registeredFeature) []commandDefinition {
	byID := make(map[string]commandDefinition)
	for _, f := range features {
		for _, c := range f.commands {
			if _, exists := byID[c.ID]; exists {
				panic("duplicate feature command: " + c.ID)
			}
			byID[c.ID] = c.command()
		}
	}
	order := feature.PublicOrder()
	out := make([]commandDefinition, 0, len(order))
	for _, id := range order {
		d, ok := byID[id]
		if !ok {
			panic("missing or repeated feature command: " + id)
		}
		delete(byID, id)
		d.Parameters = commandschema.CloneParameters(d.Parameters)
		d.navigationWords = navigator.CommandKeywords(d.ID, d.Title, localize("en", d.Title))
		out = append(out, d)
	}
	for id := range byID {
		panic("feature command missing from public order: " + id)
	}
	buildCommandForms().attach(out)
	for i := range out {
		d := &out[i]
		if d.form.explicitContext || !commandNeedsPage(*d, commandInput{}) {
			continue
		}
		d.page = true
		d.repository = true
		d.Parameters = feature.PageParameters(d.Parameters)
	}
	return out
}
func commandAction(id string) string { d, _ := findCommand(id); return d.action }
