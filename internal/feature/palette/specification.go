package palette

import (
	"xggit/internal/commandschema"
	"xggit/internal/feature"
)

// BuiltinInfo only accepts the declaration's requirements and handler kind.
// Installed IDs and execution are deliberately absent.
func BuiltinInfo(contract feature.CommandContract, requires feature.CommandRequirements, undo feature.CommandUndoPolicy, query bool) feature.CommandDefinitionInfo {
	kind := "action"
	if query {
		kind = "query"
	}
	return feature.CommandDefinitionInfo{Contract: contract, Version: 1, Kind: kind, Origin: "builtin", Context: requires, Undo: undo}
}

// LocalizeParameters works on a caller-owned schema copy, including nested arrays.
func LocalizeParameters(params []feature.Parameter, tr func(string) string) {
	for i := range params {
		p := &params[i]
		p.Title = tr(p.Title)
		if len(p.Enum) == 0 {
			p.Enum = nil
		}
		LocalizeParameters(p.Fields, tr)
	}
}

// FormDefinition returns detached parameter metadata. Lookup and full-text
// library listing share the same book without copying its execution steps.
func FormDefinition(b Book, id string, builtin func(string) (feature.CommandSpec, bool), contract func() feature.CommandContract) (feature.CommandSpec, bool) {
	if spec, ok := builtin(id); ok {
		return spec, true
	}
	e := b.entry(id)
	if e == nil || e.Record == nil {
		return feature.CommandSpec{}, false
	}
	return feature.CommandSpec{ID: id, Title: e.Record.Name, Parameters: commandschema.Parameters(e.Record.Parameters), Definition: feature.CommandDefinitionInfo{
		Version: e.Record.Version, Revision: e.Record.Revision, Kind: e.Kind, Origin: "user", Contract: contract(),
	}}, true
}

func Schema(d feature.CommandSpec, info feature.CommandDefinitionInfo, page bool) commandschema.Spec {
	return commandschema.Spec{Outputs: d.StepOutputs, Title: d.Title, Parameters: d.Parameters, Version: info.Version, ImplicitPage: page, Standalone: d.Participation == feature.Standalone, Reversible: info.Kind == "query" || d.Participation == feature.Grouped}
}

func NeedsForm(parameters []feature.Parameter, direct, hideVersion, hideTask bool) bool {
	if direct {
		return false
	}
	for _, p := range parameters {
		if p.Name == "projectionToken" && hideVersion || p.Name == "taskToken" && hideTask {
			continue
		}
		return true
	}
	return false
}

// ShortcutAt reads just the labels of usable definitions, in catalog order.
func ShortcutAt(b Book, i int) (id, name, chord string, ok bool) {
	e := &b.entries[i]
	if e.Record == nil || e.Record.Archived || len(e.Issues) != 0 {
		return "", "", "", false
	}
	return e.ID, e.Name, e.Record.Shortcut, true
}

// BuiltinSpec formats an isolated schema copy. LocalizeParameters mutates
// only that caller-owned copy, never the registry or another command.
func BuiltinSpec(spec feature.CommandSpec, definition feature.CommandDefinitionInfo, disabled string, text func(string) string) feature.CommandSpec {
	spec.Definition = definition
	spec.Definition.Undo.Condition = text(spec.Definition.Undo.Condition)
	spec.Undoable = spec.Definition.Undo.Mode == "state"
	spec.Title = text(spec.Title)
	spec.Disabled = disabled
	LocalizeParameters(spec.Parameters, text)
	return spec
}
