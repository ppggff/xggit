package commandschema

import (
	"encoding/json"
	"strconv"
	"testing"
)

func TestDeclarationIsTheOnlySourceOfImplicitPage(t *testing.T) {
	const leaf = "extension.unknown"
	page := Parameter{Name: "page", Type: "string", Required: true}
	implicit := true
	lookups := 0
	r := Registry{Exists: func(id string) bool { return id == leaf }, Lookup: func(id string) (Spec, bool) {
		lookups++
		return Spec{Version: 1, Parameters: []Parameter{page}, ImplicitPage: implicit}, id == leaf
	}}
	d := &Definition{Version: 1, Name: "Run", ID: "user.seq", Kind: "composite", Steps: []Step{
		{ID: "a", Command: leaf, Version: 1, Arguments: json.RawMessage("{}")},
		{ID: "b", Command: leaf, Version: 1, Arguments: json.RawMessage("{}")},
	}}
	if issues := r.Validate(d, nil); len(issues) != 0 || lookups != 1 {
		t.Fatal(issues, lookups)
	}
	implicit = false
	if issues := r.Validate(d, nil); len(issues) != 2 || issues[0].Message != "缺少参数：page" || issues[1].Location != "steps[2]" || lookups != 2 {
		t.Fatal(issues, lookups)
	}
	d.Steps[0].Arguments = json.RawMessage(`{"page":"a"}`)
	d.Steps[1].Arguments = json.RawMessage(`{"page":null}`)
	if issues := r.Validate(d, nil); len(issues) != 1 || issues[0].Location != "steps[2]" || issues[0].Message != "page：参数不能为 null" {
		t.Fatal(issues)
	}
	d.Steps[1].Arguments = d.Steps[0].Arguments
	d.Steps[1].Version++
	if issues := r.Validate(d, nil); len(issues) != 1 || issues[0].Message != "引用命令版本不兼容" {
		t.Fatal(issues)
	}
}
func TestShortcutAndReferenceSyntax(t *testing.T) {
	if chord, letter, err := ParseChord(" Shift+Cmd+alt+P "); err != nil || chord != "cmd+alt+shift+p" || letter != "p" {
		t.Fatal(chord, letter, err)
	}
	for _, v := range []string{"cmd+alt+shift+ab", "cmd+alt+shift+0", "cmd+alt+shift+{", "cmd+shift+q", "cmd+alt+shift+q", "cmd+alt+shift+v", "cmd+alt+alt+k", "cmd+shift+alt+ä"} {
		if _, _, err := ParseChord(v); err == nil {
			t.Error(v)
		}
	}
	if !Identity("Ab_0-:.", 7) || Identity("Ab_0-:.", 6) || Identity("?", 1) || Identity("", 1) || UserID("other.x") || !UserID("user.x") {
		t.Fatal("invalid reference or length")
	}
}
func TestNestedParameterAndResultIsolation(t *testing.T) {
	d := &Definition{Parameters: []Input{{Name: "x", Type: "string", Enum: []string{"a"}}}, Steps: []Step{{Arguments: json.RawMessage("{}"), Bindings: []Binding{{Field: "status"}}}}}
	x := Clone(d)
	p := Parameters(x.Parameters)
	p[0].Enum[0] = "p"
	x.Steps[0].Bindings[0].Field = "error"
	x.Steps[0].Arguments[0] = '!'
	if x.Parameters[0].Enum[0] != "a" || !IsResultField(d.Steps[0].Bindings[0].Field) || IsResultField(x.Steps[0].Bindings[0].Field) || string(d.Steps[0].Arguments) != "{}" {
		t.Fatal(d, x, p)
	}
	if _, err := JSONPositions(`{"p":{"k":1,"k":2}}`); err == nil {
		t.Fatal("duplicate nested key")
	}
	if err := StrictJSON([]byte(`{"extra":0}`), &Definition{}); err == nil {
		t.Fatal("unknown field")
	}
}

func TestDependencyBudgetAndUnknownNestedLeaves(t *testing.T) {
	r := Registry{Lookup: func(id string) (Spec, bool) { return Spec{Version: 1}, id == "leaf" }, Exists: func(id string) bool { return id == "leaf" }}
	d := &Definition{Version: 1, Name: "run", ID: "user.top", Kind: "composite"}
	child := &Definition{Version: 1, Name: "child", ID: "user.child", Kind: "composite"}
	for i := 0; i < 9; i++ {
		s := Step{ID: strconv.Itoa(i), Command: "leaf", Version: 1, Arguments: json.RawMessage("{}")}
		child.Steps = append(child.Steps, s)
		s.Command = child.ID
		d.Steps = append(d.Steps, s)
	}
	catalog := map[string]*Definition{child.ID: child}
	if issues := r.Validate(d, catalog); len(issues) == 0 || issues[0].Location != "dependencies" {
		t.Fatal(issues)
	}
	d.Steps[0].ID = "!"
	if issues := r.Validate(d, catalog); len(issues) == 0 || issues[0].Location != "steps[1]" {
		t.Fatal(issues)
	}
	d.Steps[0].ID = "0"
	for i := range child.Steps {
		child.Steps[i].Command = "unknown"
	}
	if issues := r.Validate(d, catalog); len(issues) == 0 || issues[0].Location != "steps[1].user.child.steps[1]" {
		t.Fatal("missing nested command must block the parent", issues)
	}
}

func TestOnlyPublishedResultFieldsCanBeBound(t *testing.T) {
	for _, name := range []string{"requestId", "commandId", "status", "actionId", "repository", "page", "commit", "path"} {
		if !IsResultField(name) || IsResultField(name+" ") {
			t.Error(name)
		}
	}
	for _, name := range []string{"", "RequestId", "details", "error", "result", "step", "message", "output"} {
		if IsResultField(name) {
			t.Error(name)
		}
	}
}
