package app

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

func TestCommandFormPolicyTravelsWithTheDeclaration(t *testing.T) {
	for _, id := range []string{"history.search", "history.undo", "history.redo", "clipboard.copy", "navigation.files.open", "reader.control", "commands.output", "theme.cancel", "updates.cancel"} {
		d, ok := findCommand(id)
		if !ok {
			t.Fatal(id)
		}
		other := d
		other.ID = "unrelated.action"
		for _, v := range []cmdexec.Args{{}, {Scope: "page"}, {Kind: "operation"}, {Scope: "panel"}} {
			if commandNeedsPage(other, v) != commandNeedsPage(d, v) || commandNeedsForm(other) != commandNeedsForm(d) {
				t.Fatal(id, v)
			}
		}
	}
	rules := commandForms{}
	rules.register(func(f *commandForm) { f.direct = true }, "extension.call")
	table := []commandDefinition{{UICommandSpec: UICommandSpec{ID: "extension.call", Parameters: []feature.Parameter{{Name: "target"}}}}}
	rules.attach(table)
	if commandNeedsForm(table[0]) || !table[0].form.direct {
		t.Fatal("registration lost")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("unmatched policy")
		}
	}()
	rules.register(func(f *commandForm) { f.direct = true }, "missing")
	rules.attach(table)
}
