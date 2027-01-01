package commandschema

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFieldConditionsAreSharedByDraftLiteralWireAndBinding(t *testing.T) {
	p := []Parameter{
		{Name: "kind", Title: "Kind", Type: "string", Required: true, Enum: []string{"add", "move", "discard"}},
		{Name: "id", Title: "Target", Type: "string", when: &Condition{Selector: "kind", Allowed: []string{"move", "discard"}, Required: []string{"move"}}},
		{Name: "version", Title: "Version", Type: "integer"},
		{Name: "token", Title: "Token", Type: "string", Required: true, when: &Condition{Selector: "version", Present: true}},
		{Name: "text", Title: "Text", Type: "string", when: &Condition{Alternatives: []string{"version", "items"}}},
		{Name: "items", Title: "Rows", Type: "string[]"},
	}
	for _, v := range p {
		if err := v.CheckCondition(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{`{"kind":"move","text":"x","id":"a"}`, true},
		{`{"kind":"discard","text":"x"}`, true},
		{`{"kind":"discard","version":3,"token":"mounted"}`, true},
		{`{"kind":"add","items":["a"]}`, true},
		{`{"kind":"add","items":[]}`, false},
		{`{"kind":"add","items":[  ]}`, false},
		{`{"kind":"add","text":"x","id":"not used"}`, false},
		{`{"kind":"move","text":"x"}`, false},
		{`{"kind":"move","id":"  ","text":"x"}`, false},
		{`{"kind":"move","id":"a","version":2}`, false},
		{`{"kind":"discard","token":"late","text":"x"}`, false},
		{`{"kind":"discard","items":null}`, false},
	} {
		_, err := InputFields([]byte(tc.raw), p)
		_, wire := SubmittedFields([]byte(tc.raw), p, 0)
		if (err == nil) != tc.valid || (wire == nil) != tc.valid {
			t.Fatal(tc, err, wire)
		}
	}
	c := *p[1].when
	fresh := p[1].WithCondition(c)
	published, ok := fresh.Condition()
	if !ok {
		t.Fatal("missing public metadata")
	}
	published.Allowed[0] = "changed"
	published.Required[0] = "changed"
	alt, _ := p[4].Condition()
	alt.Alternatives[0] = "changed"
	if p[1].when.Allowed[0] != "move" || fresh.when.Required[0] != "move" || p[4].when.Alternatives[0] != "version" {
		t.Fatal("caller changed installed conditions")
	}
	if _, ok := p[0].Condition(); ok {
		t.Fatal("invented selector")
	}
	for _, tc := range []struct {
		kind              string
		visible, required bool
	}{{"move", true, true}, {"discard", true, false}, {"add", false, false}} {
		v := map[string]string{"kind": tc.kind}
		show, need := p[1].DraftRole(v)
		if show != tc.visible || need != tc.required {
			t.Fatal(tc, show, need)
		}
	}
	if show, need := p[4].DraftRole(map[string]string{"version": "4"}); !show || need {
		t.Fatal("alternative discarded")
	}
	if show, need := p[4].DraftRole(map[string]string{"items": "[ \n ]"}); !show || !need {
		t.Fatal("empty array treated as supplied content")
	}
	if show, need := p[4].DraftRole(nil); !show || !need {
		t.Fatal("missing alternative")
	}
	for _, raw := range []string{`null`, `""`, `"move"`, `9`} {
		d := p[1]
		active := d.resolve(&choices{raw: map[string]json.RawMessage{"kind": []byte(raw)}, bound: map[string]bool{"kind": true}})
		if !active || d.Required {
			t.Fatal("selector resolved before binding", raw)
		}
	}
	d := p[1]
	if active := d.resolve(&choices{raw: map[string]json.RawMessage{"kind": []byte("false")}}); !active || d.Required {
		t.Fatal("primary diagnostic lost")
	}
	d = p[0]
	if active := d.resolve(&choices{}); !active || !d.Required {
		t.Fatal(d)
	}
	bad := []*Condition{
		{Selector: "absent", Allowed: []string{"add"}}, {Selector: "kind"}, {Selector: "kind", Required: []string{"other"}},
		{Selector: "kind", Allowed: []string{"move", "move"}}, {Selector: "kind", Allowed: []string{"add"}, Required: []string{"move"}},
		{Selector: "kind", Present: true, Allowed: []string{"add"}}, {Selector: "version", Required: []string{"3"}},
		{Alternatives: []string{"extra"}}, {Alternatives: []string{"version", "version"}}, {Alternatives: []string{"text"}}, {Selector: "kind", Alternatives: []string{"id"}},
	}
	for _, rule := range bad {
		param := p[4]
		param.when = rule
		if err := param.CheckCondition(p); err == nil || !strings.Contains(err.Error(), "field") {
			t.Fatal(rule, err)
		}
	}
}

// A selector may itself be an input. A known incompatible branch is an
// editor error even when its dependent field comes from a binding.
func TestStepConditionalFieldBindings(t *testing.T) {
	choices := []string{"add", "edit"}
	spec := Spec{Version: 1, Title: "edit", Parameters: []Parameter{
		{Name: "kind", Title: "operation", Type: "string", Required: true, Enum: choices},
		(Parameter{Name: "value", Title: "value", Type: "string"}).WithCondition(Condition{Selector: "kind", Allowed: []string{"edit"}, Required: []string{"edit"}}),
	}}
	r := Registry{Lookup: func(id string) (Spec, bool) { return spec, id == "notes.edit" }, Exists: func(id string) bool { return id == "notes.edit" }}
	for _, tc := range []struct {
		args                string
		key, required, good bool
	}{
		{`{"kind":"add"}`, false, true, false},
		{`{"kind":"edit"}`, false, true, true},
		{`{"kind":"edit"}`, false, false, false},
		{`{}`, true, true, true},
	} {
		step := Step{ID: "write", Command: "notes.edit", Version: 1, Arguments: json.RawMessage(tc.args), Bindings: []Binding{{Source: "input", Input: "text", Argument: "value"}}}
		d := &Definition{ID: "user.edit", Version: 1, Name: "edit", Kind: "preset", Parameters: []Input{{Name: "text", Type: "string", Required: tc.required}}}
		if tc.key {
			d.Parameters = append(d.Parameters, Input{Name: "mode", Type: "string", Required: true, Enum: choices})
			step.Bindings = append(step.Bindings, Binding{Source: "input", Input: "mode", Argument: "kind"})
		}
		d.Steps = []Step{step}
		all := map[string]*Definition{d.ID: d}
		issues := r.Validate(d, all)
		_, frozen := r.Freeze(d.ID, func(id string) *Definition { return all[id] })
		if (len(issues) == 0) != tc.good || (len(frozen) == 0) != tc.good {
			t.Fatal(tc, issues, frozen)
		}
	}
}
