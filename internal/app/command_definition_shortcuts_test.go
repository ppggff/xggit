package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/commandschema"

	"xggit/internal/cmdexec"
	"xggit/internal/commanddefs"
	"xggit/internal/feature/keyboard"

	"github.com/egoist/mygo/ui"
)

func TestUserShortcutValidationAndConflicts(t *testing.T) {
	for _, text := range []string{"cmd+k", "cmd+alt+shift+q", "cmd+alt+shift+v", "cmd+alt+shift+aa", "cmd+cmd+shift+a"} {
		if _, _, err := keyboard.ParseChord(text); err == nil {
			t.Fatal("accepted reserved or malformed", text)
		}
	}
	chord, key, err := keyboard.ParseChord("Shift+CMD+Alt+J")
	if err != nil || chord != "cmd+alt+shift+j" || key != ui.KeyJ {
		t.Fatal(chord, key, err)
	}
	a, _, _ := definitionFixture(t)
	id := saveSequence(t, a, `{"name":"one","shortcut":"cmd+alt+shift+j","steps":[{"command":"ui.state"}]}`)
	d := createDefinition(t, a, "preset")
	setDefinitionSource(t, a, d.ID, `{"name":"two","shortcut":"shift+cmd+alt+j","steps":[{"command":"ui.state"}]}`)
	if _, issues := a.checkDefinitionDraft(a.commands.definitions.Draft(d.ID)); len(issues) == 0 {
		t.Fatal("duplicate accepted")
	}
	auxiliaryRun(t, a, "commands.definition.archive", cmdexec.Args{Target: id, Mode: "archive", Revision: "1"})
	auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: d.ID})
	if _, err := prepareWindowCommand(a, "commands.definition.archive", cmdexec.Args{Target: id, Mode: "restore", Revision: "2"}); err == nil {
		t.Fatal("restoring an archived binding stole an occupied chord")
	}
	if !a.commands.definitions.Entry(id).Record.Archived {
		t.Fatal("rejected restore mutated saved definition")
	}
	// Isolate an externally imported duplicate from the archived item above.
	// Corrupt/imported conflicts disable both, rather than registering whichever
	// entry happens to be visited last.
	copy := commandschema.Clone(a.commands.definitions.Entry(id).Record)
	copy.Archived = false
	copy.ID = "user.duplicate-shortcut"
	raw, _ := json.Marshal(copy)
	records := []json.RawMessage{a.commands.definitions.Entry(d.ID).Raw, raw}
	a.commands.definitions.Book = a.commands.definitions.Load(records, a.commands.definitions.Key(), commandSchemas())
	if len(a.userShortcutState()) != 0 {
		t.Fatal("ambiguous imported binding registered")
	}
}
func TestUserShortcutPersistenceModalAndFormOnly(t *testing.T) {
	a, _, dir := definitionFixture(t)
	id := saveSequence(t, a, `{"name":"jump","shortcut":"cmd+alt+shift+j","parameters":[{"name":"path","type":"string","required":true}],"steps":[{"command":"file.history","bindings":[{"argument":"path","source":"input","input":"path"}]}]}`)
	a.commands.definitions.store.Close()
	store, err := commanddefs.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.commands.definitions.store = store
	raw, key := store.Snapshot()
	b := &App{prefs: defaults()}
	b.commands.definitions.Book = b.commands.definitions.Load(raw, key, commandSchemas())
	before := b.userShortcutState()
	if len(before) != 1 || before[0].Target != id || len(b.commands.order) != 0 {
		t.Fatal("restore lost binding or executed", before)
	}
	snapshot := b.UIState()
	if !reflect.DeepEqual(snapshot.UserShortcuts, before) {
		t.Fatal("query missing shortcut")
	}
	a.commands.library = a.commands.library.WithVisibility(false, a.commands.library.Session())
	a.commands.panel.State = a.commands.panel.WithForm(id, a.commands.panel.Values())
	a.commands.panel.State = a.commands.panel.WithForm(a.commands.panel.ID(), map[string]string{"path": "draft.txt"})
	tt := ui.NewTester(a.registerGlobalShortcuts, 800, 600)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Alt|ui.Shift, ui.KeyJ)
	tt.Frame()
	if !a.commands.panel.Open() || a.commands.panel.ID() != id || a.commands.panel.Value("path") != "draft.txt" || len(a.commands.sequences.live) != 0 {
		t.Fatal("shortcut executed or reset form")
	}
	// The visible modal retains keys and must not repeat/open/execute a macro.
	n := len(a.commands.order)
	tt.Key(ui.Cmd|ui.Alt|ui.Shift, ui.KeyJ)
	tt.Frame()
	if len(a.commands.order) != n {
		t.Fatal("modal shortcut repeated")
	}
	// Copies do not inherit a live binding.
	auxiliaryRun(t, a, "commands.definition.edit", cmdexec.Args{Target: id, Mode: "copy"})
	draft := a.commands.definitions.Draft(a.commands.definitions.Editing())
	value, issues := a.checkDefinitionDraft(draft)
	if value.Shortcut != "" || len(issues) > 0 {
		t.Fatal("copy claimed original chord", issues)
	}
	// Removing binding is an ordinary explicit save, not a preference mutation.
	setDefinitionSource(t, a, id, `{"name":"jump","steps":[{"command":"ui.state"}]}`)
	auxiliaryRun(t, a, "commands.definition.save", cmdexec.Args{Target: id})
	if len(a.userShortcutState()) != 0 {
		t.Fatal("binding removal failed")
	}
	snapshot.UserShortcuts[0].Name = "changed"
	if b.userShortcutState()[0].Name == "changed" {
		t.Fatal("query aliases runtime")
	}
}
