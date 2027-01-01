package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/feature"
)

func registryTestDefinition() commandDefinition {
	return commandDefinition{contract: contract(availableBase, stateSettingsDraft, feature.ResultAuxiliary, "repo.draft", feature.Publishes("repository.draft.applied")), handler: feature.HandlerFor("repo.draft"), admission: feature.AdmitResolved, undo: undoNone, UICommandSpec: UICommandSpec{ID: "repo.draft", Title: "Registered", Parameters: []feature.Parameter{{Name: "fields", Title: "Fields", Type: "object[]", Fields: []feature.Parameter{{Name: "name", Title: "Name", Type: "string", Enum: []string{"one", "two"}}, {Name: "value", Title: "Value", Type: "string"}}}}}, action: "settings-draft"}
}
func TestCommandRegistryRejectsMissingHandlerAndMalformedContracts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*commandDefinition)
	}{
		{"missing-handler", func(d *commandDefinition) { d.handler = handleMissing }},
		{"unknown-handler", func(d *commandDefinition) { d.handler = "unimplemented" }},
		{"foreign-command", func(d *commandDefinition) { d.ID = "other.valid" }},
		{"foreign-result", func(d *commandDefinition) { d.contract.result = feature.ResultReading }},
		{"valid-result-of-another-handler", func(d *commandDefinition) {
			d.contract = contract(availableBase, stateSettingsDraft, feature.ResultReading, d.ID, feature.PageRead())
		}},
		{"missing-target-contract", func(d *commandDefinition) { d.admission = "" }},
		{"unknown-target-contract", func(d *commandDefinition) { d.admission = "unchecked" }},
		{"missing-undo-contract", func(d *commandDefinition) { d.undo = "" }},
		{"unknown-undo-contract", func(d *commandDefinition) { d.undo = "replay-log" }},
		{"query-with-undo", func(d *commandDefinition) { d.handler = feature.HandlerFor("ui.state"); d.undo = "favorite" }},
		{"invalid-id", func(d *commandDefinition) { d.ID = "test..bad" }},
		{"empty-title", func(d *commandDefinition) { d.Title = " " }},
		{"missing-operation", func(d *commandDefinition) { d.action = "" }},
		{"page-without-owner", func(d *commandDefinition) { d.page = true }},
		{"async-query", func(d *commandDefinition) { d.handler = feature.HandlerFor("ui.state"); d.async = true }},
		{"missing-decoder", func(d *commandDefinition) { d.Parameters[0].Name = "undeclaredDecoder" }},
		{"wrong-type", func(d *commandDefinition) { d.Parameters[0].Type = "string" }},
		{"missing-schema", func(d *commandDefinition) { d.Parameters[0].Fields = nil }},
		{"duplicate-parameter", func(d *commandDefinition) { d.Parameters = append(d.Parameters, d.Parameters[0]) }},
		{"duplicate-nested-field", func(d *commandDefinition) {
			d.Parameters[0].Fields = append(d.Parameters[0].Fields, d.Parameters[0].Fields[0])
		}},
		{"duplicate-enum", func(d *commandDefinition) { d.Parameters[0].Fields[0].Enum = []string{"one", "one"} }},
		{"missing-type", func(d *commandDefinition) { d.Parameters[0].Fields[0].Type = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := registryTestDefinition()
			tc.change(&d)
			r, err := registerCommands([]commandDefinition{d})
			if err == nil || len(r.definitions) != 0 || len(r.byID) != 0 {
				t.Fatal("invalid declaration was published", err)
			}
		})
	}
	if _, err := registerCommands(nil); err == nil {
		t.Fatal("empty catalog admitted")
	}
	d := registryTestDefinition()
	if _, err := registerCommands([]commandDefinition{d, d}); err == nil {
		t.Fatal("duplicate ID admitted")
	}
}

func TestRegisteredUndoDoesNotDependOnCommandName(t *testing.T) {
	d, _ := findCommand("history.condition.remove")
	d.ID = "new.condition"
	info := commandDefinitionInfo(d)
	if info.Undo.Mode != "state" || !reflect.DeepEqual(info.Undo.Kinds, []string{"filter", "scope"}) {
		t.Fatal("renaming metadata lost the actual payload contract", info)
	}
	info.Undo.Kinds[0] = "corrupted"
	if commandDefinitionInfo(d).Undo.Kinds[0] != "filter" {
		t.Fatal("detached policy changed declaration")
	}
	d.ID, d.undo = "favorite.set", undoNone
	if commandDefinitionInfo(d).Undo.Mode != "none" {
		t.Fatal("name supplied an undeclared inverse")
	}
	for _, id := range []string{"clipboard.copy", "results.export", "artifact.export", "theme.export", "history.undo", "history.redo"} {
		d, _ := findCommand(id)
		if d.undo != undoNone || d.Undoable {
			t.Fatal("non-invertible command acquired an inverse", id)
		}
	}
}
func TestCommandRegistryOwnsInputAndReturnsDetachedSchemas(t *testing.T) {
	d := registryTestDefinition()
	r, err := registerCommands([]commandDefinition{d})
	if err != nil {
		t.Fatal(err)
	}
	d.Parameters[0].Fields[0].Enum[0] = "external"
	if r.definitions[0].Parameters[0].Fields[0].Enum[0] != "one" {
		t.Fatal("registration retained external schema")
	}
	original := commandDefinitions()
	sameSchemas := func(current []commandDefinition) bool {
		if len(current) != len(original) {
			return false
		}
		for i := range original {
			if !reflect.DeepEqual(original[i].UICommandSpec, current[i].UICommandSpec) {
				return false
			}
		}
		return true
	}
	changed := commandDefinitions()
	for i := range changed {
		for j := range changed[i].Parameters {
			p := &changed[i].Parameters[j]
			p.Name = "changed"
			if len(p.Enum) > 0 {
				p.Enum[0] = "changed"
			}
			if len(p.Fields) > 0 {
				p.Fields[0].Name = "changed"
				if len(p.Fields[0].Enum) > 0 {
					p.Fields[0].Enum[0] = "changed"
				}
			}
		}
	}
	if !sameSchemas(commandDefinitions()) {
		t.Fatal("catalog query lends registration containers")
	}
	one, _ := findCommand("settings.edit")
	one.Parameters[0].Fields[0].Enum[0] = "changed"
	if !sameSchemas(commandDefinitions()) {
		t.Fatal("single definition query lends nested enum")
	}
}
func TestQueryKindComesFromRegisteredImplementation(t *testing.T) {
	d := registryTestDefinition()
	d.ID = "ui.state"
	if commandDefinitionInfo(d).Kind != "action" {
		t.Fatal("ID name supplied implicit query route")
	}
	d.ID = "example.query"
	d.handler = feature.HandlerFor("ui.state")
	if commandDefinitionInfo(d).Kind != "query" {
		t.Fatal("registered query lost its query property")
	}
	a, _, p := operationFixture(t)
	state := a.UIState()
	count := len(a.actions.Snapshot())
	for _, d := range commandDefinitions() {
		if !commandBinding(d.handler).Query {
			continue
		}
		args := actionExample{Target: "missing", RequestID: "missing", Run: state.Token.Run, Repository: a.current().repo.Identity(), Page: p.ID(), Mode: "summary"}
		// Supply only fields actually declared by this query.
		all := map[string]string{"target": args.Target, "requestId": args.RequestID, "run": args.Run, "repository": args.Repository, "page": args.Page, "mode": args.Mode}
		fields := map[string]string{}
		for _, parameter := range d.Parameters {
			if v, ok := all[parameter.Name]; ok {
				fields[parameter.Name] = v
			}
		}
		data, _ := json.Marshal(fields)
		got := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: d.ID, Arguments: data, Source: "test"})
		if got.Status == "accepted" || len(got.Tasks) != 0 || len(got.Receipts) != 0 || len(a.actions.Snapshot()) != count || a.commands.Count() != 0 || a.UIState().Token != state.Token {
			t.Fatal("query executed business work", d.ID, got.Status, got.Error)
		}
	}
	for _, d := range commandDefinitions() {
		if !commandBinding(d.handler).Valid || strings.TrimSpace(d.Title) == "" {
			t.Fatal("incomplete registered command", d.ID)
		}
	}
}
