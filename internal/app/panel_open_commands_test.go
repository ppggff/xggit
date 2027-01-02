package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/operation"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/settings"
	"xggit/internal/preferences"
	"xggit/internal/selfupdate"
)

func openTestPanel(t *testing.T, a *App, id string, args cmdexec.Payload) cmdexec.Result {
	t.Helper()
	r := a.invokeCommand(id, "test", args)
	if r.Status != "completed" {
		t.Fatal("panel open failed", r)
	}
	return r
}

// A pre-existing visible log is fixture state, without an additional user root
// in tests whose subject is the exact retained record collection.
func installOperationsViewFixture(a *App) {
	showHistory(a, true)
}

func showHistory(a *App, open bool) {
	a.operations.State = a.operations.State.WithOpen(open, a.operations.State.Session())
	if open {
		a.operations.Refresh(a.operationsHost())
	}
}

// setHistory installs a changed view of the history, as a saved one.
func setHistory(a *App, edit func(*operations.SavedHistory)) {
	v := a.operations.State.Save()
	edit(&v)
	a.operations.Restore(a.operationsHost(), v)
}

func wordsIn(locale string) func(string) string {
	return func(key string) string { return localize(locale, key) }
}

// Draft/widget tests start from an installed edit session, without toolbar-use
// persistence or the dismissals of an explicit user opener. TestPanelSettings*
// separately verifies the real opener and its session/default contract.
func installSettingsViewFixture(a *App) {
	a.settings.State = a.settings.State.Filled(a.prefs.Values(), a.tr).WithWindow(true, a.settings.State.Session()+1)
}

func TestPanelOpenActualDraftsEffectsAndNoUnrelatedCancellation(t *testing.T) {
	for _, id := range []string{"settings.open", "repo.ssh.dialog", "operations.open", "app.updates"} {
		t.Run(id, func(t *testing.T) {
			a, s, p := operationFixture(t)
			a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
			showActivity(a, true)
			editSSH(a, func(f *connections.Form) { f.Port, f.Path = "invalid draft", "/unfinished path" })
			canceled := 0
			s.undoRun.cancel = func() { canceled++ }
			p.fileJob = cmdexec.Slot{Busy: true, Seq: 9}
			r := openTestPanel(t, a, id, cmdexec.Empty{})
			facts := presentationFacts(r, "panel.opened")
			if len(facts) != 1 || r.Target == nil || !feature.PanelFact.In(*r.Target).Visible || a.commandPanel.Open() || canceled != 0 || !p.fileJob.Busy || p.fileJob.Seq != 9 || len(r.Tasks) != 0 {
				t.Fatal("opener did not publish its actual application effect", r)
			}
			closed := presentationFacts(r, "panel.closed")
			want := 1
			if id == "app.updates" {
				want++
			}
			if len(closed) != want {
				t.Fatal("missing original-root dismissal", r)
			}
			for _, receipt := range r.Receipts {
				if receipt.ExecutionID != r.RequestID {
					t.Fatal("unrelated coordination root", r)
				}
			}
			if id == "repo.ssh.dialog" && (sshForm(a).Port != "invalid draft" || sshForm(a).Path != "/unfinished path" || sshForm(a).Git != "git" || sshForm(a).Python != "python3" || sshForm(a).Adapter != "" || a.connections.State.Session() != 1) {
				t.Fatal("opener lost raw draft or wrong defaults", sshForm(a))
			}
			if id == "settings.open" && (a.settings.State.Session() != 1 || settingsForm(a).Font != a.prefs.Font || settingsForm(a).AutomationEnabled == nil) {
				t.Fatal("missing owned settings draft")
			}
			feature.PanelFact.In(facts[0].After).Visible = false
			retained, _ := a.UICommandResult(r.RequestID)
			if !feature.PanelFact.In(presentationFacts(retained, "panel.opened")[0].After).Visible {
				t.Fatal("shared effect payload")
			}
		})
	}
}

func TestCommandPanelSessionSurvivesOnlyWithinOneOpening(t *testing.T) {
	for _, mode := range []string{"prefill", "resume", "still-open"} {
		t.Run(mode, func(t *testing.T) {
			a, _, _, _ := keyboardFixture(t)
			fill := formExample{Target: "commands.library.open"}
			openTestPanel(t, a, "commands.open", fill)
			menu := ui.NewTester(a.commandPanelView, 1100, 760)
			b, ok := menu.Find("关闭")
			if !ok {
				t.Fatal("missing panel close")
			}
			x, y := b.X+b.W/2, b.Y+b.H/2
			menu.Press(x, y)
			first := a.commandPanel.Session()
			reopen := mode != "still-open"
			if reopen {
				auxiliaryRun(t, a, "panel.close", panelExample{Panel: "commands"})
			}
			previous := a.commandPanel.Session()
			if mode == "resume" {
				fill = formExample{}
			}
			r := openTestPanel(t, a, "commands.open", fill)
			next := a.commandPanel.Session()
			if first == 0 || (next != first) != reopen || !a.commandPanel.Open() {
				t.Error("unexpected panel session", first, previous, next)
			}
			if reopen {
				shown := presentationFacts(r, "panel.opened")
				if len(shown) != 1 || feature.PanelFact.In(shown[0].Before).Session != previous || feature.PanelFact.In(shown[0].After).Session != next {
					t.Error("open receipt lost its two window sessions", previous, next)
				}
			}
			if mode != "resume" {
				form := presentationFacts(r, "command.form.applied")
				if len(form) != 1 || feature.PanelFact.In(form[0].Before).Session != previous || feature.PanelFact.In(form[0].After).Session != previous {
					t.Error("applying the form changed the window session")
				}
			}
			n := a.commands.Len()
			menu.Release(x, y)
			settleKeyboard(menu)
			if a.commandPanel.Open() != reopen || reopen && a.commands.Len() != n || !reopen && a.commands.Len() != n+1 {
				t.Error("close press crossed sessions or was lost in the original window", a.commandPanel.Open(), a.commands.Len()-n)
			}
		})
	}
}

func TestPanelSettingsKeepsOpenDraftAndReopenResetsSession(t *testing.T) {
	a, _, _ := operationFixture(t)
	openTestPanel(t, a, "settings.open", cmdexec.Empty{})
	editForm(a, func(f *preferences.Form) { f.Font = "unfinished" })
	openTestPanel(t, a, "settings.open", cmdexec.Empty{})
	if settingsForm(a).Font != "unfinished" || a.settings.State.Session() != 1 {
		t.Fatal("reselecting the open settings lost the current edit session")
	}
	openTestPanel(t, a, "panel.close", panelExample{Panel: "settings"})
	openTestPanel(t, a, "settings.open", cmdexec.Empty{})
	if settingsForm(a).Font != a.prefs.Font || a.settings.State.Session() != 3 {
		t.Fatal("opening settings after close did not initialize a new edit session")
	}
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	_, wait := gitSettingQueue(t, a) // hold the verification until after checking the busy state
	editForm(a, func(f *preferences.Form) { f.GitExecutable = appGitWrapper(t) })
	pending := a.ExecuteUICommand(a.pageCommandRequest("settings.apply", `{}`))
	if pending.Status != "accepted" || !a.connections.VerifiesSettings() {
		t.Fatal("the settings do not wait for their program", pending.Status, pending.Error)
	}
	before := a.settings.Report(a.settingsHost())
	draft := settingsForm(a)
	r := a.invokeCommand("settings.open", "test", cmdexec.Empty{})
	if r.Status != "rejected" || len(r.Receipts) != 0 || !reflect.DeepEqual(before, a.settings.Report(a.settingsHost())) || !reflect.DeepEqual(draft, settingsForm(a)) || !a.commandPanel.Open() || !gitTask(a).Busy {
		t.Fatal("busy opener changed draft or dismissed origin", r)
	}
	if r := editSetting(a, "font", "typed too late"); r.Status != "rejected" || !reflect.DeepEqual(draft, settingsForm(a)) {
		t.Fatal("the form changed while its program was tested", r)
	}
	if r := a.invokeCommand("theme.editor", "test", cmdexec.Empty{}); r.Status != "rejected" || a.themes.State.Open() {
		t.Fatal("the editor covered settings that wait for their program", r)
	}
	if final := wait(pending.RequestID); final.Status != "completed" || a.connections.VerifiesSettings() || a.prefs.GitExecutable != draft.GitExecutable || len(presentationFacts(final, "settings.applied")) != 1 {
		t.Fatal("rejected intervening commands lost the original apply", final.Status, final.Error)
	}
}

func TestPanelOpenCommandFormAtomicPreparationAndOwnedTaskRelease(t *testing.T) {
	a, _, _ := operationFixture(t)
	setCatalogOpen(a, true)
	a.commandLibrary = a.commandLibrary.WithVisibility(true, a.commandLibrary.Session())
	a.catalog.Verifying(true)
	canceled := 0
	*a.catalog.Slot() = cmdexec.Slot{Busy: true, Seq: 7, Cancel: func() { canceled++ }}
	r := a.invokeCommand("commands.open", "test", formExample{Target: "history.search", Fields: []cmdexec.FormField{{Name: "missing", Value: "no"}}})
	if r.Status != "rejected" || !shownCatalog(a).Open || !a.commandLibrary.Open() || canceled != 0 {
		t.Fatal("invalid prefill dismissed panels or task", r)
	}
	r = openTestPanel(t, a, "commands.open", formExample{Target: "history.search", Fields: []cmdexec.FormField{{Name: "query", Value: "unsubmitted"}}})
	if shownCatalog(a).Open || a.commandLibrary.Open() || canceled != 1 || a.commandPanel.Value("query") != "unsubmitted" || len(presentationFacts(r, "command.form.applied")) != 1 || len(presentationFacts(r, "panel.closed")) != 2 {
		t.Fatal("prepared form or original task ownership lost", r)
	}
	openTestPanel(t, a, "commands.open", cmdexec.Empty{})
	if a.commandPanel.Value("query") != "unsubmitted" || canceled != 1 {
		t.Fatal("implicit reopen discarded draft or canceled twice")
	}
	// Observing ui.state does not execute a second command root.
	before := a.commands.Count()
	openTestPanel(t, a, "commands.open", formExample{Target: "ui.state"})
	if a.commands.Count() != before+1 || a.commandPanel.result.RequestID != "" || a.commandPanel.result.CommandID != "ui.state" {
		t.Fatal("opener submitted nested query")
	}
}

func TestPanelPreparedOpenRejectsChangedDraftSourceCancelAndShutdown(t *testing.T) {
	for _, scenario := range []string{"draft", "source", "cancel", "shutdown"} {
		a, s, _ := operationFixture(t)
		a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
		id := "settings.open"
		if scenario == "source" {
			id = "commands.open"
		}
		v, err := prepareWindowCommand(a, id, formUpdateExample{})
		if err != nil {
			t.Fatal(err)
		}
		e, err := v.start(cmdexec.Result{RequestID: operation.Token(), CommandID: id})
		if err != nil {
			t.Fatal(err)
		}
		a.commands.active = e
		switch scenario {
		case "draft":
			editForm(a, func(f *preferences.Form) { f.Font = "later draft" })
		case "source":
			s.commandEpoch++
		case "cancel":
			e.Kernel.Cancel("canceled", "test")
		case "shutdown":
			a.closing = true
		}
		if err := a.applyAuxiliary(e); err == nil || len(e.Kernel.Snapshot().Receipts) != 0 || a.settings.State.Open() {
			t.Fatal("invalidated opener published", scenario, err)
		}
	}
}

func TestPanelUpdateTransactionReadFailureAndLiveOwnership(t *testing.T) {
	a, _, _ := operationFixture(t)
	root := t.TempDir()
	m, err := selfupdate.Open(filepath.Join(root, "fixture.app"), root, "test.panel", "1", "darwin-arm64")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	setUpdateManager(a, m)
	path := filepath.Join(root, "updates", "transaction.json")
	if err := os.WriteFile(path, []byte("invalid JSON"), 0600); err != nil {
		t.Fatal(err)
	}
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	showActivity(a, true)
	r := a.invokeCommand("app.updates", "test", cmdexec.Empty{})
	if r.Status != "failed" || len(r.Receipts) != 0 || a.updates.State.Open() || !a.commandPanel.Open() || !a.activity.State.Open() {
		t.Fatal("failed disk read published or hid source", r)
	}
	setUpdateTransaction(a, selfupdate.Transaction{ID: "live", Phase: "installing"})
	*a.updates.Task() = cmdexec.Slot{Busy: true, Seq: 8}
	a.updates.State = a.updates.State.WithInstalling(true)
	r = openTestPanel(t, a, "app.updates", cmdexec.Empty{})
	if a.updates.State.Transaction().ID != "live" || a.updates.State.Transaction().Phase != "installing" || !a.updates.Task().Busy || len(r.Tasks) != 0 {
		t.Fatal("opener resumed or replaced live transaction", r)
	}
	// Loading an owned on-disk transaction is observation, without update work.
	a.updates.Task().Busy = false
	a.updates.State = a.updates.State.WithInstalling(false)
	stored := selfupdate.Transaction{Schema: 1, ID: "00112233445566778899aabbccddeeff", Target: m.Target, Identity: m.Identity, Phase: "failed"}
	data, _ := json.Marshal(stored)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	r = openTestPanel(t, a, "app.updates", cmdexec.Empty{})
	if a.updates.State.Transaction() != stored || len(presentationFacts(r, "panel.refreshed")) != 1 || a.updates.Task().Busy {
		t.Fatal("transaction observation missing actual effect", r)
	}
}

func TestPanelUpdateOpensBesideAnotherInstallation(t *testing.T) {
	a, _, _ := operationFixture(t)
	root := t.TempDir()
	m, err := selfupdate.Open(filepath.Join(root, "fixture.app"), root, "test.panel", "1", "darwin-arm64")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	setUpdateManager(a, m)
	for _, phase := range []string{"healthy", "installed"} {
		a.updates.State = a.updates.State.WithOpen(false, a.updates.State.Session()).WithUnavailable("")
		data, _ := json.Marshal(selfupdate.Transaction{Schema: 1, ID: "00112233445566778899aabbccddeeff", Target: "/other/xggit.app", Identity: m.Identity, Phase: phase})
		path := filepath.Join(root, "updates", "transaction.json")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		a.updates.Load()
		openTestPanel(t, a, "app.updates", cmdexec.Empty{})
		reason := a.UIState().Updates.Unavailable
		if !a.updates.State.Open() || a.updates.State.Transaction().ID != "" || strings.Contains(reason, "/other/xggit.app") != (phase == "installed") || phase == "healthy" && reason != "" {
			t.Fatal(phase, reason)
		}
		if after, err := os.ReadFile(path); err != nil || string(after) != string(data) {
			t.Fatal("opening changed the other journal", err)
		}
	}
}

func TestPanelDiagnosticTransitionsKeepRootAndCancelOwnedReads(t *testing.T) {
	for _, id := range []string{"diagnostics.settings", "diagnostics.operations"} {
		a, _, _ := operationFixture(t)
		setLogs(a, func(v *logs.Saved) { v.Diagnostics, v.Logs.DetailOpen, v.Logs.FromOperations = true, true, true })
		canceled := 0
		*logTask(a) = cmdexec.Slot{Busy: true, Seq: 3, Cancel: func() { canceled++ }}
		*logFollow(a) = cmdexec.Slot{Busy: true, Seq: 4, Cancel: func() { canceled++ }}
		*a.exports.Slot() = cmdexec.Slot{Busy: true, Seq: 5}
		r := openTestPanel(t, a, id, cmdexec.Empty{})
		if a.logs.State.Open() || a.logs.State.DetailOpen() || canceled != 2 || logTask(a).Seq != 4 || logFollow(a).Seq != 5 || !a.exports.Slot().Busy || len(presentationFacts(r, "panel.closed")) != 1 || len(presentationFacts(r, "panel.task.cancel.requested")) != 2 {
			t.Fatal("diagnostic transition lost original effects or canceled unrelated export", r)
		}
		aux := auxiliaryOf(a.commands.Execution(r.RequestID))
		if aux.panelOpen != nil || feature.PanelFact.In(aux.before) != nil || feature.PanelFact.In(aux.after) != nil {
			t.Fatal("terminal kept prepared owners and drafts")
		}
		late := 0
		a.completeTask(logTask(a), 3, func() { late++ }, nil, cmdkernel.DiscardCanceledRead)
		a.completeTask(logFollow(a), 4, func() { late++ }, nil, cmdkernel.DiscardCanceledRead)
		if late != 0 {
			t.Fatal("dismissed diagnostic generation accepted late result")
		}
	}
	a, _, _ := operationFixture(t)
	if r := a.invokeCommand("diagnostics.settings", "test", cmdexec.Empty{}); r.Status != "rejected" || a.settings.State.Open() {
		t.Fatal("closed origin accepted", r)
	}
	setLogs(a, func(v *logs.Saved) { v.Diagnostics = true })
	if r := a.invokeCommand("diagnostics.operations", "test", cmdexec.Empty{}); r.Status != "rejected" || a.operations.State.Open() {
		t.Fatal("wrong origin accepted", r)
	}
}

func TestPanelCancellationDoesNotReachReplacementGeneration(t *testing.T) {
	a, _, _ := operationFixture(t)
	setCatalogOpen(a, true)
	a.catalog.Verifying(true)
	oldCanceled, newCanceled := 0, 0
	*a.catalog.Slot() = cmdexec.Slot{Busy: true, Seq: 7, Cancel: func() { oldCanceled++ }}
	v, err := prepareWindowCommand(a, "commands.open", formUpdateExample{})
	if err != nil {
		t.Fatal(err)
	}
	e, err := v.start(cmdexec.Result{RequestID: operation.Token(), CommandID: "commands.open"})
	if err != nil {
		t.Fatal(err)
	}
	a.commands.active = e
	// Publication observers may mount another generation before cancellation is
	// consumed. The old request must not cancel that replacement job.
	e.Kernel.AfterCommit = func() { *a.catalog.Slot() = cmdexec.Slot{Busy: true, Seq: 8, Cancel: func() { newCanceled++ }} }
	if err := a.applyAuxiliary(e); err != nil {
		t.Fatal(err)
	}
	if oldCanceled != 0 || newCanceled != 0 || a.catalog.Slot().Seq != 8 || !a.catalog.Slot().Busy {
		t.Fatal("cancellation reached replacement task")
	}
	facts := e.Kernel.Snapshot().Receipts[0].Effects
	found := false
	for _, f := range facts {
		if f.Kind == "panel.task.cancel.requested" {
			found = feature.PanelFact.In(f.After).TaskGeneration == 7 && feature.PanelFact.In(f.After).TaskCancellationRequested
		}
	}
	if !found {
		t.Fatal("missing fixed cancellation request")
	}
	e.Kernel.FinishBody(nil)
}

func TestPanelSnapshotInstallationPreservesDraftsWithoutOpeningCommands(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "restored unfinished font" })
	changeSettings(a, func(v *settings.SavedSettings) { v.AutoLimitText = "invalid limit" })
	editSSH(a, func(f *connections.Form) {
		*f = connections.Form{Open: true, Address: connectionform.Address{Host: "unfinished host", Port: "invalid port", Git: "custom git"}}
	})
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	a.selectPanelCommand("updates.install")
	panels := savedPanels{SavedSettings: settings.SavedSettings{Settings: true, SettingsDraft: settingsForm(a), AutoLimitText: a.settings.State.LimitText()}, SavedWindow: a.connections.State.Save(), Operations: true, ActionFilter: "kept filter", ActionRepoOnly: true, savedUpdates: savedUpdates{Updates: true}, Commands: a.snapshotCommandPanel()}
	b, _, _ := operationFixture(t)
	b.resume = &workspaceRuntime{panels: &panels}
	// A transaction read here would fail. Installation must not load or execute it.
	root := t.TempDir()
	m, err := selfupdate.Open(filepath.Join(root, "fixture.app"), root, "test.restore", "1", "darwin-arm64")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	if err := os.WriteFile(filepath.Join(root, "updates", "transaction.json"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	setUpdateManager(b, m)
	b.restorePanels()
	if !b.settings.State.Open() || settingsForm(b).Font != settingsForm(a).Font || b.settings.State.LimitText() != "invalid limit" || sshForm(b) != sshForm(a) || !b.operations.State.Open() || b.operations.State.Query() != "kept filter" || b.operations.State.Scope() != "repository" || !b.updates.State.Open() || b.updates.Task().Busy || b.openJob.Busy || gitTask(b).Busy || sshTask(b).Busy || b.commands.Count() != 0 || b.settings.State.Session() != 0 || b.connections.State.Session() != 0 || b.commandPanel.ID() != "updates.install" || b.commandPanel.result.RequestID != "" || b.keyboard.Waiting().Key != "" || (b.actions != nil && len(b.actions.Snapshot()) != 0) {
		t.Fatal("snapshot replayed an opener, submitted a draft, or lost owned state")
	}
}

// Exercise the installed declaration up to the original pre-commit boundary.
func prepareWindowCommand(a *App, id string, args formUpdateExample) (*preparedCommand, error) {
	d, _ := findCommand(id)
	return d.formalRoute.prepare(a, UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args)}, commandInput{Repository: args.Repository, Page: args.Page})
}
