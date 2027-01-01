package palette

import (
	"testing"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
)

func TestDeclarationControlsFormAndSchema(t *testing.T) {
	requirements := feature.CommandRequirements{Repository: true, Target: "selected"}
	undo := feature.CommandUndoPolicy{Mode: "none"}
	info := BuiltinInfo(feature.CommandContract{}, requirements, undo, true)
	spec := feature.CommandSpec{Title: "title", Parameters: []feature.Parameter{{Name: "projectionToken"}, {Name: "taskToken"}}}
	schema := Schema(spec, info, true)
	if info.Kind != "query" || info.Origin != "builtin" || info.Context != requirements || schema.Version != 1 || !schema.Reversible || !schema.ImplicitPage || schema.Standalone {
		t.Fatal(info, schema)
	}
	if NeedsForm(spec.Parameters, false, true, true) || !NeedsForm(spec.Parameters, false, true, false) || NeedsForm(spec.Parameters, true, false, false) {
		t.Fatal("hidden parameter leaked into form")
	}
	info = BuiltinInfo(feature.CommandContract{}, requirements, undo, false)
	spec.Participation = feature.Standalone
	if single := Schema(spec, info, false); !single.Standalone || single.Reversible {
		t.Fatal(single)
	}
	spec.Participation = feature.Grouped
	if info.Kind != "action" || !Schema(spec, info, false).Reversible {
		t.Fatal(info)
	}
	p := []feature.Parameter{{Title: "A", Enum: []string{}, Fields: []feature.Parameter{{Title: "B", Enum: []string{"x"}}}}}
	LocalizeParameters(p, func(s string) string { return "-" + s })
	if p[0].Title != "-A" || p[0].Enum != nil || p[0].Fields[0].Title != "-B" || p[0].Fields[0].Enum[0] != "x" {
		t.Fatal(p)
	}
}

func TestFormDefinitionUsesOnlyTheSelectedParameters(t *testing.T) {
	rec := &commandschema.Definition{Name: "saved", Version: 1, Revision: 4, Shortcut: "j", Parameters: []commandschema.Input{{Name: "kind", Enum: []string{"left"}}}}
	b := Book{entries: []Entry{{ID: "user", Name: "saved", Record: rec, Kind: "preset"}, {ID: "opaque"}, {ID: "archived", Record: &commandschema.Definition{Archived: true}}, {ID: "broken", Record: rec, Issues: []commandschema.Issue{{Message: "bad"}}}}}
	builtin := func(id string) (feature.CommandSpec, bool) { return feature.CommandSpec{ID: id}, id == "builtin" }
	if spec, ok := FormDefinition(b, "builtin", builtin, nil); !ok || spec.ID != "builtin" {
		t.Fatal(spec)
	}
	if _, ok := FormDefinition(b, "opaque", builtin, nil); ok {
		t.Fatal("opaque record")
	}
	spec, ok := FormDefinition(b, "user", builtin, func() feature.CommandContract { return feature.CommandContract{Availability: "user"} })
	if !ok || spec.Definition.Revision != 4 || spec.Definition.Contract.Availability != "user" || spec.Definition.Origin != "user" || spec.Title != "saved" {
		t.Fatal(spec)
	}
	spec.Parameters[0].Enum[0] = "changed"
	if rec.Parameters[0].Enum[0] != "left" {
		t.Fatal("form retained the stored enum")
	}
	calls := 0
	for i := range b.EntryCount() {
		id, name, chord, ok := ShortcutAt(b, i)
		if !ok {
			continue
		}
		calls++
		if id != "user" || name != "saved" || chord != "j" {
			t.Fatal(id, name, chord)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestBuiltinSpecLocalizesDetachedMetadata(t *testing.T) {
	spec := feature.CommandSpec{Title: "Action", Parameters: []feature.Parameter{{Name: "value", Title: "Value"}}}
	info := feature.CommandDefinitionInfo{Undo: feature.CommandUndoPolicy{Mode: "state", Condition: "if available"}}
	got := BuiltinSpec(spec, info, "not ready", func(s string) string { return "!" + s })
	if !got.Undoable || got.Title != "!Action" || got.Disabled != "not ready" || got.Parameters[0].Title != "!Value" || got.Definition.Undo.Condition != "!if available" || info.Undo.Condition != "if available" {
		t.Fatal(got)
	}
}

func TestNestedIssueTranslationKeepsParameterAndOriginalIssue(t *testing.T) {
	w := Window{Text: func(s string) string {
		if s == "参数类型无效" {
			return "Invalid argument type"
		}
		return s
	}}
	raw := []commandschema.Issue{{Location: "steps[2]", Message: "line：参数类型无效"}}
	shown := w.Issues(raw)
	if shown[0].Message != "line: Invalid argument type" || shown[0].Location != raw[0].Location || raw[0].Message != "line：参数类型无效" {
		t.Fatal("translation lost the parameter or overwrote the validator result", shown, raw)
	}
}
