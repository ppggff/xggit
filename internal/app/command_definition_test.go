package app

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature/palette"

	"xggit/internal/cmdexec"
	"xggit/internal/commanddefs"
	"xggit/internal/feature"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func definitionFixture(t *testing.T) (*App, *page, string) {
	t.Helper()
	a, p, _ := readingFixture(t)
	dir := t.TempDir()
	store, err := commanddefs.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	a.commands.definitions.store = store
	raw, key := store.Snapshot()
	a.commands.definitions.Book = a.commands.definitions.Load(raw, key, commandSchemas())
	return a, p, dir
}
func createDefinition(t *testing.T, a *App, kind string) *definitionDraft {
	t.Helper()
	auxiliaryRun(t, a, "commands.definition.new", cmdexec.Args{Kind: kind})
	return a.commands.definitions.Draft(a.commands.definitions.Editing())
}
func editDefinitionStep(t *testing.T, a *App, id, step string, fields ...cmdexec.FormField) {
	t.Helper()
	auxiliaryRun(t, a, "commands.definition.step", cmdexec.Args{Target: id, Step: step, Mode: "edit", Fields: fields})
}
func TestDefinitionPresetSaveValidateAndRestartNeverExecute(t *testing.T) {
	a, p, dir := definitionFixture(t)
	fp := viewerFingerprint(t, p.repo.Path)
	seq := p.primaryJob.Seq
	d := createDefinition(t, a, "preset")
	id := d.ID
	auxiliaryRun(t, a, "commands.definition.draft", cmdexec.Args{Target: id, Fields: []cmdexec.FormField{{Name: "name", Value: "工作区概览"}}})
	editDefinitionStep(t, a, id, d.SelectedStep, cmdexec.FormField{Name: "command", Value: "history.search"}, cmdexec.FormField{Name: "arguments", Value: `{"query":"not executed","kind":"message"}`})
	check := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.validate", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id}))))
	if check.Status != "completed" || !strings.Contains(string(mustJSON(check.Data)), `"valid":true`) {
		t.Fatal(check)
	}
	if _, err := os.Stat(filepath.Join(dir, "definitions.json")); !os.IsNotExist(err) {
		t.Fatal("draft/validation wrote file")
	}
	r := auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: id})
	if len(presentationFacts(r, "definition.saved")) != 1 || a.commands.definitions.Entry(id).Record.Revision != 1 {
		t.Fatal("save missing actual fact", r)
	}
	raw1, err := os.ReadFile(filepath.Join(dir, "definitions.json"))
	if err != nil {
		t.Fatal(err)
	}
	auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: id})
	raw2, _ := os.ReadFile(filepath.Join(dir, "definitions.json"))
	if string(raw1) != string(raw2) {
		t.Fatal("clean save bumped revision")
	}
	if p.primaryJob.Seq != seq || !reflect.DeepEqual(fp, viewerFingerprint(t, p.repo.Path)) || p.timeline.Draft().Text() == "not executed" {
		t.Fatal("save executed a step")
	}
	a.commands.definitions.store.Close()
	store, err := commanddefs.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	rows, key := store.Snapshot()
	b := &App{prefs: defaults()}
	b.commands.definitions = definitionRuntime{store: store, Book: palette.Book{}.Load(rows, key, commandSchemas())}
	if b.commands.definitions.Entry(id).Record.Name != "工作区概览" || len(b.commands.order) != 0 {
		t.Fatal("load lost/executed definition")
	}
	found := false
	for _, s := range b.UICommands() {
		if s.ID == id {
			found = s.Definition.Origin == "user" && s.Disabled == "" && s.Definition.Revision == 1
		}
	}
	if !found {
		t.Fatal("saved command not enumerated")
	}

}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func TestDefinitionCompositeInputsOutputsReorderAndReferenceValidation(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "composite")
	id, first := d.ID, d.Steps[0].ID
	auxiliaryRun(t, a, "commands.definition.input", cmdexec.Args{Target: id, Mode: "add"})
	d = a.commands.definitions.Draft(id)
	input := d.Inputs[0].ID
	auxiliaryRun(t, a, "commands.definition.input", cmdexec.Args{Target: id, Mode: "edit", Input: input, Fields: []cmdexec.FormField{{Name: "name", Value: "query"}, {Name: "type", Value: "string"}}})
	editDefinitionStep(t, a, id, first, cmdexec.FormField{Name: "command", Value: "history.search"})
	auxiliaryRun(t, a, "commands.definition.binding", cmdexec.Args{Target: id, Mode: "add", Step: first})
	d = a.commands.definitions.Draft(id)
	binding := d.Steps[0].Bindings[0].ID
	auxiliaryRun(t, a, "commands.definition.binding", cmdexec.Args{Target: id, Mode: "edit", Step: first, Binding: binding, Fields: []cmdexec.FormField{{Name: "argument", Value: "query"}, {Name: "input", Value: "query"}}})
	auxiliaryRun(t, a, "commands.definition.step", cmdexec.Args{Target: id, Mode: "add"})
	d = a.commands.definitions.Draft(id)
	second := d.SelectedStep
	editDefinitionStep(t, a, id, second, cmdexec.FormField{Name: "command", Value: "ui.result"})
	auxiliaryRun(t, a, "commands.definition.binding", cmdexec.Args{Target: id, Mode: "add", Step: second})
	d = a.commands.definitions.Draft(id)
	binding = d.Steps[1].Bindings[0].ID
	auxiliaryRun(t, a, "commands.definition.binding", cmdexec.Args{Target: id, Mode: "edit", Step: second, Binding: binding, Fields: []cmdexec.FormField{{Name: "argument", Value: "requestId"}, {Name: "source", Value: "step"}, {Name: "step", Value: first}, {Name: "field", Value: "requestId"}}})
	if _, issues := a.checkDefinitionDraft(a.commands.definitions.Draft(id)); len(issues) > 0 {
		t.Fatal(issues)
	}
	auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: id})
	auxiliaryRun(t, a, "commands.definition.step", cmdexec.Args{Target: id, Mode: "move", Step: second, Direction: "previous"})
	if _, issues := a.checkDefinitionDraft(a.commands.definitions.Draft(id)); len(issues) == 0 {
		t.Fatal("forward binding after reordering accepted")
	}
	bad := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.save", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id}))))
	if bad.Status != "rejected" || a.commands.definitions.Entry(id).Record.Revision != 1 {
		t.Fatal("invalid reordered draft saved", bad)
	}
	auxiliaryRun(t, a, "commands.definition.step", cmdexec.Args{Target: id, Mode: "move", Step: second, Direction: "next"})
	if _, issues := a.checkDefinitionDraft(a.commands.definitions.Draft(id)); len(issues) > 0 {
		t.Fatal(issues)
	}
}
func TestDefinitionCyclesDependencyChangesAndArchiveProtection(t *testing.T) {
	a, _, _ := definitionFixture(t)
	child := createDefinition(t, a, "preset")
	childID := child.ID
	auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: childID})
	parent := createDefinition(t, a, "composite")
	parentID := parent.ID
	editDefinitionStep(t, a, parentID, parent.SelectedStep, cmdexec.FormField{Name: "command", Value: childID})
	auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: parentID})
	blocked := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.archive", string(cmdexec.EncodeArgs(cmdexec.Args{Target: childID, Mode: "archive", Revision: "1"}))))
	if blocked.Status != "rejected" {
		t.Fatal("referenced definition archived", blocked)
	}
	editDefinitionStep(t, a, childID, child.SelectedStep, cmdexec.FormField{Name: "command", Value: parentID})
	if _, issues := a.checkDefinitionDraft(a.commands.definitions.Draft(childID)); len(issues) == 0 {
		t.Fatal("cycle accepted")
	}
	editDefinitionStep(t, a, childID, child.SelectedStep, cmdexec.FormField{Name: "command", Value: "ui.state"})
	// A contract-compatible edit can make callers unavailable; retain their data
	// and report the dependency instead of deleting or rewriting them.
	auxiliaryRun(t, a, "commands.definition.input", cmdexec.Args{Target: childID, Mode: "add"})
	d := a.commands.definitions.Draft(childID)
	auxiliaryRun(t, a, "commands.definition.input", cmdexec.Args{Target: childID, Mode: "edit", Input: d.Inputs[0].ID, Fields: []cmdexec.FormField{{Name: "name", Value: "requiredValue"}}})
	auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: childID})
	if e := a.commands.definitions.Entry(parentID); len(e.Issues) == 0 || e.Record.Steps[0].Command != childID {
		t.Fatal("invalid caller not retained/disabled")
	}
	auxiliaryRun(t, a, "commands.definition.archive", cmdexec.Args{Target: parentID, Mode: "archive", Revision: "1"})
	auxiliaryRun(t, a, "commands.definition.archive", cmdexec.Args{Target: childID, Mode: "archive", Revision: "2"})
	auxiliaryRun(t, a, "commands.definition.archive", cmdexec.Args{Target: childID, Mode: "restore", Revision: "3"})
	if a.commands.definitions.Entry(childID).Record.Archived {
		t.Fatal("restore failed")
	}
}
func TestDefinitionInvalidDraftPureQueriesCASAndSaveFailure(t *testing.T) {
	a, _, dir := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id, step := d.ID, d.SelectedStep
	oldToken := a.definitionDraftToken(d)
	editDefinitionStep(t, a, id, step, cmdexec.FormField{Name: "arguments", Value: "{"}, cmdexec.FormField{Name: "version", Value: "not a number"})
	before := a.UIState()
	count := len(a.actions.Snapshot())
	for i := 0; i < 3; i++ {
		r := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.validate", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id}))))
		if r.Status != "completed" || !strings.Contains(string(mustJSON(r.Data)), `"valid":false`) {
			t.Fatal(r)
		}
	}
	if a.UIState().Token != before.Token || len(a.actions.Snapshot()) != count {
		t.Fatal("validation mutated state/recorded")
	}
	bad := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.draft", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id, ProjectionToken: oldToken, Fields: []cmdexec.FormField{{Name: "name", Value: "stale"}}}))))
	if bad.Status != "rejected" || a.UIState().Token != before.Token {
		t.Fatal("old draft fence applied", bad)
	}
	editDefinitionStep(t, a, id, step, cmdexec.FormField{Name: "arguments", Value: "{}"}, cmdexec.FormField{Name: "version", Value: "1"})
	if e := os.Mkdir(filepath.Join(dir, "definitions.json"), 0700); e != nil {
		t.Fatal(e)
	}
	prior := a.commands.definitions.snapshotDrafts()
	rows, key := a.commands.definitions.store.Snapshot()
	fail := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.save", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id}))))
	if fail.Status != "failed" || len(fail.Receipts) != 0 || !reflect.DeepEqual(prior, a.commands.definitions.snapshotDrafts()) || a.commands.definitions.EntryCount() != 0 {
		t.Fatal("failed save changed model/draft", fail)
	}
	got, gotKey := a.commands.definitions.store.Snapshot()
	if !reflect.DeepEqual(rows, got) || gotKey != key {
		t.Fatal("failed save changed store")
	}
}
func TestDefinitionWorkspacePreservesInvalidDraftAndSelectionWithoutReplay(t *testing.T) {
	a, p, _ := definitionFixture(t)
	d := createDefinition(t, a, "composite")
	id, step := d.ID, d.SelectedStep
	editDefinitionStep(t, a, id, step, cmdexec.FormField{Name: "arguments", Value: "{ unfinished"}, cmdexec.FormField{Name: "version", Value: ""})
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{"definition/" + id + "/name": {Anchor: 1, Caret: 3, Focused: true}}, focus: "definition/" + id + "/name"}
	details := a.commands.library.Details()
	details.Y = 25
	a.commands.library = a.commands.library.WithDetails(details)
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, sessions: workspacenav.Restore(a.sessions.Snapshot(), 0), resume: &workspaceRuntime{panels: &saved.Panels, inputs: saved.Inputs}}
	seq := p.primaryJob.Seq
	b.restorePanels()
	restored := b.commands.definitions.Draft(id)
	if restored == nil || restored.Steps[0].Arguments != "{ unfinished" || restored.Steps[0].Version != "" || b.commands.definitions.Editing() != id || !b.commands.library.Open() || len(b.commands.order) != 0 || p.primaryJob.Seq != seq {
		t.Fatal("invalid draft lost/executed")
	}
	if a.definitionDraftToken(a.commands.definitions.Draft(id)) == b.definitionDraftToken(restored) {
		t.Fatal("runtime CAS restored")
	}
	if !reflect.DeepEqual(a.commands.definitions.snapshotDrafts(), b.commands.definitions.snapshotDrafts()) {
		t.Fatal("workspace draft mismatch")
	}
	b.sessions = workspacenav.Tabs[*session]{}
	if b.definitionState().Draft == nil {
		t.Fatal("repository switch lost draft")
	}
}
func TestDefinitionValidationRejectsShapesTypesAndUnboundedGraphs(t *testing.T) {
	good := func() *userCommandDefinition {
		return &userCommandDefinition{Version: 1, ID: "user.test", Revision: 1, Name: "test", Kind: "preset", Steps: []definitionStep{{ID: "step1", Command: "ui.state", Version: 1, Arguments: json.RawMessage(`{}`)}}}
	}
	for _, edit := range []func(*userCommandDefinition){
		func(d *userCommandDefinition) { d.Steps[0].Command = "unknown" }, func(d *userCommandDefinition) { d.Steps[0].Version = 9 }, func(d *userCommandDefinition) { d.Steps[0].Arguments = json.RawMessage(`{"unknown":true}`) },
		func(d *userCommandDefinition) {
			d.Steps[0].Command = "layout.panel"
			d.Steps[0].Arguments = json.RawMessage(`{"panel":"sidebar","visible":"true"}`)
		},
		func(d *userCommandDefinition) {
			d.Parameters = []definitionParameter{{Name: "same", Type: "string"}, {Name: "same", Type: "boolean"}}
		},
		func(d *userCommandDefinition) { d.Steps = append(d.Steps, d.Steps[0]) },
		func(d *userCommandDefinition) {
			d.Steps[0].Command = "ui.result"
			d.Steps[0].Bindings = []definitionBinding{{Argument: "requestId", Source: "step", Step: "later", Field: "data.anything"}}
		},
	} {
		d := good()
		edit(d)
		if issues := commandSchemas().Validate(d, map[string]*userCommandDefinition{d.ID: d}); len(issues) == 0 {
			t.Fatal("invalid definition accepted", d)
		}
	}
	catalog := map[string]*userCommandDefinition{}
	last := "missing"
	for i := 0; i < 8; i++ {
		d := good()
		d.ID = fmt.Sprintf("user.layer%d", i)
		d.Kind = "composite"
		d.Steps = nil
		for j := 0; j < 32; j++ {
			d.Steps = append(d.Steps, definitionStep{ID: fmt.Sprintf("s%d", j), Command: last, Version: 1, Arguments: json.RawMessage(`{}`)})
		}
		catalog[d.ID] = d
		last = d.ID
	}
	issues := commandSchemas().Validate(catalog[last], catalog)
	if !slices.ContainsFunc(issues, func(issue definitionIssue) bool {
		return issue.Location == "dependencies" && strings.Contains(issue.Message, "预算")
	}) {
		t.Fatal("invalid graph did not report its expansion budget", issues)
	}
}
func TestDefinitionUnknownRecordsSurviveAndQueriesAreDetached(t *testing.T) {
	a, _, _ := definitionFixture(t)
	unknown := json.RawMessage(`{"version":9,"id":"user.future","revision":1,"name":"future","kind":"preset","keep":{"custom":true}}`)
	_, key := a.commands.definitions.store.Snapshot()
	if e := a.commands.definitions.store.Replace(key, []json.RawMessage{unknown}); e != nil {
		t.Fatal(e)
	}
	rows, key := a.commands.definitions.store.Snapshot()
	a.commands.definitions.Book = a.commands.definitions.Load(rows, key, commandSchemas())
	if len(a.commands.definitions.Entry("user.future").Issues) == 0 {
		t.Fatal("future definition not disabled")
	}
	d := createDefinition(t, a, "preset")
	auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: d.ID})
	rows, _ = a.commands.definitions.store.Snapshot()
	if !strings.Contains(string(rows[0]), `"custom": true`) {
		var v map[string]any
		if json.Unmarshal(rows[0], &v) != nil || v["keep"] == nil {
			t.Fatal("opaque record dropped")
		}
	}
	before := a.UIState()
	state := a.UIState()
	state.CommandDefinitions.Entries[0].Issues[0].Message = "mutated"
	state.CommandDefinitions.Draft.Steps[0].Arguments = "changed"
	if !reflect.DeepEqual(before, a.UIState()) {
		t.Fatal("query aliases model")
	}
}
func TestDefinitionEditorControlsAndLayout(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"macos-light", "macos-dark"} {
			for _, size := range [][2]int{{440, 400}, {1000, 400}, {440, 700}, {1000, 700}} {
				width, height := size[0], size[1]
				t.Run(fmt.Sprintf("%s/%s/%dx%d", locale, theme, width, height), func(t *testing.T) {
					a, _, _ := definitionFixture(t)
					a.prefs.Language, a.prefs.Theme = locale, theme
					a.refreshTheme()
					createDefinition(t, a, "composite")
					tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.commandLibraryView(c) }, width, height)
					tt.SetLocale(locale)
					if r, ok := tt.Find(localize(locale, "保存定义")); !ok || r.X < 0 || r.X+r.W > float32(width) || r.Y+r.H > float32(height) {
						t.Fatal("save clipped", r)
					}
					if dir := os.Getenv("XGGIT_DEFINITION_EVIDENCE"); dir != "" {
						if e := os.MkdirAll(dir, 0700); e != nil {
							t.Fatal(e)
						}
						f, e := os.Create(filepath.Join(dir, fmt.Sprintf("definition-%s-%s-%dx%d.png", locale, theme, width, height)))
						if e != nil {
							t.Fatal(e)
						}
						e = png.Encode(f, tt.Image())
						ce := f.Close()
						if e != nil || ce != nil {
							t.Fatal(e, ce)
						}
					}
					if err := tt.Click(localize(locale, "折叠定义")); err != nil {
						t.Fatal(err)
					}
					d := a.commands.definitions.Draft(a.commands.definitions.Editing())
					if len(definitionReadingForTest(a, d.ID).Folds) == 0 {
						t.Fatal("fold command did not affect editor")
					}
					if err := tt.Click(localize(locale, "展开定义")); err != nil {
						t.Fatal(err)
					}
					if len(definitionReadingForTest(a, d.ID).Folds) != 0 {
						t.Fatal("unfold command did not affect editor")
					}

				})
			}
		}
	}
}

func TestDefinitionComplexArgumentsRetainIncompleteJSONAndOtherFields(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id, step := d.ID, d.SelectedStep
	editDefinitionStep(t, a, id, step, cmdexec.FormField{Name: "command", Value: "history.select"}, cmdexec.FormField{Name: "arguments", Value: `{"mode":"replace","commits":[]}`})
	tt := ui.NewTester(a.commandLibraryView, 1000, 800)
	if err := tt.Click("命令定义 JSON"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	source := `{"name":"array draft","steps":[{"command":"history.select","arguments":{"mode":"replace","commits":[`
	tt.Type(source)
	got := a.commands.definitions.Draft(id).Source
	if got == nil || *got != source {
		t.Fatal("incomplete source or other fields lost", got)
	}
	if _, issues := a.checkDefinitionDraft(a.commands.definitions.Draft(id)); len(issues) == 0 {
		t.Fatal("incomplete JSON not diagnosed")
	}

}
func TestDefinitionStringArraysMatchTheCommandNullContract(t *testing.T) {
	d := &userCommandDefinition{Version: 1, ID: "user.array", Revision: 1, Name: "array", Kind: "preset", Steps: []definitionStep{{ID: "s1", Command: "history.select", Version: 1, Arguments: json.RawMessage(`{"mode":"replace","commits":[null]}`)}}}
	if got := commandSchemas().Validate(d, map[string]*userCommandDefinition{d.ID: d}); len(got) == 0 {
		t.Fatal("null array element accepted")
	}
}

func TestDefinitionInactiveDraftFactsAndPureValidationStayDetached(t *testing.T) {
	a, _, _ := definitionFixture(t)
	first := createDefinition(t, a, "preset")
	id := first.ID
	second := createDefinition(t, a, "composite")
	active := second.ID
	r := auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: id})
	facts := presentationFacts(r, "definition.saved")
	if len(facts) != 1 || feature.PanelFact.In(facts[0].After).CommandID != id || feature.PanelFact.In(facts[0].After).Selected != active || a.commands.definitions.Editing() != active {
		t.Fatal("save fact guessed foreground owner", r)
	}
	r = auxiliaryRun(t, a, "commands.definition.discard", cmdexec.Args{Target: id})
	if facts = presentationFacts(r, "definition.draft.discarded"); len(facts) != 1 || feature.PanelFact.In(facts[0].After).Selected != active || a.commands.definitions.Editing() != active {
		t.Fatal("inactive discard closed other editor", r)
	}
	// A saved invalid record is inspectable but never grants mutation by alias.
	entries := a.commands.definitions.Entries()
	for i := range entries {
		if entries[i].ID == id {
			entries[i].Issues = []definitionIssue{{Location: "test", Message: "keep"}}
		}
	}
	a.commands.definitions.Book = a.commands.definitions.WithEntries(entries)
	q := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.validate", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id}))))
	value := q.Data.(UIDefinitionValidation)
	value.Issues[0].Message = "changed"
	if a.commands.definitions.Entry(id).Issues[0].Message != "keep" {
		t.Fatal("validation result aliases catalog")
	}
}
