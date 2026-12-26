package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui"
)

func TestAuxiliaryMutatingDefinitionsHavePersistentActionKinds(t *testing.T) {
	for _, d := range commandDefinitions() {
		if d.ID != "ui.state" && d.ID != "ui.commands" && d.ID != "ui.result" && d.action == "" {
			t.Fatal("mutation has no persistent action kind", d.ID)
		}
	}
}

func auxiliaryRun(t *testing.T, a *App, id string, args cmdexec.Args) cmdexec.Result {
	t.Helper()
	r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
	if r.Status != "completed" {
		t.Fatalf("%s: %+v", id, r)
	}
	return r
}
func TestAuxiliaryFormSelectionBatchDraftAndDetachedFacts(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	a.selectPanelCommand("history.search")
	a.setCommandPanelResult(cmdexec.Result{CommandID: "prior", Status: "completed", Data: "Keep previous output"})
	output := a.commands.panel.JSON()
	editor := a.commands.panel.output
	original := cloneUIQuery(p.timeline.Query())
	seq := p.primaryJob.Seq
	fp := viewerFingerprint(t, p.repo.Path)
	cancelled := 0
	a.current().undoRun.cancel = func() { cancelled++ }
	r := auxiliaryRun(t, a, "commands.form", cmdexec.Args{Mode: "select", Target: "code.search", Fields: []cmdexec.FormField{{Name: "query", Value: "尚未提交的 query\nwith full text"}, {Name: "regexp", Value: "true"}}})
	facts := presentationFacts(r, "command.form.applied")
	if len(facts) != 1 || a.commands.panel.ID() != "code.search" || a.commands.panel.Value("query") != "尚未提交的 query\nwith full text" || a.commands.panel.Value("regexp") != "true" {
		t.Fatal("form not applied", r)
	}
	if a.commands.panel.JSON() != output || a.commands.panel.output != editor || p.primaryJob.Seq != seq || !reflect.DeepEqual(p.timeline.Query(), original) || cancelled != 0 {
		t.Fatal("editing executed/replaced output/canceled undo")
	}
	if auxiliaryOf(a.commands.executions[r.RequestID]).swap != nil {
		t.Fatal("terminal retained draft closure")
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "尚未提交") {
		t.Fatal("draft retained in facts")
	}
	feature.PanelFact.In(facts[0].After).CommandID = "mutated"
	again, _ := a.UICommandResult(r.RequestID)
	if feature.PanelFact.In(presentationFacts(again, "command.form.applied")[0].After).CommandID != "code.search" {
		t.Fatal("fact aliases")
	}
	before := a.UIState()
	token := before.CommandForm.Token
	auxiliaryRun(t, a, "commands.form", cmdexec.Args{Mode: "edit", Target: "code.search", ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "query", Value: ""}}})
	if a.commands.panel.Value("query") != "" || a.UIState().CommandForm.Token == token {
		t.Fatal("clear or token missing")
	}
	snapshot := a.snapshotCommandPanel()
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(snapshot)
	if !reflect.DeepEqual(snapshot.Values, b.snapshotCommandPanel().Values) || !b.commands.panel.Open() || len(b.commands.executions) != 0 || b.UIState().CommandForm.Token == a.UIState().CommandForm.Token {
		t.Fatal("draft recovery replayed or reused runtime fence")
	}
	if !reflect.DeepEqual(fp, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("form edited Git repo")
	}
	a.current().undoRun.cancel = nil
}
func TestAuxiliaryFormRejectedBatchIsAtomicAndCASIsCurrentForm(t *testing.T) {
	a, _, _ := readingFixture(t)
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	a.selectPanelCommand("history.search")
	before := a.UIState()
	values := a.snapshotCommandPanel().Values
	requests := []cmdexec.Args{
		{Mode: "select", Target: "unknown"},
		{Mode: "edit", Target: "other.form", Fields: []cmdexec.FormField{{Name: "query", Value: "bad"}}},
		{Mode: "edit", Fields: []cmdexec.FormField{{Name: "query", Value: "first"}, {Name: "unknown", Value: "second"}}},
		{Mode: "edit", Fields: []cmdexec.FormField{{Name: "query", Value: "first"}, {Name: "query", Value: "second"}}},
		{Mode: "edit", ProjectionToken: "old", Fields: []cmdexec.FormField{{Name: "query", Value: "first"}}},
		{Mode: "edit", Fields: []cmdexec.FormField{{Name: "regexp", Value: "not true"}}},
		{Mode: "edit", Fields: []cmdexec.FormField{{Name: "kind", Value: "中文枚举"}}},
	}
	for _, args := range requests {
		r := a.ExecuteUICommand(a.pageCommandRequest("commands.form", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || len(r.Receipts) != 0 || !reflect.DeepEqual(values, a.commands.panel.Values()) || a.UIState().Token != before.Token {
			t.Fatal("invalid batch modified state", args, r)
		}
	}
	for _, raw := range []string{`{"mode":"edit","fields":[{"name":"query","value":null}]}`, `{"mode":"edit","fields":[{"name":"query"}]}`, `{"mode":"edit","fields":[{"name":"query","value":true}]}`, `{"mode":"edit","fields":[{"name":"query","value":"x","unknown":1}]}`} {
		r := a.ExecuteUICommand(a.pageCommandRequest("commands.form", raw))
		if r.Status != "rejected" || a.UIState().Token != before.Token {
			t.Fatal("malformed field accepted", r)
		}
	}
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "commands"})
	r := a.ExecuteUICommand(a.pageCommandRequest("commands.form", `{"mode":"edit","fields":[{"name":"query","value":"late"}]}`))
	if r.Status != "rejected" {
		t.Fatal("closed form accepted edit")
	}
	// Select/preset is also useful while closed, and never opens or executes it.
	auxiliaryRun(t, a, "commands.form", cmdexec.Args{Mode: "select", Target: "results.export", Fields: []cmdexec.FormField{{Name: "mode", Value: "selected"}, {Name: "format", Value: "json"}}})
	if a.commands.panel.Open() || a.exports.Slot().Busy || a.commands.panel.Value("format") != "json" {
		t.Fatal("preset executed")
	}
}
func TestAuxiliaryFormPreservesIncompleteJSONAndOwnCASIsNotSubmitted(t *testing.T) {
	a, _, _ := readingFixture(t)
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	auxiliaryRun(t, a, "commands.form", cmdexec.Args{Mode: "select", Target: "history.select"})
	auxiliaryRun(t, a, "commands.form", cmdexec.Args{Mode: "edit", Fields: []cmdexec.FormField{{Name: "ranges", Value: "["}}})
	if a.commands.panel.Value("ranges") != "[" {
		t.Fatal("incomplete JSON discarded")
	}
	saved := a.snapshotCommandPanel()
	b := &App{}
	b.restoreCommandPanel(saved)
	if b.commands.panel.Value("ranges") != "[" {
		t.Fatal("incomplete JSON lost at restart")
	}
	auxiliaryRun(t, a, "commands.form", cmdexec.Args{Mode: "select", Target: "commands.form"})
	a.commands.panel.State = a.commands.panel.WithField("projectionToken", "preserved hidden draft")
	spec, _ := findCommand("commands.form")
	var args cmdexec.Args
	json.Unmarshal(a.panelCommandArguments(spec.UICommandSpec), &args)
	if args.ProjectionToken != "" || a.commands.panel.Value("projectionToken") != "preserved hidden draft" {
		t.Fatal("self-referential CAS submitted or draft deleted")
	}
	ids := a.commandSuggestions("commands.form", "target")
	if len(ids) != len(commandDefinitions()) {
		t.Fatal("command ID candidates", len(ids))
	}
}
func TestAuxiliarySettingsCloseCancelsPendingApplyAndRejectsLateCallback(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, wait := gitSettingQueue(t, a)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.GitExecutable = appGitWrapper(t) })
	editForm(a, func(f *preferences.Form) { f.FontSize = 24 })
	r := a.ExecuteUICommand(a.pageCommandRequest("settings.apply", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	callback := <-queue
	generation := gitTask(a).Seq
	session := a.settings.State.Session()
	closed := auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "settings"})
	fs := presentationFacts(closed, "panel.closed")
	if a.settings.State.Open() || gitTask(a).Busy || gitTask(a).Seq != generation+1 || a.settings.State.Session() != session+1 || len(fs) != 1 || feature.PanelFact.In(fs[0].After).ProbeRunning {
		t.Fatal("close didn't cancel probe", closed)
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.FontSize = 19 })
	callback()
	if done := wait(r.RequestID); done.Status != "canceled" || a.prefs.FontSize != 13 || a.prefs.GitExecutable != "" || !a.settings.State.Open() || settingsForm(a).FontSize != 19 {
		t.Fatal("late apply changed new settings", done)
	}
}
func TestAuxiliarySettingsSessionFenceAndUnrelatedProbe(t *testing.T) {
	for _, mode := range []string{"session", "probe"} {
		t.Run(mode, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			queue, wait := gitSettingQueue(t, a)
			installSettingsViewFixture(a)
			wrapper := appGitWrapper(t)
			var r cmdexec.Result
			if mode == "session" {
				editForm(a, func(f *preferences.Form) { f.GitExecutable = wrapper })
				editForm(a, func(f *preferences.Form) { f.FontSize = 24 })
				r = a.ExecuteUICommand(a.pageCommandRequest("settings.apply", `{}`))
			} else {
				r = a.ExecuteUICommand(a.pageCommandRequest("git.probe", string(cmdexec.EncodeArgs(cmdexec.Args{Executable: cmdexec.Text(wrapper)}))))
			}
			callback := <-queue
			if mode == "session" {
				a.settings.State = a.settings.State.WithWindow(true, a.settings.State.Session()+1)
				editForm(a, func(f *preferences.Form) { f.FontSize = 19 })
			} else {
				auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "settings"})
				if !gitTask(a).Busy {
					t.Fatal("unrelated probe was canceled")
				}
			}
			callback()
			done := wait(r.RequestID)
			if mode == "session" {
				if done.Status != "canceled" || a.prefs.FontSize != 13 || a.prefs.GitExecutable != "" || settingsForm(a).FontSize != 19 {
					t.Fatal("session fence failed", done)
				}
			} else if done.Status != "completed" || gitProgram(a).Probe == nil {
				t.Fatal("unrelated probe lost", done)
			}
		})
	}
}
func TestAuxiliaryPanelCloseIdempotentPreservesDraftsAndUndo(t *testing.T) {
	a, _, _ := readingFixture(t)
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	a.selectPanelCommand("history.search")
	a.commands.panel.State = a.commands.panel.WithField("query", "kept")
	a.messagePanel, a.navigator = a.messagePanel.WithOpen(true), a.navigator.WithOpen(true)
	showHistory(a, true)
	a.exports.State = a.exports.State.Saved("/owned/saved.body")
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "unsaved font" })
	calls := 0
	a.current().undoRun.cancel = func() { calls++ }
	for _, panel := range []string{"commands", "settings", "message", "operations", "navigator", "export-notice"} {
		r := auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: panel})
		if len(presentationFacts(r, "panel.closed")) != 1 {
			t.Fatal("missing close fact", panel, r)
		}
		token := a.UIState().Token
		r = auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: panel})
		if len(r.Receipts) != 0 || a.UIState().Token != token {
			t.Fatal("idempotent close changed state", panel, r)
		}
	}
	if calls != 0 || a.commands.panel.Value("query") != "kept" || settingsForm(a).Font != "unsaved font" || a.prefs.Font == "unsaved font" || a.exports.Slot().Busy {
		t.Fatal("close applied draft or canceled unrelated work")
	}
	a.current().undoRun.cancel = nil
}
func TestAuxiliaryActualFormInputAndSettingsEscapeRouteCommands(t *testing.T) {
	a, _, _ := readingFixture(t)
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	a.selectPanelCommand("history.search")
	tt := ui.NewTester(a.commandPanelView, 900, 700)
	rect, ok := tt.Find("搜索内容")
	if !ok {
		t.Fatal("missing query field")
	}
	tt.ClickAt(rect.X+rect.W+24, rect.Y+rect.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("new draft — not executed")
	if a.commands.panel.Value("query") != "new draft — not executed" {
		t.Fatal("form input didn't apply", a.commands.panel.Values(), a.error)
	}
	records := a.operationStore().Snapshot()
	if records[len(records)-1].Command.ID != "commands.form" {
		t.Fatal("input bypassed command")
	}
	tt.Key(0, ui.KeyEscape)
	if a.commands.panel.Open() {
		t.Fatal("Escape didn't close form")
	}
	records = a.operationStore().Snapshot()
	if records[len(records)-1].Command.ID != "panel.close" {
		t.Fatal("Escape bypassed close command")
	}
	installSettingsViewFixture(a)
	settings := ui.NewTester(a.settingsView, 520, 700)
	settings.Key(0, ui.KeyEscape)
	if a.settings.State.Open() {
		t.Fatal("settings Escape not closed")
	}
	records = a.operationStore().Snapshot()
	if records[len(records)-1].Command.ID != "panel.close" {
		t.Fatal("settings Escape bypassed command")
	}
}

func TestAuxiliaryCommandFormCompositionAndMenuSwitchKeepTarget(t *testing.T) {
	a, _, _ := readingFixture(t)
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	a.selectPanelCommand("history.search")
	tt := ui.NewTester(a.commandPanelView, 900, 700)
	rect, ok := tt.Find("搜索内容")
	if !ok {
		t.Fatal("missing query")
	}
	tt.ClickAt(rect.X+rect.W+24, rect.Y+rect.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Compose("zhong", 5)
	tt.Type("中文草稿")
	if a.commands.panel.Value("query") != "中文草稿" || !a.commands.panel.Open() {
		t.Fatal("composition failed", a.commands.panel.Values(), a.error)
	}
	if err := tt.Click("选择命令"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("搜索版本代码 · code.search"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.commands.panel.ID() != "code.search" || a.commands.panel.Value("query") != "Second" {
		t.Fatal("old field overwrote newly selected form", a.commands.panel.Values(), a.error)
	}
	rect, ok = tt.Find("搜索内容 *")
	if !ok {
		rect, ok = tt.Find("搜索内容")
	}
	if !ok {
		t.Fatal("missing new query")
	}
	tt.ClickAt(rect.X+rect.W+24, rect.Y+rect.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("new target")
	if a.commands.panel.Value("query") != "new target" || a.error != "" {
		t.Fatal("new form focus/edit failed", a.commands.panel.Values(), a.error)
	}
}
func TestAuxiliaryModalBackdropAndEscapeUseCloseWithoutReplay(t *testing.T) {
	for _, panel := range []string{"commands", "settings", "message", "operations"} {
		for _, gesture := range []string{"backdrop", "escape"} {
			t.Run(panel+"/"+gesture, func(t *testing.T) {
				a, p, _ := readingFixture(t)
				var view func(*ui.Context)
				switch panel {
				case "commands":
					a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
					a.selectPanelCommand("history.search")
					view = a.commandPanelView
				case "settings":
					installSettingsViewFixture(a)
					view = a.settingsView
				case "message":
					a.messagePanel = a.messagePanel.WithOpen(true)
					a.messagePanel = a.messagePanel.WithCommit(p.commit)
					view = a.commitMessageView
				case "operations":
					installOperationsViewFixture(a)
					view = a.operationsView
				}
				tt := ui.NewTester(view, 900, 750)
				if gesture == "escape" {
					tt.Key(0, ui.KeyEscape)
				} else {
					tt.ClickAt(2, 2)
				}
				state, err := a.panelAux(panel)
				if err != nil || state.Visible {
					t.Fatal("modal stayed open", state, err)
				}
				records := a.operationStore().Snapshot()
				if len(records) == 0 || records[len(records)-1].Command == nil || records[len(records)-1].Command.ID != "panel.close" {
					t.Fatal("framework dismissal bypassed command")
				}
			})
		}
	}
}
