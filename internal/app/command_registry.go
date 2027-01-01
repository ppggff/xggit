package app

// Registration. Join feature definitions to their typed routes, state contracts and immutable
// catalog index.

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"xggit/internal/commandschema"

	"xggit/internal/feature"
)

// Each declaration selects a concrete formal preparation branch or query.
// Zero never supplies a default execution path.
type commandHandler = feature.Handler
type commandUndo = feature.Undo

const undoNone commandUndo = "none"
const handleMissing commandHandler = ""

// Inspect the registered callbacks here. No execution authority is exposed.
func commandBinding(h commandHandler) feature.RouteInfo {
	route := formalCommandRoutes[h]
	return feature.DescribeRoute(route.id, route.result, route.prepare != nil, route.query != nil)
}

type commandRegistry struct {
	summaries   []commandSummary
	definitions []commandDefinition
	byID        map[string]int
}

var builtinCommandRegistry commandRegistry

// Explicit bootstrap avoids self-referential global initializer dependencies:
// query implementations observe this completed registry only after init.
func init() {
	formalCommandRoutes = make(map[commandHandler]commandRoute)
	features := registeredFeatures()
	commandAvailabilityProfiles = buildCommandAvailabilityProfiles(features)
	inverseRegistry = registerInverses(features)
	checkpoints = registerWorkspace(checkpointParts(features))
	for _, f := range features {
		addStateContracts(f.states)
		for _, c := range f.commands {
			formalCommandRoutes[feature.HandlerFor(c.ID)] = c.route
		}
	}
	builtinCommandRegistry = mustRegisterCommands(buildCommandDefinitions(features))
}

func mustRegisterCommands(definitions []commandDefinition) commandRegistry {
	registry, err := registerCommands(definitions)
	if err != nil {
		panic(err)
	}
	return registry
}
func registerCommands(definitions []commandDefinition) (commandRegistry, error) {
	if len(definitions) == 0 {
		return commandRegistry{}, fmt.Errorf("empty command registry")
	}
	r := commandRegistry{byID: make(map[string]int, len(definitions)), summaries: make([]commandSummary, 0, len(definitions))}
	for _, d := range definitions {
		if !commandschema.BuiltinID(d.ID) || strings.TrimSpace(d.Title) == "" {
			return commandRegistry{}, fmt.Errorf("invalid command identity/title: %q", d.ID)
		}
		if _, exists := r.byID[d.ID]; exists {
			return commandRegistry{}, fmt.Errorf("duplicate command: %s", d.ID)
		}
		binding := commandBinding(d.handler)
		if !binding.Valid {
			return commandRegistry{}, fmt.Errorf("missing formal command handler: %s", d.ID)
		}
		if !d.admission.Valid() || !inverseRegistry.AcceptsCommand(d.undo) {
			return commandRegistry{}, fmt.Errorf("missing target/undo contract: %s", d.ID)
		}
		if binding.Query && d.undo != undoNone {
			return commandRegistry{}, fmt.Errorf("query cannot declare business undo: %s", d.ID)
		}
		if !binding.Query && d.action == "" {
			return commandRegistry{}, fmt.Errorf("missing command operation: %s", d.ID)
		}
		if d.page && !d.repository {
			return commandRegistry{}, fmt.Errorf("page command requires repository: %s", d.ID)
		}
		if binding.Query && d.async {
			return commandRegistry{}, fmt.Errorf("query cannot own async business work: %s", d.ID)
		}
		argumentType := formalCommandRoutes[d.handler].arguments
		if argumentType == nil {
			return commandRegistry{}, fmt.Errorf("missing argument type: %s", d.ID)
		}
		d = cloneCommandDefinition(d)
		if err := feature.ValidateParameters(d.Parameters, argumentType); err != nil {
			return commandRegistry{}, fmt.Errorf("%s: %w", d.ID, err)
		}
		if err := d.contract.validate(binding.Query); err != nil {
			return commandRegistry{}, fmt.Errorf("%s: %w", d.ID, err)
		}
		if formalCommandRoutes[d.handler].id != d.ID {
			return commandRegistry{}, fmt.Errorf("formal handler does not implement ID: %s", d.ID)
		}
		if !d.contract.publications.BoundTo(d.ID) {
			return commandRegistry{}, fmt.Errorf("result contract is not bound to command: %s", d.ID)
		}
		if formalCommandRoutes[d.handler].result != d.contract.result {
			return commandRegistry{}, fmt.Errorf("result contract does not belong to formal handler: %s", d.ID)
		}
		d.formalRoute = formalCommandRoutes[d.handler]
		d.Undoable = commandDefinitionInfo(d).Undo.Mode == "state"
		r.byID[d.ID] = len(r.definitions)
		r.definitions = append(r.definitions, d)
		r.summaries = append(r.summaries, d.summary())
	}
	return r, nil
}
func cloneCommandDefinition(d commandDefinition) commandDefinition {
	d.Parameters = commandschema.CloneParameters(d.Parameters)
	d.Definition.Undo.Kinds = slices.Clone(d.Definition.Undo.Kinds)
	d.Definition.Contract = d.Definition.Contract.Clone()
	return d
}

// Expose one detached definition or a membership bit, never the registry
// map or the parameter slices owned by the registered command.
func commandDefinitionAt(i int) commandDefinition {
	return cloneCommandDefinition(builtinCommandRegistry.definitions[i])
}
func builtinCommandExists(id string) bool {
	_, ok := builtinCommandRegistry.byID[id]
	return ok
}
func commandDefinitions() []commandDefinition {
	out := make([]commandDefinition, len(builtinCommandRegistry.definitions))
	for i := range out {
		out[i] = commandDefinitionAt(i)
	}
	return out
}
func findCommand(id string) (commandDefinition, bool) {
	if index, ok := builtinCommandRegistry.byID[id]; ok {
		return commandDefinitionAt(index), true
	}
	return commandDefinition{}, false
}

// domainArguments also indicates whether nested fields must be checked
// before resolving the target (as in a directory expansion request).
func (d commandDefinition) domainArguments() (reflect.Type, bool, string) {
	return d.formalRoute.arguments, d.formalRoute.checkTypes, d.formalRoute.argumentError
}

// A built-in's summary is derived once after its route has been verified.
// Lists and suggestions need the route kind, never its handler. Language,
// availability and the selected target are resolved for each observation.
type commandSummary struct {
	ID, Title, navigationWords                    string
	availability                                  feature.AvailabilityID
	repository, page, async, activityVisit, query bool
}

func (d *commandDefinition) summary() commandSummary {
	return commandSummary{
		ID: d.ID, Title: d.Title, navigationWords: d.navigationWords,
		availability: d.contract.availability, repository: d.repository, page: d.page,
		async: d.async, activityVisit: d.activityVisit, query: commandBinding(d.handler).Query,
	}
}
func commandObservationCount() int { return len(builtinCommandRegistry.summaries) }
func commandObservationDefinition(i int) commandSummary {
	return builtinCommandRegistry.summaries[i]
}

func commandSummaryFor(id string) commandSummary {
	if i, ok := builtinCommandRegistry.byID[id]; ok {
		return commandObservationDefinition(i)
	}
	return commandSummary{}
}

func commandWindows(id string) feature.WindowHandoff {
	if i, ok := builtinCommandRegistry.byID[id]; ok {
		return builtinCommandRegistry.definitions[i].windows
	}
	return feature.KeepWindows
}
func commandFormFor(id string) commandForm {
	if i, ok := builtinCommandRegistry.byID[id]; ok {
		return builtinCommandRegistry.definitions[i].form
	}
	return commandForm{}
}

func commandTargetPolicy(id string) feature.TargetPolicy {
	if i, ok := builtinCommandRegistry.byID[id]; ok {
		return builtinCommandRegistry.definitions[i].target
	}
	return feature.TargetPolicy{}
}
