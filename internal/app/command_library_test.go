package app

import (
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/workspacenav"
)

func TestCommandLibraryMetadataIsHonestDetachedAndPure(t *testing.T) {
	a, _, _ := operationFixture(t)
	before := a.UIState()
	queries := []string{}
	for _, spec := range a.UICommands() {
		d := spec.Definition
		if d.Version != 1 || d.Origin != "builtin" || d.Kind != "query" && d.Kind != "action" {
			t.Fatal("invented/unversioned definition", spec.ID, d)
		}
		if d.Kind == "query" {
			queries = append(queries, spec.ID)
		}
		if spec.Undoable != (d.Undo.Mode == "state") {
			t.Fatal("legacy flag disagrees", spec.ID)
		}
		if spec.ID == "history.search" && (len(d.Undo.Kinds) != 1 || d.Undo.Kinds[0] != "filter" || d.Undo.Condition == "") {
			t.Fatal("missing conditional undo")
		}
		if len(d.Undo.Kinds) > 0 {
			d.Undo.Kinds[0] = "mutated"
		}
		var mutate func([]feature.Parameter)
		mutate = func(p []feature.Parameter) {
			for i := range p {
				p[i].Title = "mutated"
				if len(p[i].Enum) > 0 {
					p[i].Enum[0] = "mutated"
				}
				mutate(p[i].Fields)
			}
		}
		mutate(spec.Parameters)
	}
	slices.Sort(queries)
	if !slices.Equal(queries, []string{"automation.context", "automation.status", "commands.definition.validate", "commands.sequence.result", "operations.receipts", "thread.get", "thread.list", "todo.get", "todo.list", "ui.commands", "ui.result", "ui.state"}) {
		t.Fatal(queries)
	}
	after := a.UIState()
	if !reflect.DeepEqual(before, after) || a.commands.Len() != 0 || len(a.actions.Snapshot()) != 0 {
		t.Fatal("query mutated state or retained aliases")
	}
}

func TestCommandLibraryCommandsDoNotExecuteTargetsOrCancelReads(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	a.selectPanelCommand("history.search")
	a.commandPanel.State = a.commandPanel.WithField("query", "unsubmitted search")
	values := a.snapshotCommandPanel().Values
	seq := p.primaryJob.Seq
	canceled := 0
	a.current().undoRun.cancel = func() { canceled++ }
	fp := viewerFingerprint(t, p.repo.Path)
	r := auxiliaryRun(t, a, "commands.library.open", formExample{Target: "history.search"})
	if !a.commandLibrary.Open() || a.commandPanel.Open() || len(presentationFacts(r, "panel.opened")) != 1 || len(presentationFacts(r, "panel.closed")) != 1 {
		t.Fatal("missing actual panel transitions", r)
	}
	auxiliaryRun(t, a, "commands.library.filter", formExample{Query: cmdexec.Text("history search"), Kind: "action"})
	state := a.UIState().CommandLibrary
	if !slices.Contains(state.Matching, "history.search") || slices.Contains(state.Matching, "ui.state") {
		t.Fatal(state)
	}
	auxiliaryRun(t, a, "commands.library.select", formExample{Target: "history.search", ProjectionToken: state.Token})
	if canceled != 0 || p.primaryJob.Seq != seq || !reflect.DeepEqual(values, a.commandPanel.Values()) || !reflect.DeepEqual(fp, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("browsing executed target/canceled work/lost form")
	}
	// Return to the same form without resetting its unfinished query.
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "command-library"})
	r = a.ExecuteUICommand(a.pageCommandRequest("commands.open", "{}"))
	if r.Status != "completed" || !a.commandPanel.Open() || a.commandLibrary.Open() || !reflect.DeepEqual(values, a.commandPanel.Values()) || p.primaryJob.Seq != seq {
		t.Fatal("opening existing form executed/reset draft", r)
	}
	a.current().undoRun.cancel = nil
}

func TestCommandLibraryFilteringCASAndRejectionAreAtomic(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "commands.library.open", cmdexec.Empty{})
	old := a.commandLibraryState().Token
	auxiliaryRun(t, a, "commands.library.filter", formExample{Kind: "query", Query: cmdexec.Text("ui")})
	state := a.commandLibraryState()
	if len(state.Matching) != 3 || !slices.IsSorted(state.Matching) {
		t.Fatal(state)
	}
	for _, test := range []struct{ id, raw string }{
		{"commands.library.filter", `{}`},
		{"commands.library.filter", `{"kind":"future-kind"}`},
		{"commands.library.filter", `{"query":null}`},
		{"commands.library.filter", string(cmdexec.EncodeArgs(formExample{Query: cmdexec.Text(strings.Repeat("x", palette.LibraryQueryLimit+1))}))},
		{"commands.library.select", `{"target":"history.search"}`},
		{"commands.library.open", `{"target":"missing"}`},
		{"commands.library.select", string(cmdexec.EncodeArgs(formExample{Target: "ui.state", ProjectionToken: old}))},
	} {
		before := a.UIState().Token
		r := a.ExecuteUICommand(a.pageCommandRequest(test.id, test.raw))
		if r.Status != "rejected" || len(r.Receipts) != 0 || a.UIState().Token != before {
			t.Fatal("invalid request partially applied", test, r)
		}
	}
	auxiliaryRun(t, a, "commands.library.filter", formExample{Query: cmdexec.Text("")})
	if len(a.commandLibraryState().Matching) != 12 {
		t.Fatal("clear lost query category")
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "command-library"})
	if r := a.ExecuteUICommand(a.pageCommandRequest("commands.library.select", `{"target":"ui.state"}`)); r.Status != "rejected" {
		t.Fatal("closed panel accepted selection", r)
	}
}

func TestCommandLibraryWorkspaceRecoveryPreservesReadingAndDraftWithoutReplay(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{"command-library/query": {Anchor: 1, Caret: 3, Focused: true}}, "command-library/query", nil, "")}
	a.selectPanelCommand("history.search")
	a.commandPanel.State = a.commandPanel.WithField("query", "unsubmitted search")
	auxiliaryRun(t, a, "commands.library.open", formExample{Target: "history.scope"})
	auxiliaryRun(t, a, "commands.library.filter", formExample{Query: cmdexec.Text("history"), Kind: "action"})
	list, detail := a.commandLibrary.List(), a.commandLibrary.Details()
	list.Y, detail.Y = 31, 47
	a.commandLibrary = a.commandLibrary.WithList(list).WithDetails(detail)
	before := a.commandLibrary.Save()
	seq := p.primaryJob.Seq
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Version != 2 || !reflect.DeepEqual(before, saved.Panels.CommandLibrary) {
		t.Fatal("bad saved contract")
	}
	b := &App{prefs: a.prefs, sessions: workspacenav.Restore(a.sessions.Snapshot(), 0), resume: &workspaceRuntime{panels: &saved.Panels, input: workspace.NewInputs(saved.Inputs, "", nil, "")}}
	b.restorePanels()
	if !reflect.DeepEqual(before, b.commandLibrary.Save()) || b.commandPanel.Value("query") != "unsubmitted search" || b.commandPanel.Open() || b.commands.Len() != 0 || p.primaryJob.Seq != seq {
		t.Fatal("restore executed or lost state")
	}
	if a.commandWindow().LibraryToken() == b.commandWindow().LibraryToken() {
		t.Fatal("restored runtime token reused")
	}
	// Owner is the application panel, independent of the active repository.
	b.sessions = workspacenav.Tabs[*session]{}
	if !reflect.DeepEqual(before, b.commandLibrary.Save()) || !b.UIState().CommandLibrary.Open {
		t.Fatal("repository change erased library")
	}
}

func TestCommandLibraryClosedFormReadingSurvivesRestartUntilNewResult(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.selectPanelCommand("favorite.set")
	a.setCommandPanelResult(cmdexec.Result{CommandID: "ui.state", Status: "completed", Data: strings.Repeat("readonly result", palette.PreviewBytes)})
	auxiliaryRun(t, a, "commands.output", formExample{Expanded: cmdexec.Bool(true)})
	auxiliaryRun(t, a, "commands.library.open", formExample{Target: "favorite.set"})
	before := a.snapshotCommandPanel()
	if before.Reading == nil || before.Open || !before.OutputExpanded {
		t.Fatal("bad closed output fixture")
	}
	before.Reading.Find = "retained find"
	before.Reading.FindScope = []editor.Selection{{Anchor: 1, Head: 2}}
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(before)
	if !reflect.DeepEqual(before, b.snapshotCommandPanel()) || b.commandPanel.output != nil || b.commands.Len() != 0 {
		t.Fatal("closed result reading lost or replayed")
	}
	// Saved reading stays detached, and only a new explicit result replaces it.
	other := b.snapshotCommandPanel()
	other.Reading.Selections[0].Anchor = 999
	if !reflect.DeepEqual(before, b.snapshotCommandPanel()) {
		t.Fatal("saved reading aliases model")
	}
	b.setCommandPanelResult(cmdexec.Result{CommandID: "ui.state", Status: "completed", Data: "new result"})
	if b.snapshotCommandPanel().Reading.Find == "retained find" || b.snapshotCommandPanel().OutputExpanded {
		t.Fatal("old reading applied to a new result")
	}
}

func TestCommandLibraryLegacyUnknownAndInvalidReadingRestore(t *testing.T) {
	p := commandLibraryPanel{}
	p = p.Restore(savedCommandLibrary{})
	if p.Open() || p.Kind() != "all" || p.Selected() != "ui.state" {
		t.Fatal("legacy defaults", p.Save())
	}
	p = p.Restore(savedCommandLibrary{Open: true, Query: "keep", Kind: "future-kind", Selected: "future.command", ListY: float32(math.NaN()), DetailsY: -30})
	a := &App{prefs: defaults()}
	a.commandLibrary = p
	v := a.commandLibraryState()
	if !v.SelectedMissing || v.Selected != "future.command" || v.Kind != "all" || p.List().Y != 0 || p.Details().Y != 0 || a.commands.Len() != 0 {
		t.Fatal(v)
	}
}

func TestCommandLibraryUndoMetadataMatchesMixedConditionEffects(t *testing.T) {
	a, p, wait, _, topic := referenceFixture(t)
	runScope(t, a, wait, "only", topic, nil)
	readRun(t, a, wait, "history.condition.remove", historyMenuInput{Target: "include:" + topic})
	scopeKind := a.current().undo.At(false, a.current().undo.Len(false)-1).Kind
	readRun(t, a, wait, "history.filter.add", historyMenuInput{Path: "README.md"})
	readRun(t, a, wait, "history.condition.remove", historyMenuInput{Target: "all"})
	filterKind := a.current().undo.At(false, a.current().undo.Len(false)-1).Kind
	for _, spec := range a.UICommands() {
		if spec.ID == "history.condition.remove" {
			if scopeKind != "scope" || filterKind != "filter" || !slices.Contains(spec.Definition.Undo.Kinds, scopeKind) || !slices.Contains(spec.Definition.Undo.Kinds, filterKind) {
				t.Fatal("metadata disagrees with actual inverse", spec.Definition, scopeKind, filterKind)
			}
			return
		}
	}
	t.Fatal("command missing", p.ID())
}

func TestCommandLibraryNativeStyleControlsAndLayout(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"macos-light", "macos-dark"} {
			for _, size := range [][2]int{{440, 400}, {1000, 400}, {440, 700}, {1000, 700}} {
				width, height := size[0], size[1]
				t.Run(fmt.Sprintf("%s/%s/%dx%d", locale, theme, width, height), func(t *testing.T) {
					a, _, _ := operationFixture(t)
					a.uiPost = func(f func()) { f() }
					a.prefs.Language, a.prefs.Theme = locale, theme
					a.refreshTheme()
					auxiliaryRun(t, a, "commands.library.open", formExample{Target: "history.scope"})
					auxiliaryRun(t, a, "commands.library.filter", formExample{Query: cmdexec.Text("history.scope")})
					tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.commandLibraryView(c) }, width, height)
					tt.SetLocale(locale)
					label := localize(locale, "打开参数表单")
					r, ok := tt.Find(label)
					if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(width) || r.Y+r.H > float32(height) {
						t.Fatal("form action clipped", r)
					}
					if dir := os.Getenv("XGGIT_COMMAND_LIBRARY_EVIDENCE"); dir != "" {
						if err := os.MkdirAll(dir, 0700); err != nil {
							t.Fatal(err)
						}
						f, err := os.Create(filepath.Join(dir, fmt.Sprintf("library-%s-%s-%dx%d.png", locale, theme, width, height)))
						if err != nil {
							t.Fatal(err)
						}
						err = png.Encode(f, tt.Image())
						closeErr := f.Close()
						if err != nil || closeErr != nil {
							t.Fatal(err, closeErr)
						}
					}
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					if a.commandLibrary.Open() || !a.commandPanel.Open() || a.commandPanel.ID() != "history.scope" {
						t.Fatal("form button bypassed command")
					}
				})
			}
		}
	}
}
