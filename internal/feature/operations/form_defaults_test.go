package operations

import (
	"testing"
)

func TestOperationCommandDefaultsSelectOnlyTheExpandedEntry(t *testing.T) {
	var s State
	v := map[string]string{}
	FilterDefaults(v, s)
	TargetDefaults(v, s, false)
	if v["query"] != s.Query() || v["result"] != s.Result() || v["scope"] != s.Scope() || v["visible"] != "" {
		t.Fatal(v)
	}
	TargetDefaults(v, s, true)
	if v["visible"] != "true" || v["target"] != s.Expanded() {
		t.Fatal(v)
	}
}
