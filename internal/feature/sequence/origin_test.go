package sequence

import (
	"encoding/json"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

func TestConditionalOutputAndNestedInputOwnership(t *testing.T) {
	step := commandschema.Step{ID: "use", Arguments: json.RawMessage("{}"), Bindings: []commandschema.Binding{{Source: "step", Step: "selected", Field: "page", Argument: "dest"}}}
	f := frame{results: map[string]Step{"selected": {Status: "completed"}}}
	for _, out := range []map[string]string{nil, {"path": "file"}, {"page": ""}} {
		f.results["selected"] = Step{Status: "completed", Outputs: out}
		if _, err := Arguments(nil, f.results, step); err == nil {
			t.Fatal(out)
		}
	}
	proof := Origin{Owner: cmdkernel.Owner{PageID: "p", RepoIdentity: "repo"}, Instance: 77}
	f.remember("selected", proof)
	child := frame{inputOrigins: f.sources(step)}
	bound := child.sources(commandschema.Step{Bindings: []commandschema.Binding{{Source: "input", Input: "dest", Argument: "page"}, {Source: "input", Input: "ordinary", Argument: "query"}}})
	proof.Field = commandschema.Page
	if len(bound) != 1 || bound["page"] != proof {
		t.Fatal(bound)
	}
}
