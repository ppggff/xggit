package palette

import (
	"testing"
	"xggit/internal/feature"
)

func TestCommandListKeepsRegistryOrderAndDynamicDisabledReason(t *testing.T) {
	v := ObserveCommands(2, func(i int) (string, string, string, bool) {
		if i == 0 {
			return "get", "Get", "", true
		}
		return "put", "Put", "blocked", false
	}, func() []feature.CommandSpec {
		return []feature.CommandSpec{{ID: "user", Title: "User", Disabled: "custom"}}
	})
	if v.Count() != 3 || v.Builtins[0][2] != "query" || v.Builtins[1][2] != "action" {
		t.Fatal(v)
	}
	for i, want := range [][3]string{{"get", "Get", ""}, {"put", "Put", "blocked"}, {"user", "User", "custom"}} {
		id, title, disabled := v.Choice(i)
		if [3]string{id, title, disabled} != want {
			t.Fatal(i, id, title, disabled)
		}
	}
}

func TestObservedPanelOwnsArgumentValues(t *testing.T) {
	p := State{open: true, id: "test", values: map[string]string{"value": "draft"}, resultJSON: "{}", outputExpanded: true, outputLimited: true}
	got := ObservePanel(p, "run", "doc")
	if !got.Open || got.ID != "test" || got.Form.Fields != 1 || got.Output.ProjectionToken != "doc" || !got.Output.Expanded || !got.Output.Limited || got.Output.Bytes != 2 || got.Output.PreviewLimit != PreviewBytes {
		t.Fatal(got)
	}
	got.Values["value"] = "changed"
	if p.Value("value") != "draft" {
		t.Fatal("borrowed arguments")
	}
}
