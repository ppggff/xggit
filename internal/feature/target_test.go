package feature

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/commandschema"
)

func TestTargetPolicyAddressProvidersAndLifetime(t *testing.T) {
	raw := []Parameter{{Name: "page", Title: "Page", Type: "string"}}
	for _, tc := range []struct {
		d                                       Definition
		required, provided, observed, available bool
	}{
		{Definition{Needs: NeedsPage}, true, false, true, true},
		{Definition{Needs: NeedsPage, Target: TargetPolicy{Page: NoPageAddress}}, false, false, false, true},
		{Definition{Needs: NeedsRepository, Target: TargetPolicy{Page: NamedPage}}, true, false, true, true},
		{Definition{Target: TargetPolicy{Page: BoundPage}}, true, true, true, true},
		{Definition{}, false, false, true, false},
	} {
		d := tc.d
		d.Parameters = raw
		policy, fields, repo, page := d.TargetParameters()
		input := CommandInput{Page: "p"}
		if policy.UsesPage(input) != tc.required || policy.NeedsAddress(input) != tc.required || policy.TracksAddress(input) != tc.observed || page != tc.available || repo != tc.available || fields[0].Required != tc.required || fields[0].Provided != tc.provided {
			t.Fatal(d, fields, repo, page)
		}
		if raw[0].Required || raw[0].Provided {
			t.Fatal("source metadata mutated")
		}
	}
	d := Definition{Parameters: raw, Target: TargetPolicy{Page: CurrentIfOmitted, WhenPage: ByPageScope, Subject: CommandOutput.Fixed}}
	policy, _, _, _ := d.TargetParameters()
	if !policy.ReadSelectors() || policy.Subject(CommandInput{}) != CommandOutput {
		t.Fatal("subject discarded")
	}
	for _, tc := range []struct {
		scope                string
		present, used, needs bool
	}{
		{"page", false, true, false}, {"page", true, true, true}, {"command-output", true, false, false}, {"definition", false, false, false},
	} {
		input := CommandInput{Scope: tc.scope, Present: map[string]bool{"page": tc.present}}
		if policy.UsesPage(input) != tc.used || policy.NeedsAddress(input) != tc.needs || policy.TracksAddress(input) != tc.used {
			t.Fatal(tc)
		}
	}
	fields := map[string]json.RawMessage{"panel": []byte(`"side"`), "scope": []byte(`"page"`), "kind": []byte(`"choice"`)}
	v, err := Selectors(fields)
	draft := map[string]string{"panel": "side", "scope": "page", "kind": "choice"}
	if err != nil || !reflect.DeepEqual(v, TargetValues(func(name string) string { return draft[name] })) {
		t.Fatal(v, err)
	}
	for _, key := range []string{"panel", "scope", "kind"} {
		saved := fields[key]
		fields[key] = []byte(`false`)
		if _, err := Selectors(fields); err == nil {
			t.Fatal(key)
		}
		fields[key] = saved
	}
}

func TestTargetDeclarationRejectsContradictoryProviders(t *testing.T) {
	for _, d := range []Definition{
		{Target: TargetPolicy{Interrupt: WithinPage + 1}},
		{Target: TargetPolicy{Page: CurrentIfOmitted}},
		{Target: TargetPolicy{Page: BoundPage, WhenPage: ByPageScope}},
		{Target: TargetPolicy{WhenPage: ByPageScope}},
		{Target: TargetPolicy{Page: PageUse(255)}},
		{Parameters: []Parameter{{Name: "key", IntentKey: true, Type: "boolean"}}},
		{Parameters: []Parameter{{Name: "a", IntentKey: true, Type: "string"}, {Name: "b", IntentKey: true, Type: "string"}}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("invalid target admitted", d)
				}
			}()
			d.TargetParameters()
		}()
	}
	type model struct {
		Page  string `json:"page"`
		Other string `json:"other"`
	}
	for _, p := range []Parameter{{Name: "other", Type: "string", Title: "x", Required: true, Provided: true}, {Name: "page", Title: "x", Type: "string", Provided: true}} {
		if ValidateParameters([]Parameter{p}, reflect.TypeFor[model]()) == nil {
			t.Fatal("non-address provider", p)
		}
	}
	for _, tc := range []struct {
		raw   string
		limit int
		want  bool
	}{{`{"page":42}`, 0, true}, {`{"page":"text"}`, 0, false}, {`{"page":42}`, 2, false}} {
		if QueryTypeMismatch([]byte(tc.raw), reflect.TypeFor[model](), tc.limit) != tc.want {
			t.Fatal(tc)
		}
	}
}

func TestTargetSelectorRequiresTextAndExistingFields(t *testing.T) {
	type args struct {
		Kind uint64 `json:"kind"`
	}
	model := reflect.TypeFor[args]()
	integer := Parameter{Name: "kind", Title: "Kind", Type: "integer"}
	if _, err := ParseCommandInput([]byte(`{"kind":1}`), []Parameter{integer}, 0, model, false, true); err == nil {
		t.Fatal("numeric kind treated as a textual selector")
	}
	bad := integer.WithCondition(commandschema.Condition{Selector: "notDeclared", Present: true})
	if err := ValidateParameters([]Parameter{bad}, model); err == nil {
		t.Fatal("unbound condition on numeric field")
	}
}
