package app

import (
	"encoding/json"
	"strings"
	"testing"

	"xggit/internal/commandschema"
)

func requiredSample(params []commandschema.Parameter) map[string]any {
	fields := map[string]any{}
	choices := map[string]string{}
	for _, p := range params {
		if p.Required && len(p.Enum) > 0 {
			choices[p.Name] = p.Enum[0]
		}
	}
	for _, p := range params {
		if _, needed := p.DraftRole(choices); !needed {
			continue
		}
		switch p.Type {
		case "boolean":
			fields[p.Name] = false
		case "integer":
			fields[p.Name] = 1
		case "string[]":
			fields[p.Name] = []string{"value"}
		case "object":
			fields[p.Name] = requiredSample(p.Fields)
		case "object[]":
			fields[p.Name] = []any{requiredSample(p.Fields)}
		default:
			if len(p.Enum) > 0 {
				fields[p.Name] = p.Enum[0]
			} else {
				fields[p.Name] = "value"
			}
		}
	}
	return fields
}

// Validate every producer through a text receiver and each receiver through
// genuine typed fields. The declaration, editor and live route must agree.
func TestCommandStepOutputMatrix(t *testing.T) {
	all := commandDefinitions()
	fields := append(commandschema.AllOutputs.Names(), "not-a-field")
	reg := commandSchemas()
	for _, d := range all {
		s, ok := reg.Lookup(d.ID)
		if !ok || s.Outputs != d.exports.Fields || s.Outputs&commandschema.Envelope != commandschema.Envelope || s.Outputs & ^commandschema.AllOutputs != 0 {
			t.Fatalf("missing or inconsistent outputs for %s", d.ID)
		}
		if (d.formalRoute.query != nil) != (s.Outputs == commandschema.Envelope) {
			t.Error("query/action envelope", d.ID)
		}
		if s.Outputs&commandschema.Commit != 0 && d.exports.Content == nil {
			t.Error("no commit producer", d.ID)
		}
		raw, err := json.Marshal(requiredSample(s.Parameters))
		if err != nil {
			t.Fatal(err)
		}
		x := &commandschema.Definition{ID: "user.matrix", Name: "check", Version: commandschema.Version, Kind: "composite", Steps: []commandschema.Step{
			{ID: "one", Command: d.ID, Version: s.Version, Arguments: raw},
			{ID: "two", Command: "files.filter", Version: 1, Arguments: json.RawMessage("{}"), Bindings: []commandschema.Binding{{Source: "step", Step: "one", Argument: "query"}}},
		}}
		for _, key := range fields {
			x.Steps[1].Bindings[0].Field = key
			var rejected bool
			for _, issue := range reg.Validate(x, nil) {
				if issue.Location == "steps[2]" {
					rejected = true
				} else if !s.Standalone {
					t.Fatalf("%s: bad schema fixture: %v", d.ID, issue)
				}
			}
			if want := s.Outputs&commandschema.Output(key) != 0; rejected == want {
				t.Errorf("producer %s, field %s, rejected=%t", d.ID, key, rejected)
			}
		}
	}
	t.Logf("%d producers, %d field checks", len(all), len(all)*len(fields))
}

func TestCommandStepNestedExportAndInputTypes(t *testing.T) {
	step := func(cmd string) commandschema.Step {
		return commandschema.Step{ID: "one", Command: cmd, Version: 1, Arguments: json.RawMessage("{}")}
	}
	child := &commandschema.Definition{ID: "user.child", Version: 1, Name: "child", Kind: "composite", Steps: []commandschema.Step{step("page.activate"), step("ui.state")}}
	child.Steps[0].Arguments = json.RawMessage(`{"page":"b"}`)
	child.Steps[1].ID = "last"
	parent := &commandschema.Definition{ID: "user.top", Name: "top", Version: 1, Kind: "composite", Steps: []commandschema.Step{step(child.ID), step("page.close")}}
	second := &parent.Steps[1]
	second.ID = "use"
	second.Bindings = []commandschema.Binding{{Source: "step", Step: "one", Field: "page", Argument: "page"}}
	catalog := map[string]*commandschema.Definition{child.ID: child}
	check := func(want bool) {
		t.Helper()
		issues := commandSchemas().Validate(parent, catalog)
		if want != (len(issues) == 0) || !want && (issues[0].Location != "steps[2]" || !strings.Contains(issues[0].Message, "one")) {
			t.Fatal(issues)
		}
	}
	check(false)
	child.Steps[0], child.Steps[1] = child.Steps[1], child.Steps[0]
	check(true)
	child.Steps[1].Command = "tag.open"
	child.Steps[1].Arguments = json.RawMessage(`{"target":"t"}`)
	second.Bindings[0].Field = "commit"
	check(false)
	second.Command = "clipboard.copy"
	second.Bindings[0].Argument = "target"
	second.Arguments = json.RawMessage(`{"kind":"hash"}`)
	check(true)
	second.Arguments = json.RawMessage(`{"kind":"operation"}`)
	check(false)
	receiver := &commandschema.Definition{ID: "user.receiver", Name: "child", Version: 1, Kind: "composite", Parameters: []commandschema.Input{{Name: "identity", Type: "string", Required: true}}, Steps: []commandschema.Step{step("page.close")}}
	receiver.Steps[0].Bindings = []commandschema.Binding{{Source: "input", Input: "identity", Argument: "page"}}
	catalog[receiver.ID] = receiver
	second.Command = receiver.ID
	second.Arguments = json.RawMessage("{}")
	second.Bindings[0].Argument = "identity"
	check(false)
	second.Bindings[0].Field = "page"
	check(true)
	receiver.Steps[0].Command = "clipboard.copy"
	receiver.Steps[0].Arguments = json.RawMessage(`{"kind":"hash"}`)
	receiver.Steps[0].Bindings[0].Argument = "target"
	check(false)
	second.Bindings[0].Field = "commit"
	check(true)
}
