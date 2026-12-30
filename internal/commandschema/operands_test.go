package commandschema

import "testing"

func TestOperandBindingsRetainInputsButNeverInventEarlierOutput(t *testing.T) {
	child := &Definition{ID: "user.child", Steps: []Step{{
		Command: "clipboard.copy", Arguments: []byte(`{"scope":"page","flag":false}`),
		Bindings: []Binding{{Source: "input", Input: "what", Argument: "kind"}, {Source: "step", Step: "first", Argument: "target", Field: "page"}},
	}}}
	root := &Definition{ID: "user.root", Parameters: []Input{{Name: "which"}}, Steps: []Step{
		{Command: child.ID, Arguments: []byte(`{"what":"cli-usage"}`)},
		{Command: child.ID, Arguments: []byte(`{}`), Bindings: []Binding{{Source: "input", Input: "which", Argument: "what"}}},
	}}
	catalog := map[string]*Definition{child.ID: child, root.ID: root}
	ops := root.Operands(catalog)
	if len(ops) != 2 || ops[0].Command != "clipboard.copy" || ops[0].Value("scope", nil) != "page" || ops[0].Value("target", nil) != "" || ops[0].Value("flag", nil) != "" {
		t.Fatal(ops)
	}
	root.Steps[0].Arguments = []byte(`{"what":"hash"}`)
	for _, value := range []string{"hash", "message"} {
		read := func(name string) string {
			if name != "which" {
				t.Fatal(name)
			}
			return value
		}
		if ops[0].Value("kind", read) != "cli-usage" || ops[1].Value("kind", read) != value {
			t.Fatal("aliased a catalog or cached a draft", value)
		}
	}
	for _, bad := range []Step{{Command: "user.absent", Arguments: []byte("{}")}, {Command: "clipboard.copy", Arguments: []byte("[")}, {Command: root.ID, Arguments: []byte("{}")}} {
		root.Steps = []Step{bad}
		if root.Operands(catalog) != nil {
			t.Fatal("partial plan escaped", bad.Command)
		}
	}
}
