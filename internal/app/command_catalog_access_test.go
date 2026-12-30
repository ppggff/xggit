package app

import (
	"reflect"
	"slices"
	"testing"
)

func TestCommandCatalogAccessOwnsReturnedFields(t *testing.T) {
	a := stateScaleFixture("history", 1)
	for _, lang := range []string{"en", "zh-Hans", "en"} {
		a.prefs.Language = lang
		original := commandDefinitions()
		first := a.UICommands()
		options := a.commandSuggestions("commands.form", "target").IDs
		if len(first) == 0 || len(first) != len(original) || len(first) != len(options) {
			t.Fatal("catalog length")
		}
		changed := false
		for i, d := range original {
			one := commandDefinitionAt(i)
			if !builtinCommandExists(d.ID) || first[i].ID != d.ID || first[i].Title != a.tr(d.Title) || options[i] != d.ID || !reflect.DeepEqual(one.UICommandSpec, d.UICommandSpec) {
				t.Fatal("registration drift", i)
			}
			if d.ID != "settings.edit" {
				continue
			}
			one.Parameters[0].Fields[0].Enum[0] = "local"
			first[i].Parameters[0].Fields[0].Enum[0] = "public"
			options[i] = "other"
			fresh := commandDefinitionAt(i)
			if !reflect.DeepEqual(fresh.UICommandSpec, d.UICommandSpec) || a.UICommands()[i].Parameters[0].Fields[0].Enum[0] != d.Parameters[0].Fields[0].Enum[0] || a.commandSuggestions("commands.open", "target").IDs[i] != d.ID {
				t.Fatal("nested mutable schema escaped the registry")
			}
			changed = true
		}
		if !changed || builtinCommandExists("user.missing") || builtinCommandExists("") {
			t.Fatal("missing registry checks")
		}
	}
}

func TestCommandCatalogValidationCountsTransitiveBuiltinLeaves(t *testing.T) {
	sub := commandValidationFixture(32)
	root := commandValidationFixture(3)
	root.ID = "user.parent"
	for i := range root.Steps {
		root.Steps[i].Command = sub.ID
	}
	catalog := map[string]*userCommandDefinition{sub.ID: sub, root.ID: root}
	if !slices.ContainsFunc(commandSchemas().Validate(root, catalog), func(i definitionIssue) bool { return i.Location == "dependencies" }) {
		t.Fatal("lost transitive leaf budget")
	}
	root.Steps = root.Steps[:2]
	if issues := commandSchemas().Validate(root, catalog); len(issues) > 0 {
		t.Fatal("expected 64 builtin leaves", issues)
	}
	sub.Archived = true
	if len(commandSchemas().Validate(root, catalog)) == 0 {
		t.Fatal("accepted dependency after archive")
	}
}

func TestCommandCatalogSchemaReuseChecksEachStepAndLatestCandidate(t *testing.T) {
	child := commandValidationFixture(1)
	child.Parameters = []definitionParameter{{Name: "query", Type: "string", Required: true}}
	root := commandValidationFixture(2)
	root.ID = "user.parent"
	for i := range root.Steps {
		root.Steps[i].Command = child.ID
	}
	catalog := map[string]*userCommandDefinition{child.ID: child, root.ID: root}
	root.Steps[0].Arguments = []byte(`{"query":"first"}`)
	if issues := commandSchemas().Validate(root, catalog); len(issues) != 1 || issues[0].Location != "steps[2]" {
		t.Fatal("the second step reused the first step's inputs", issues)
	}
	root.Steps[1].Arguments = []byte(`{"query":"second"}`)
	if issues := commandSchemas().Validate(root, catalog); len(issues) != 0 {
		t.Fatal("valid repeated step", issues)
	}
	root.Steps[0].Version++
	if issues := commandSchemas().Validate(root, catalog); len(issues) != 1 || issues[0].Location != "steps[1]" {
		t.Fatal("version was not checked per step", issues)
	}
	root.Steps[0].Version--
	child.Parameters[0].Type = "boolean"
	if issues := commandSchemas().Validate(root, catalog); len(issues) != 2 {
		t.Fatal("schema retained after the candidate changed", issues)
	}
}
