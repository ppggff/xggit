package commandschema

import (
	"encoding/json"
	"testing"
)

func TestSourcesAreTypedThroughEveryUseOfAnInput(t *testing.T) {
	for _, p := range []Parameter{{Name: "page", Type: "integer"}, {Name: "query", Type: "string", Enum: []string{"a"}}, {Name: "projectionToken", Type: "string"}, {Name: "target", Type: "string"}} {
		if p.Sources() != 0 {
			t.Fatal(p)
		}
	}
	for k, v := range map[string]Outputs{"repository": Repository, "action": ActionID, "oid": Commit, "requestId": RequestID, "page": Page, "query": AllOutputs} {
		if (Parameter{Name: k, Type: "string"}).Sources() != v {
			t.Fatal(k)
		}
	}
	r := Registry{Lookup: func(id string) (Spec, bool) {
		return Spec{Outputs: Envelope | Page, Parameters: []Parameter{{Name: "page", Type: "string"}, {Name: "query", Type: "string"}, {Name: "oid", Type: "string"}}}, id == "use"
	}}
	consume := func(cmd, argument string) Step {
		return Step{Command: cmd, Arguments: json.RawMessage("{}"), Bindings: []Binding{{Source: "input", Input: "x", Argument: argument}}}
	}
	inner := &Definition{ID: "user.child", Steps: []Step{consume("use", "query"), consume("use", "page")}}
	outer := &Definition{ID: "user.parent", Steps: []Step{consume(inner.ID, "x")}}
	catalog := map[string]*Definition{inner.ID: inner, outer.ID: outer}
	assert := func(want Outputs) {
		t.Helper()
		budget := 256
		if got := r.inputSources(outer, "x", catalog, &budget, 1); got != want {
			t.Fatal(got, want)
		}
	}
	assert(Page)
	if got := r.finalOutputs(outer, catalog); got != Envelope|ActionID|Page {
		t.Fatal(got)
	}
	inner.Steps = append(inner.Steps, consume("use", "oid"))
	assert(0)
	inner.Steps = []Step{consume(outer.ID, "x")}
	assert(0)
	if got := r.finalOutputs(outer, catalog); got != Envelope|ActionID {
		t.Fatal(got)
	}
}
