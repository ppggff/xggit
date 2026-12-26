package palette

import (
	"strings"
	"testing"
)

func TestSourceDiagnosticsKeepPublicTypeNames(t *testing.T) {
	for _, item := range []struct{ source, want string }{
		{`{"parameters":true}`, "[]app.definitionParameter"},
		{`{"steps":true}`, "[]app.definitionSourceStep"},
		{`{"steps":[{"bindings":true}]}`, "[]app.definitionBinding"},
		{`{"parameters":[42]}`, "app.definitionParameter"},
		{`{"steps":[42]}`, "app.definitionSourceStep"},
		{`{"steps":[{"bindings":[42]}]}`, "app.definitionBinding"},
		{`{"name":true}`, "string"},
	} {
		_, issues := compileDefinitionSource(&Draft{Source: &item.source})
		if len(issues) != 1 || !strings.HasPrefix(issues[0].Location, "source:") || !strings.HasSuffix(issues[0].Message, " of type "+item.want) {
			t.Error(item, issues)
		}
	}
	unknown := `{"commandschema.Input":"untouched"}`
	if _, issues := compileDefinitionSource(&Draft{Source: &unknown}); len(issues) != 1 || !strings.Contains(issues[0].Message, "commandschema.Input") {
		t.Fatal(issues)
	}
}
func TestInMemoryDraftCopiesRetainVersionsWithoutBorrowing(t *testing.T) {
	id := "user.d"
	drafts := map[string]*Draft{id: {ID: id, Steps: []StepDraft{{ID: "step", Command: "one"}}}}
	b := Book{}.WithDrafts(drafts)
	drafts[id].Steps[0].Command = "two"
	if b.Draft(id).Steps[0].Command != "one" || b.Draft(id).epoch != 0 || b.Revision() != 0 || b.SameDraft(id, drafts[id]) {
		t.Fatal(b)
	}
	if v := b.Restore(b.Save()); v.Draft(id) == nil || v.SameDraft(id, b.Draft(id)) || v.Draft(id).epoch != 1 || v.Revision() != 1 {
		t.Fatal("restore must renew the draft")
	}
}
