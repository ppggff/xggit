package app

import (
	"encoding/json"
	"fmt"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/commandschema"
	"xggit/internal/feature/sequence"
)

// Both entry paths receive the original bytes. Normalizing a map before
// calling the command would hide the duplicate keys under test.
func TestBatchTreeInputIsAtomicAcrossCommandAndDefinition(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Expanded: cmdexec.Bool(true)})
	if !p.files.Opened("deep") || !p.files.Opened("deep/nested") {
		t.Fatal("need two expanded directories")
	}
	for _, next := range []string{
		`{"target":"deep/nested"}`, `{"target":"deep/nested","expanded":null}`,
		`{"target":"deep/nested","expanded":false,"exp\u0061nded":true}`,
		`{"target":"deep/nested","expanded":"false"}`, `{"target":"deep/nested","expanded":true,"extra":false}`,
		`null`, `{}`, `1`,
	} {
		raw := fmt.Sprintf(`{"page":%q,"tree":"files","treeChanges":[{"target":"deep","expanded":false},%s]}`, p.ID(), next)
		d := &commandschema.Definition{ID: "user.check", Name: "batch", Kind: "preset", Version: 1, Steps: []commandschema.Step{{ID: "one", Command: "tree.expand", Version: 1, Arguments: json.RawMessage(raw)}}}
		before := a.commands.Len()
		r := wait(a.ExecuteUICommand(commandRequest("tree.expand", raw)))
		if issues := commandSchemas().Validate(d, nil); len(issues) == 0 || r.Status != "rejected" || len(r.Receipts) != 0 || len(r.Tasks) != 0 || before != a.commands.Len() || !p.files.Opened("deep") || !p.files.Opened("deep/nested") {
			t.Errorf("row %s: direct %s, definition %v, effects %d", next, r.Status, issues, len(r.Receipts))
		}
	}
	// Overlap is a live directory constraint, not a type error. It still
	// needs to be rejected before any of the validated changes is installed.
	overlap := fmt.Sprintf(`{"page":%q,"tree":"files","treeChanges":[{"target":"deep","expanded":false},{"target":"deep","expanded":true}]}`, p.ID())
	if r := wait(a.ExecuteUICommand(commandRequest("tree.expand", overlap))); r.Status != "rejected" || len(r.Receipts) != 0 || len(r.Tasks) != 0 || !p.files.Opened("deep") || !p.files.Opened("deep/nested") {
		t.Fatal("overlapping row changed a directory", r.Status, r.Error)
	}
	raw := fmt.Sprintf(`{"treeChanges":[{"expanded":false,"target":"deep"},{"target":"deep/nested","expanded":true}],"tree":"files","page":%q}`, p.ID())
	r := wait(a.ExecuteUICommand(commandRequest("tree.expand", raw)))
	if r.Status != "completed" || p.files.Opened("deep") || !p.files.Opened("deep/nested") {
		t.Fatalf("valid pair: %s %v", r.Status, r.Error)
	}
}

func TestBatchAmbiguousTargetAndFilterNeverOverwrite(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "files.filter", filesExample{Page: p.ID(), Query: cmdexec.Text("keep")})
	readRun(t, a, wait, "file.history", tabExample{Revision: p.CommitID(), Path: "README.md"})
	other := a.current().current()
	for _, raw := range []string{
		fmt.Sprintf(`{"page":%q,"page":%q,"query":"last"}`, p.ID(), other.ID()),
		fmt.Sprintf(`{"p\u0061ge":%q,"page":%q,"query":"last"}`, p.ID(), other.ID()),
		fmt.Sprintf(`{"query":"first","page":%q,"query":"last"}`, p.ID()),
		fmt.Sprintf(`{"page":%q,"query":null,"query":"last"}`, p.ID()),
	} {
		r := wait(a.ExecuteUICommand(commandRequest("files.filter", raw)))
		if r.Status != "rejected" || r.Error == nil || r.Error.Code != "invalid_arguments" || len(r.Receipts) > 0 || p.files.Options().Filter() != "keep" || other.files.Options().Filter() != "" {
			t.Errorf("%s: %s %v", raw, r.Status, r.Error)
		}
	}
	r := wait(a.ExecuteUICommand(commandRequest("files.filter", fmt.Sprintf(`{"query":"","page":%q}`, p.ID()))))
	if r.Status != "completed" || p.files.Options().Filter() != "" {
		t.Fatal("explicit clearing was lost", r.Error)
	}
}

// The same pure checks must govern a draft, a saved preset and its expanded
// grouped or nested execution. Runtime permissions still belong to the leaf.
func TestBatchEligibilityAcrossCatalogAndFreeze(t *testing.T) {
	reg := commandSchemas()
	totals := map[string]int{}
	for _, d := range commandDefinitions() {
		spec, _ := reg.Lookup(d.ID)
		raw, _ := json.Marshal(requiredSample(spec.Parameters))
		if spec.Standalone {
			totals["standalone"]++
		}
		if spec.Reversible && d.formalRoute.query == nil {
			totals["group-actions"]++
		}
		if d.formalRoute.query != nil {
			totals["queries"]++
		}
		for _, mode := range []string{"ordinary", "nested", "group", "missing"} {
			child := &commandschema.Definition{ID: "user.sample", Name: "child", Kind: "preset", Version: 1, Revision: 1, Steps: []commandschema.Step{{ID: "one", Command: d.ID, Version: spec.Version, Arguments: raw}}}
			top := child
			catalog := map[string]*commandschema.Definition{child.ID: child}
			want := !spec.Standalone
			switch mode {
			case "group":
				top.Undo = "group"
				want = want && spec.Reversible
				if d.ID == "history.search" {
					top.Steps[0].Arguments = json.RawMessage(`{"kind":"message"}`)
				}
			case "nested":
				top = &commandschema.Definition{ID: "user.parent", Name: "parent", Kind: "preset", Version: 1, Revision: 1, Steps: []commandschema.Step{{ID: "call", Command: child.ID, Version: 1, Arguments: json.RawMessage("{}")}}}
				catalog[top.ID] = top
			case "missing":
				values := requiredSample(spec.Parameters)
				if _, required := values["page"]; required && !spec.ImplicitPage {
					want = false
				}
				delete(values, "page")
				top.Steps[0].Arguments, _ = json.Marshal(values)
			}
			issues := reg.Validate(top, catalog)
			_, err := sequence.Freeze(top.ID, reg, func(id string) *commandschema.Definition { return catalog[id] }, undoCapacity)
			if (len(issues) == 0) != want || (err == nil) != want {
				t.Errorf("%s %s: want %t, validated: %v, freeze: %v", d.ID, mode, want, issues, err)
			}
			if want {
				totals[mode]++
			}
		}
	}
	t.Log(totals)
}

// Old stores could contain standalone actions in saved presets. Keep the
// bytes and editable source but do not offer the shortcut or start a run.
func loadUnsupportedSequence(t *testing.T, a *App) string {
	t.Helper()
	raw := json.RawMessage(`{"id":"user.legacy","version":1,"revision":1,"name":"Restart","kind":"preset","shortcut":"cmd+alt+shift+k","steps":[{"id":"old","command":"app.restart","version":1,"arguments":{}}]}`)
	_, key := a.commandBook.store.Snapshot()
	if err := a.commandBook.store.Replace(key, []json.RawMessage{raw}); err != nil {
		t.Fatal(err)
	}
	rows, key := a.commandBook.store.Snapshot()
	a.commandBook.Book = a.commandBook.Load(rows, key, commandSchemas())
	id := "user.legacy"
	if e := a.commandBook.Entry(id); e == nil || e.Record == nil || len(e.Issues) == 0 || a.savedDefinitionShortcut(id) != "" || a.commandBook.Ready(id) != nil || string(e.Raw) != string(raw) {
		t.Fatal("unsupported preset was lost, rewritten or enabled")
	}
	return id
}

func TestBatchStandaloneCanBeEditedButNotSavedOrReplayed(t *testing.T) {
	a, _, _ := definitionFixture(t)
	id := loadUnsupportedSequence(t, a)
	auxiliaryRun(t, a, "commands.definition.edit", formExample{Target: id, Mode: "edit"})
	d := a.commandBook.Draft(id)
	if d == nil {
		t.Fatal("old definition cannot be edited")
	}
	if _, issues := a.checkDefinitionDraft(d); len(issues) != 1 || issues[0].Location != "steps[1]" {
		t.Fatal(issues)
	}
	before, key := a.commandBook.store.Snapshot()
	save := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.save", string(cmdexec.EncodeArgs(formExample{Target: id}))))
	if after, next := a.commandBook.store.Snapshot(); save.Status != "rejected" || next != key || string(after[0]) != string(before[0]) || a.commandBook.Draft(id) == nil {
		t.Fatal("invalid save modified the draft or disk", save.Error)
	}
	setDefinitionSource(t, a, id, `{"name":"repaired","shortcut":"cmd+alt+shift+k","steps":[{"command":"ui.state"}]}`)
	auxiliaryRun(t, a, "commands.definition.save", formExample{Target: id})
	if top := a.commandBook.Ready(id); top == nil || top.Revision != 2 || a.savedDefinitionShortcut(id) == "" {
		t.Fatal("saved repair did not rebuild availability")
	}
}

func TestGroupSearchConditionChecksFixedAndDeferredArguments(t *testing.T) {
	a, _, _ := definitionFixture(t)
	reg := commandSchemas()
	selector := commandschema.Input{Name: "pick", Type: "string", Required: true, Enum: []string{"message", "commit"}}
	x := &commandschema.Definition{ID: "user.child", Version: 1, Revision: 1, Name: "child", Kind: "preset", Parameters: []commandschema.Input{selector}, Steps: []commandschema.Step{{
		ID: "search", Command: "history.search", Version: 1, Arguments: json.RawMessage("{}"),
		Bindings: []commandschema.Binding{{Argument: "kind", Source: "input", Input: "pick"}},
	}}}
	parent := &commandschema.Definition{ID: "user.caller", Version: 1, Revision: 2, Name: "outer", Kind: "composite", Undo: "group", Steps: []commandschema.Step{
		{ID: "first", Command: "ui.state", Version: 1, Arguments: json.RawMessage("{}")},
		{ID: "call", Command: x.ID, Version: 1, Arguments: json.RawMessage(`{"pick":"commit"}`)},
	}}
	cat := map[string]*commandschema.Definition{x.ID: x, parent.ID: parent}
	if issues := reg.Validate(parent, cat); len(issues) != 1 || issues[0].Location != "steps[2]" || issues[0].Message != "可逆搜索必须明确指定筛选类型" {
		t.Fatal(issues)
	}
	parent.Steps[1].Arguments = json.RawMessage(`{"pick":"message"}`)
	if issues := reg.Validate(parent, cat); len(issues) != 0 {
		t.Fatal(issues)
	}
	parent.Steps[1].Arguments = json.RawMessage("{}")
	parent.Steps[1].Bindings = []commandschema.Binding{{Argument: "pick", Source: "input", Input: "pick"}}
	parent.Parameters = []commandschema.Input{selector}
	if issues := reg.Validate(parent, cat); len(issues) > 0 {
		t.Fatal(issues)
	}
	before := a.commands.Len()
	admission := sequence.Admission{Capacity: undoCapacity, Registry: commandSchemas, Lookup: func(id string) *commandschema.Definition { return cat[id] }}
	if _, err := admission.Prepare(parent.ID, json.RawMessage(`{"pick":"commit"}`)); err == nil || err.Code != "invalid_arguments" || a.commands.Len() != before {
		t.Fatal("invalid selector reached first action", err)
	}
	if ok, err := admission.Prepare(parent.ID, json.RawMessage(`{"pick":"message"}`)); err != nil || !ok.Grouped() {
		t.Fatal("valid filter rejected", err)
	}
	parent.Parameters[0].Enum = []string{"commit"}
	if issues := reg.Validate(parent, cat); len(issues) != 1 || issues[0].Location != "parameters" {
		t.Fatal(issues)
	}
}

func TestGroupedCapacityCountsNestedRepetitions(t *testing.T) {
	reg := commandSchemas()
	child := commandValidationFixture(25)
	child.ID = "user.inner"
	parent := commandValidationFixture(0)
	parent.Undo = "group"
	catalog := map[string]*commandschema.Definition{child.ID: child}
	for _, name := range []string{"a", "b"} {
		parent.Steps = append(parent.Steps, commandschema.Step{ID: name, Command: child.ID, Version: 1, Arguments: json.RawMessage("{}")})
	}
	if issues := reg.Validate(parent, catalog); len(issues) != 0 {
		t.Fatal(issues)
	}
	parent.Steps = append(parent.Steps, commandschema.Step{ID: "over", Command: "ui.state", Version: 1, Arguments: json.RawMessage("{}")})
	if issues := reg.Validate(parent, catalog); len(issues) != 1 || issues[0].Location != "undo" {
		t.Fatal(issues)
	}
	parent.Undo = ""
	if issues := reg.Validate(parent, catalog); len(issues) != 0 {
		t.Fatal("applied undo limit to non-group", issues)
	}
}
