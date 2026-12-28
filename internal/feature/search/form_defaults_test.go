package search

import (
	"testing"
	"xggit/internal/pagekind"
)

func TestCommandInputsRespectThePageAndField(t *testing.T) {
	v := map[string]string{}
	if InputField("kind", v, func() pagekind.List { return pagekind.Matches }) || !InputField("kind", v, func() pagekind.List { return pagekind.NoList }) || !InputField("regexp", v, nil) {
		t.Fatal("search input")
	}
	v["target"] = "other"
	if InputField("regexp", v, nil) || !InputField("query", v, nil) {
		t.Fatal(v)
	}
	InitialKind(v, pagekind.Search)
	SelectionDefaults(v, pagekind.NoList, nil)
	if v["kind"] != "code" || v["projectionToken"] != "" || v["mode"] != "replace" {
		t.Fatal(v)
	}
	SelectionDefaults(v, pagekind.Matches, func() (string, string) { return "v", "s" })
	RecordDefaults(v, []Record{{ID: "first"}, {ID: "second"}})
	if v["selectionToken"] != "s" || v["target"] != "first" {
		t.Fatal(v)
	}
	RecordDefaults(v, nil)
	if v["target"] != "" {
		t.Fatal(v)
	}
}
