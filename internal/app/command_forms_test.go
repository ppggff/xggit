package app

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"xggit/internal/cmdexec"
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
		want := feature.KeepWindows
		switch d.ID {
		case "navigation.open":
			want = feature.ShowNavigator
		case "commands.library.open", "commands.definition.new", "commands.definition.edit", "search.open":
			want = feature.DismissCommandPanel
		case "message.open":
			want = feature.DismissCommandPanelAndLibrary
		}
		if d.windows != want {
			t.Error("panel coordination", d.ID, d.windows, want)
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
				if value := fields[param.Name]; value != "" && len(param.Enum) != 0 && !slices.Contains(param.Enum, value) {
					t.Errorf("%s.%s has invalid default %q", d.ID, param.Name, value)
				}
				delete(fields, param.Name)
				active, required := param.DraftRole(untouched)
				shown := d.form.visible.Shows(param.Name, untouched, a.panelList)
				raw := submitted[param.Name]
				if !active || !shown && !param.Provided && !required {
					if raw != nil {
						t.Fatalf("%s submits inactive field %s", d.ID, param.Name)
					}
				} else if param.Provided {
					if param.Name != "page" || !required || shown {
						t.Fatalf("%s has ambiguous provider for %s", d.ID, param.Name)
					}
					expected := untouched[param.Name]
					var actual string
					if expected == "" && raw != nil || expected != "" && (json.Unmarshal(raw, &actual) != nil || actual != expected) {
						t.Fatalf("%s host target got %s, want %q", d.ID, raw, expected)
					}
				}
				if d.form.suggest == nil {
					continue
				}
				if _, offered := d.form.suggest(param.Name); !offered {
					continue
				}
				items := a.commandSuggestions(d.ID, param.Name).IDs
				if len(items) > 0 {
					want := slices.Clone(items)
					items[0] = "modified by form"
					if got := a.commandSuggestions(d.ID, param.Name).IDs; !slices.Equal(got, want) {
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

func TestNewCommandFormsKeepOnlyValidEnumDefaults(t *testing.T) {
	a, _, _, _ := keyboardFixture(t)
	for _, tc := range []struct {
		id, field, old, want, choice string
		required                     bool
	}{
		{"automation.report", "kind", "commit", "", "show", true},
		{"commands.definition.new", "kind", "commit", "", "preset", true},
		{"interface.zoom", "direction", "all", "", "in", true},
		{"theme.role.move", "direction", "all", "", "next", true},
		{"panel.close", "panel", "sidebar", "commands", "settings", true},
		{"history.find", "direction", "all", "", "previous", false},
		{"reader.control", "direction", "all", "", "next", false},
	} {
		t.Run(tc.id, func(t *testing.T) {
			openTestPanel(t, a, "commands.open", formExample{Target: tc.id})
			d, ok := findCommand(tc.id)
			if !ok || a.commandPanel.ID() != tc.id || a.commandPanel.Value(tc.field) != tc.want {
				t.Fatal("new form", a.commandPanel.ID(), a.commandPanel.Values())
			}
			submission := func() (any, error) {
				t.Helper()
				raw := a.panelCommandArguments(d.UICommandSpec)
				var args map[string]any
				if err := json.Unmarshal(raw, &args); err != nil {
					t.Fatal(err)
				}
				_, err := parseCommandArguments(d, raw)
				return args[tc.field], err
			}
			value, err := submission()
			if tc.required {
				if value != tc.want || (err != nil) != (tc.want == "") {
					t.Fatal("required choice must match the form and be filled before execution", value, err)
				}
			} else if value != nil {
				t.Fatal("optional direction should be omitted", value)
			}

			fields := []cmdexec.FormField{{Name: tc.field, Value: tc.choice}}
			if tc.id == "reader.control" {
				fields = append(fields, cmdexec.FormField{Name: "scope", Value: "page"}, cmdexec.FormField{Name: "mode", Value: "find.move"})
			}
			auxiliaryRun(t, a, "commands.form", formExample{Mode: "edit", Fields: fields})
			if value, err = submission(); err != nil || value != tc.choice {
				t.Fatal("explicit choice", value, err)
			}

			saved := a.snapshotCommandPanel()
			saved.Values[tc.field] = tc.old
			want := maps.Clone(saved.Values)
			b := &App{prefs: defaults()}
			b.restoreCommandPanel(saved)
			if got := b.snapshotCommandPanel(); !got.Open || got.ID != tc.id || !maps.Equal(got.Values, want) || b.commands.Count() != 0 {
				t.Fatal("restoration changed or replayed the draft", got.Values)
			}
		})
	}
}

func TestControlAddressAndAvailabilityMatchEveryFullDefinition(t *testing.T) {
	for i := range commandObservationCount() {
		d := commandDefinitionAt(i)
		wantRepo, wantPage := feature.AddressFields(d.Parameters)
		repo, page := commandTargetPolicy(d.ID).AddressFields()
		if repo != wantRepo || page != wantPage || commandSummaryFor(d.ID) != d.summary() {
			t.Fatal("control and submitted declaration diverged", d.ID, repo, page, wantRepo, wantPage)
		}
	}
	if r, p := commandTargetPolicy("not.registered").AddressFields(); r || p || commandSummaryFor("not.registered") != (commandSummary{}) {
		t.Fatal("unknown command obtained address fields")
	}
}
