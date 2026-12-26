package history

import (
	"encoding/json"
	"testing"
)

func TestReversibleSearchRequiresAnExplicitFilter(t *testing.T) {
	for _, v := range []string{"author", "message", "committer", "pickaxe", "code", "ref", "", "all"} {
		raw, _ := json.Marshal(v)
		err := CheckReversibleSearch(map[string]json.RawMessage{"kind": raw})
		want := v == "author" || v == "message" || v == "committer" || v == "pickaxe"
		if (err == nil) != want {
			t.Fatal(v, err)
		}
	}
	if CheckReversibleSearch(nil) == nil || CheckReversibleSearch(map[string]json.RawMessage{"kind": json.RawMessage("false")}) == nil {
		t.Fatal("untyped search")
	}
}
