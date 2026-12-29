package app

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"xggit/internal/feature"
	"xggit/internal/feature/sequence"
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
	rules.add("extension.call", commandForm{direct: true})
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
	rules.add("missing", commandForm{direct: true})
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

func TestCommandFormsRejectSplitRegistration(t *testing.T) {
	rules := commandForms{}
	add := addForm(rules.add)
	add.share(commandForm{direct: true}, "example.first", "example.second")
	defer func() {
		if recover() == nil || !rules["example.first"].direct || rules["example.first"].hideTask || !rules["example.second"].direct {
			t.Fatal("a second registration replaced or amended a complete policy")
		}
	}()
	add("example.first", commandForm{hideTask: true})
}

// All form readers must work before the first repository and with a live
// owner. A draft can be edited independently of the next invocation.
func TestDeclaredFormsUseDetachedDefaultsAndSuggestions(t *testing.T) {
	withPage, _, _, _ := keyboardFixture(t)
	for _, a := range []*App{{prefs: defaults()}, withPage} {
		count, owner, panel := a.commands.Len(), a.current(), a.commandPanel.State
		for _, d := range commandDefinitions() {
			fields := a.commandFormDefaults(d.ID)
			untouched := maps.Clone(fields)
			a.commandPanel.State = panel.WithForm(d.ID, fields)
			var submitted map[string]json.RawMessage
			if err := json.Unmarshal(a.panelCommandArguments(d.UICommandSpec), &submitted); err != nil {
				t.Fatal(d.ID, err)
			}
			for _, param := range d.Parameters {
				delete(fields, param.Name)
				if !d.form.visible.Shows(param.Name, untouched, a.panelList) && submitted[param.Name] != nil {
					t.Fatalf("%s submits hidden field %s", d.ID, param.Name)
				}
				if d.form.suggest == nil {
					continue
				}
				if _, offered := d.form.suggest(param.Name); !offered {
					continue
				}
				items := a.commandSuggestions(d.ID, param.Name)
				if len(items) > 0 {
					want := slices.Clone(items)
					items[0] = "modified by form"
					if got := a.commandSuggestions(d.ID, param.Name); !slices.Equal(got, want) {
						t.Fatalf("%s.%s leaked mutable suggestions", d.ID, param.Name)
					}
				}
			}
			if len(fields) != 0 || !maps.Equal(untouched, a.commandPanel.Values()) {
				t.Fatal("undeclared fields or shared draft", d.ID)
			}
			a.commandPanel.State = panel
			if !maps.Equal(untouched, a.commandFormDefaults(d.ID)) || a.commands.Len() != count || a.current() != owner {
				t.Fatal("form changed its defaults, executed a command or switched repository", d.ID)
			}
		}
	}
}
