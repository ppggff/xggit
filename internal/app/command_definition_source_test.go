package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func setDefinitionSource(t *testing.T, a *App, id, source string) *definitionDraft {
	t.Helper()
	auxiliaryRun(t, a, "commands.definition.draft", formExample{Target: id, Fields: []cmdexec.FormField{{Name: "source", Value: source}}})
	return a.commandBook.Draft(id)
}
func TestDefinitionSourceMinimalSaveAndIdentity(t *testing.T) {
	a, _, dir := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id, step := d.ID, d.Steps[0].ID
	d = setDefinitionSource(t, a, id, `{"name":"我的命令","steps":[{"command":"ui.state"}]}`)
	value, issues := a.checkDefinitionDraft(d)
	if len(issues) != 0 || value.Kind != "preset" || value.Steps[0].ID != step || value.Steps[0].Version != 1 || string(value.Steps[0].Arguments) != "{}" {
		t.Fatal(value, issues)
	}
	auxiliaryRun(t, a, "commands.definition.save", formExample{Target: id})
	before, _ := os.ReadFile(filepath.Join(dir, "definitions.json"))
	// Formatting is an editor action, not a content revision or step execution.
	auxiliaryRun(t, a, "commands.definition.editor", formExample{Target: id, Mode: "format"})
	auxiliaryRun(t, a, "commands.definition.save", formExample{Target: id})
	after, _ := os.ReadFile(filepath.Join(dir, "definitions.json"))
	if string(before) != string(after) || a.commandBook.Entry(id).Record.Revision != 1 {
		t.Fatal("format changed compiled content identity")
	}
	d = setDefinitionSource(t, a, id, `{"name":"two","steps":[{"command":"ui.state"},{"command":"ui.commands"}]}`)
	value, issues = a.checkDefinitionDraft(d)
	if len(issues) != 0 || value.Kind != "composite" {
		t.Fatal("two steps did not infer composite", value, issues)
	}
}
func TestDefinitionSourceInvalidDocumentsNeverOverwrite(t *testing.T) {
	a, _, dir := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id := d.ID
	auxiliaryRun(t, a, "commands.definition.save", formExample{Target: id})
	before, _ := os.ReadFile(filepath.Join(dir, "definitions.json"))
	for _, source := range []string{
		`{"name":"x","steps":[`,
		`{"name":"x","name":"y","steps":[{"command":"ui.state"}]}`,
		`{"name":"x","revision":9,"steps":[{"command":"ui.state"}]}`,
		`{"name":"x","steps":[{"command":"ui.state","version":null}]}`,
		`{"name":"x","steps":[{"command":"ui.state","arguments":null}]}`,
		`{"name":"x","steps":[{"command":"ui.state","arguments":{"secret":"oops"}}]}`,
		`{"name":"x","steps":[{"command":"ui.state","arguments":{"x":1,"x":2}}]}`,
		`{"name":"x","steps":[{"command":"not.a.command"}]}`,
		`null`, `[]`, `{"name":"x","steps":null}`, `{"name":"x","steps":[null]}`,
	} {
		d = setDefinitionSource(t, a, id, source)
		_, issues := a.checkDefinitionDraft(d)
		if len(issues) == 0 {
			t.Fatal("invalid source accepted", source)
		}
		result := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.save", string(cmdexec.EncodeArgs(formExample{Target: id}))))
		if result.Status != "rejected" || *a.commandBook.Draft(id).Source != source {
			t.Fatal("save consumed invalid draft", result)
		}
		after, _ := os.ReadFile(filepath.Join(dir, "definitions.json"))
		if string(before) != string(after) {
			t.Fatal("invalid source overwrote valid config")
		}
	}
}
func TestDefinitionSourceTemplateAndReadingCommandRoundTrip(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id := d.ID
	auxiliaryRun(t, a, "commands.definition.editor", formExample{Target: id, Mode: "insert", Source: "code.search"})
	d = a.commandBook.Draft(id)
	value, issues := a.checkDefinitionDraft(d)
	if len(value.Steps) != 2 || len(issues) == 0 || !strings.Contains(*d.Source, `"query": ""`) {
		t.Fatal("required template placeholder missing or unexpectedly valid", value, issues)
	}
	auxiliaryRun(t, a, "commands.definition.editor", formExample{Target: id, Mode: "fold-all"})
	if len(definitionReadingForTest(a, id).Folds) == 0 {
		t.Fatal("fold action failed")
	}
	auxiliaryRun(t, a, "commands.definition.editor", formExample{Target: id, Mode: "find", Query: cmdexec.Text("code")})
	ed := a.commandBook.texts[id]
	reading := definitionReadingForTest(a, id)
	reading.Selections = []editor.Selection{{Anchor: 5, Head: 12}}
	installDefinitionReadingForTest(a, id, reading)
	before := a.commandBook.snapshotDrafts()
	b := &App{prefs: defaults()}
	b.commandBook.restoreDrafts(before)
	after := b.commandBook.snapshotDrafts()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("source/reading changed on restore", before, after)
	}
	other := b.definitionText(b.commandBook.Draft(id))
	if !reflect.DeepEqual(definitionReadingForTest(a, id), definitionReadingForTest(b, id)) || other.index.String() != ed.index.String() || b.commands.Len() != 0 {
		t.Fatal("editor reading was not restored directly")
	}
	state := b.definitionState()
	state.Draft.Reading.Folds[0][0] = 999
	if reflect.DeepEqual(state.Draft.Reading, b.definitionState().Draft.Reading) {
		t.Fatal("editor query aliases runtime")
	}
}
func TestDefinitionSourceNativeEditsUndoAndRecoveryFocus(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id := d.ID
	key := palette.EditorKey(id)
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", map[string]inputPosition{}, key)}
	nativeSerial, roots := d.FocusSerial(), a.commands.Len()
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.commandLibraryView(c); a.endWorkspaceFrame(c) }, 1000, 700)
	settleKeyboard(tt)
	reading, nativeMounted := a.commandNativeBody("definition")
	if !nativeMounted || !reading.Focused || a.keyboardSnapshot().Key != key {
		t.Fatal("restored JSON editor did not receive focus", a.keyboardSnapshot())
	}
	if d.FocusSerial() != nativeSerial || a.commands.Len() != roots {
		t.Fatal("native definition restoration created a fresh semantic focus request")
	}

	tt.Key(ui.Cmd, ui.KeyA)
	source := "{\n  \"name\":\"unfinished\",\n  \"steps\":["
	tt.Type(source)
	settleKeyboard(tt)
	if actual := a.commandBook.Draft(id).Source; actual == nil || *actual != source {
		t.Fatal("native edit was overwritten by model sync", actual)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	settleKeyboard(tt)
	if a.commandBook.texts[id].index.String() == source {
		t.Fatal("local editor undo did not work")
	}
}

func TestDefinitionSourceLargeNativeEditCopyAndOversizeRejection(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id := d.ID
	// A valid document above the ordinary 16KiB command envelope, padded with
	// insignificant whitespace rather than exceeding any individual argument.
	source := "{\n" + strings.Repeat(" ", 20<<10) + `"name":"large","steps":[{"command":"ui.state"}]}`
	setDefinitionSource(t, a, id, source)
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	if err := tt.Click("命令定义 JSON"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(source + "\n")
	settleKeyboard(tt)
	if got := *a.commandBook.Draft(id).Source; got != source+"\n" {
		t.Fatal("large native edit was rejected or overwritten", len(got))
	}
	auxiliaryRun(t, a, "commands.definition.edit", formExample{Target: id, Mode: "copy"})
	copyID := a.commandBook.Editing()
	copy := a.commandBook.Draft(copyID)
	value, issues := a.checkDefinitionDraft(copy)
	if len(issues) > 0 || value.Name != copy.Name || value.Name == "large" {
		t.Fatal("copy source kept original name", value, issues)
	}
	auxiliaryRun(t, a, "commands.definition.save", formExample{Target: copyID})
	if a.commandBook.Entry(copyID).Record.Name != copy.Name {
		t.Fatal("saved copy name disagrees with source")
	}
	before := a.commandBook.snapshotDrafts()
	result := a.ExecuteUICommand(a.pageCommandRequest("commands.definition.draft", string(cmdexec.EncodeArgs(formExample{Target: copyID, Fields: []cmdexec.FormField{{Name: "source", Value: strings.Repeat("x", palette.SourceBytes+1)}}}))))
	if result.Status != "rejected" || !reflect.DeepEqual(before, a.commandBook.snapshotDrafts()) {
		t.Fatal("oversized source changed draft", result)
	}
}

func TestDefinitionSourceRevealScrollsAfterCommit(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id := d.ID
	source := "{\n" + strings.Repeat("\n", 120) + `"name":"bottom","steps":[{"command":"ui.state"}]}`
	setDefinitionSource(t, a, id, source)
	tt := ui.NewTester(a.commandLibraryView, 1000, 500)
	settleKeyboard(tt)
	auxiliaryRun(t, a, "commands.definition.editor", formExample{Target: id, Mode: "reveal", Line: "122"})
	settleKeyboard(tt)
	if definitionViewForTest(a, id).Cursor.Line != 121 || definitionReadingForTest(a, id).Y <= 0 {
		t.Fatal("offscreen diagnostic target was selected but not revealed", definitionReadingForTest(a, id))
	}
}

func TestDefinitionSourceFindDoesNotSkipFirstMatchAndBadCopyKeepsText(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id := d.ID
	source := `{"name":"needle","steps":[{"command":"history.search","arguments":{"query":"needle"}}]}`
	setDefinitionSource(t, a, id, source)
	auxiliaryRun(t, a, "commands.definition.editor", formExample{Target: id, Mode: "find", Query: cmdexec.Text("needle")})
	if definitionSelectionForTest(a, id).Start() != strings.Index(source, "needle") {
		t.Fatal("find skipped first match", definitionSelectionForTest(a, id))
	}
	invalid := `{"name":"first","name":"second","steps":[{"command":"ui.state"}]}`
	setDefinitionSource(t, a, id, invalid)
	auxiliaryRun(t, a, "commands.definition.edit", formExample{Target: id, Mode: "copy"})
	copy := a.commandBook.Draft(a.commandBook.Editing())
	if copy.Source == nil || *copy.Source != invalid {
		t.Fatal("copy silently repaired duplicate keys", copy.Source)
	}
}

func TestDefinitionSourceToolbarFormattingDoesNotPublishOldFrame(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	setDefinitionSource(t, a, d.ID, `{"name":"format","steps":[{"command":"ui.state"}]}`)
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	if err := tt.Click("格式化 JSON"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.error != "" || !strings.Contains(*a.commandBook.Draft(d.ID).Source, "\n") {
		t.Fatal("toolbar format submitted a stale pre-format draft", a.error)
	}
	if err := tt.Click("保存定义"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.error != "" || a.commandBook.Entry(d.ID) == nil {
		t.Fatal("save after format failed", a.error)
	}
}

func TestDefinitionSourceRestoresFormerFieldFocusWithoutReplay(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "definition/"+d.ID+"/name", nil, "")}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: defaults(), resume: &workspaceRuntime{panels: &saved.Panels, input: workspace.NewInputs(saved.Inputs, "", nil, saved.Focus)}}
	b.restorePanels()
	if b.resume.input.Restoring() != palette.EditorKey(d.ID) || b.commands.Len() != 0 {
		t.Fatal("old field focus was not transferred without execution", b.resume.input.Restoring())
	}
}

func TestDefinitionSourceTemplatePickerRetainsDestination(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	id := d.ID
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	if err := tt.Click("插入命令模板"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.commandBook.Editing() != id || a.commandLibrary.Source() != "builtin" {
		t.Fatal("template picker forgot destination")
	}
	if err := tt.Click("插入到当前定义"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	value, issues := a.checkDefinitionDraft(a.commandBook.Draft(id))
	if len(issues) > 0 || len(value.Steps) != 2 || a.commandLibrary.Selected() != id {
		t.Fatal("template picker did not return to destination", value, issues)
	}
}

func TestDefinitionSourceFindButtonFocusesQuery(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	if err := tt.Click("在定义中查找"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	tt.Type("needle")
	settleKeyboard(tt)
	ed := a.commandBook.texts[d.ID]
	if definitionReadingForTest(a, d.ID).Find != "needle" || strings.Contains(ed.index.String(), "needle") {
		t.Fatal("find button did not transfer typing to query", definitionReadingForTest(a, d.ID))
	}
}

func TestDefinitionSourceReservesApplicationCommandShortcuts(t *testing.T) {
	for _, console := range []bool{false, true} {
		a, _, _ := definitionFixture(t)
		d := createDefinition(t, a, "preset")
		tt := ui.NewTester(a.commandLibraryView, 1000, 700)
		if err := tt.Click("命令定义 JSON"); err != nil {
			t.Fatal(err)
		}
		ed := a.commandBook.texts[d.ID]
		before := ed.index.String()
		mods := ui.Cmd
		if console {
			mods |= ui.Shift
		}
		tt.Key(mods, ui.KeyK)
		settleKeyboard(tt)
		opened := a.navigator.Open()
		if console {
			opened = a.commandPanel.Open()
		}
		if !opened || ed.index.String() != before {
			t.Fatal("editor swallowed application shortcut or deleted a line", console, a.error)
		}
	}
}

func TestDefinitionSourceLegacyDraftProjectionRetainsInvalidText(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	d.Steps[0].Version, d.Steps[0].Arguments = "", "{unfinished"
	source := palette.Source(d)
	var doc map[string]any
	if json.Unmarshal([]byte(source), &doc) != nil || !strings.Contains(source, "{unfinished") || d.Steps[0].Version != "" || d.Source != nil {
		t.Fatal("legacy unfinished values were lost or changed", source)
	}
	setDefinitionSource(t, a, d.ID, source)
	if _, issues := a.checkDefinitionDraft(a.commandBook.Draft(d.ID)); len(issues) == 0 {
		t.Fatal("legacy invalid version was silently corrected")
	}
}

func TestDefinitionSourceErrorLocationsAndSyntax(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	d = setDefinitionSource(t, a, d.ID, "{\n  \"name\": \"test\",\n  \"steps\": [\n    {\"command\": 42}\n  ]\n}")
	_, issues := a.checkDefinitionDraft(d)
	if len(issues) == 0 || strings.Count((*d.Source)[:palette.DiagnosticOffset(*d.Source, issues[0])], "\n") != 3 {
		t.Fatal("type error did not point to its line", issues)
	}
	if text := a.definitionText(d); text.index.String() != *d.Source {
		t.Fatal("diagnostic index differs from accepted source")
	}
}
