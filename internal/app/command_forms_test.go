package app

import (
	"testing"
	"xggit/internal/feature/sequence"

	"xggit/internal/feature"
)

func TestCommandFormPolicyTravelsWithTheDeclaration(t *testing.T) {
	a := &App{prefs: defaults()}
	for _, id := range []string{"commands.library.open", "commands.library.select"} {
		if v := a.commandFormDefaults(id); v["target"] != "ui.state" {
			t.Fatal("empty library lost its default selection", id, v)
		}
	}

	for _, id := range []string{"history.search", "history.undo", "history.redo", "clipboard.copy", "navigation.files.open", "reader.control", "commands.output", "theme.cancel", "updates.cancel"} {
		d, ok := findCommand(id)
		if !ok {
			t.Fatal(id)
		}
		other := d
		other.ID = "unrelated.action"
		for _, v := range []commandInput{{}, {Scope: "page"}, {Kind: "operation"}, {Scope: "panel"}} {
			if commandNeedsPage(other, v) != commandNeedsPage(d, v) || commandNeedsForm(other) != commandNeedsForm(d) {
				t.Fatal(id, v)
			}
		}
	}
	for _, d := range commandDefinitions() {
		if d.form.previewState != (d.ID == "ui.state") {
			t.Errorf("preview policy for %q", d.ID)
		}
	}
	for _, tc := range []struct{ id, activation string }{
		{"ui.state", "commands.open"}, {"commands.open", "commands.open"}, {"settings.open", "settings.open"},
		{"commands.library.open", "commands.library.open"}, {"page.cancel", "page.cancel"}, {"repo.close", "repo.close"},
		{"page.close", "page.close"}, {"page.refresh", "page.refresh"}, {"page.query.retry", "page.query.retry"},
		{"history.search", "commands.open"}, {"search-history", "history.search"}, {"search-code", "code.search"},
	} {
		id, args := navigatorActivation(navCandidate{Kind: "command", Command: tc.id, Target: "term"})
		if id != tc.activation || (tc.id == "ui.state" || tc.id == "history.search") && args.Target != tc.id {
			t.Errorf("navigation to %q selected %q with %v", tc.id, id, args)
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

func TestAdmissionUsesOnlyTheDeclaredTargetSelectors(t *testing.T) {
	for _, tc := range []struct {
		id, source string
		page       bool
	}{
		{"clipboard.copy", `{"kind":"message","scope":"message-panel"}`, false},
		{"clipboard.copy", `{"kind":"command-result"}`, false},
		{"clipboard.copy", `{"kind":"operation","scope":"page"}`, false},
		{"clipboard.copy", `{"kind":"hash"}`, true},
		{"layout.panel", `{"panel":"sidebar","visible":false}`, false},
		{"layout.panel", `{"panel":"files","visible":true}`, true},
		{"editor.configure", `{"scope":"defaults"}`, false},
		{"editor.configure", `{"scope":"page"}`, true},
	} {
		d, ok := findCommand(tc.id)
		args, err := parseCommandArguments(d, []byte(tc.source))
		if !ok || err != nil || commandNeedsPage(d, args) != tc.page {
			t.Fatal(tc, err)
		}
	}
}

func TestCommandExecutionAndWindowPoliciesAgree(t *testing.T) {
	for _, d := range commandDefinitions() {
		f := d.form
		if f.opensNavigator != (d.ID == "navigation.open") || f.closesCommands != (d.ID == "navigation.open" || d.ID == "commands.library.open" || d.ID == "commands.definition.new" || d.ID == "commands.definition.edit") {
			t.Error("panel coordination", d.ID)
		}
		if (f.replay == sequence.Undo) != (d.ID == "history.undo") || (f.replay == sequence.Redo) != (d.ID == "history.redo") || f.cancelPage != (d.ID == "page.cancel") {
			t.Error("command context", d.ID)
		}
	}
	for _, f := range registeredFeatures() {
		for _, c := range f.commands {
			if c.SharedResults != (c.ID == "search.navigate" || c.ID == "search.open") {
				t.Error("results", c.ID)
			}
		}
	}
}
