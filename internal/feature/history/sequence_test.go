package history

import (
	"encoding/json"
	"testing"
	"xggit/internal/feature"
)

func TestSearchMovementCannotChangeFilterInputs(t *testing.T) {
	step := Plan{Direction: "next", Mode: "step"}
	if err := step.ValidateAction(); err != nil {
		t.Fatal(err)
	}
	blank := ""
	for _, args := range []Plan{{Direction: "next", Mode: "pin"}, {Direction: "next", Query: &blank}, {Mode: "step", Kind: "author"}} {
		if err := args.ValidateAction(); err == nil {
			t.Fatal("ambiguous movement", args)
		}
	}
}

func TestReversibleSearchRequiresAnExplicitFilter(t *testing.T) {
	rule := feature.GroupCondition{Argument: "kind", Check: CheckReversibleSearch}
	for _, v := range []string{"author", "message", "committer", "pickaxe", "code", "ref", "", "all"} {
		raw, _ := json.Marshal(v)
		err := rule.Resolved(map[string]json.RawMessage{"kind": raw})
		want := v == "author" || v == "message" || v == "committer" || v == "pickaxe"
		if (err == nil) != want {
			t.Fatal(v, err)
		}
	}
	if rule.Resolved(nil) == nil || rule.Resolved(map[string]json.RawMessage{"kind": json.RawMessage("false")}) == nil {
		t.Fatal("untyped search")
	}
}
