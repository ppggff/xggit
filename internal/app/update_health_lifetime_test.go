package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/feature/workspace"

	"xggit/internal/buildinfo"
	"xggit/internal/preferences"
	"xggit/internal/selfupdate"

	"github.com/egoist/mygo/ui"
)

// Real signed installed bundle/journal from the formal check/install path, then
// reopen as the candidate's new running process. No Finder or network double is
// used for health IO; native full-process startup remains separate acceptance.
func startupHealthFixture(t *testing.T) (*App, *selfupdate.Manager, chan func()) {
	t.Helper()
	a, old, q, _ := installedRecoveryFixture(t)
	metadata := old.Metadata()
	old.Close()
	m, err := selfupdate.Open(metadata.Target, metadata.StateDir, metadata.Identity, "1.1.0", metadata.Architecture)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	version := buildinfo.Version
	buildinfo.Version = "1.1.0"
	t.Cleanup(func() { buildinfo.Version = version })
	setUpdateManager(a, m)
	t.Cleanup(a.updates.StopConfirming)
	return a, m, q
}

func TestUpdateHealthStartsFromCompletedStartupWithoutUserRootOrPaint(t *testing.T) {
	a, m, q := startupHealthFixture(t)
	original := a.updates.State.Transaction()
	before, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	roots := a.commands.Count()
	a.UIState()
	a.UIState()
	tt := ui.NewTester(func(c *ui.Context) { a.updatesView(c) }, 800, 800)
	_ = tt
	actual, err := m.Load()
	if err != nil || actual != before || a.updates.Confirming() || a.updates.State.Confirmed() {
		t.Fatal("projection or drawing started health", actual, err)
	}
	a.nextOpen()
	if !a.updates.Summary(a.updatesHost()).HealthChecking || !a.updates.Confirming() || a.commands.Count() != roots {
		t.Fatal("startup did not own independent original health", a.updates.Summary(a.updatesHost()))
	}
	if restart := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`)); restart.Status != "rejected" || a.restarts.Pending() {
		t.Fatal("restart raced an unacknowledged health lifecycle", restart)
	}
	awaitDiagnosticOwner(t, q)()
	actual, err = m.Load()
	if err != nil || actual.Phase != "healthy" || actual.ID != original.ID || a.updates.State.Transaction() != actual || a.updates.Confirming() || a.updates.Summary(a.updatesHost()).HealthChecking || a.updates.Summary(a.updatesHost()).HealthError != "" || a.commands.Count() != roots {
		t.Fatal("actual health was not installed independently", actual, err, a.updates.Summary(a.updatesHost()))
	}
	saved, err := os.ReadFile(filepath.Join(m.Metadata().StateDir, "updates/transaction.json"))
	if err != nil {
		t.Fatal(err)
	}
	a.nextOpen()
	a.finishWorkspaceStartup()
	a.UIState()
	after, err := os.ReadFile(filepath.Join(m.Metadata().StateDir, "updates/transaction.json"))
	if err != nil || string(after) != string(saved) || a.updates.Confirming() || a.commands.Count() != roots {
		t.Fatal("startup confirmation repeated", err)
	}
}

func TestUpdateHealthWaitsForStartupOwnersAndSnapshotInstallation(t *testing.T) {
	for _, mode := range []string{"queue", "open", "panel", "blocked", "missing-store", "update-job"} {
		t.Run(mode, func(t *testing.T) {
			a, m, _ := startupHealthFixture(t)
			expected := a.updates.State.Transaction()
			switch mode {
			case "queue":
				a.openQueue = []string{"not opened"}
			case "open":
				a.openJob.Busy = true
			case "panel":
				a.resume.panels = &savedPanels{}
			case "blocked":
				a.resume.blocked = true
			case "missing-store":
				a.resume.store = nil
			case "update-job":
				a.updates.Task().Busy = true
			}
			a.confirmUpdate()
			actual, err := m.Load()
			if err != nil || actual != expected || a.updates.Confirming() || a.updates.State.Confirmed() {
				t.Fatal("unfinished startup was confirmed", actual, err)
			}
		})
	}
	a, m, q := startupHealthFixture(t)
	openUpdates(a, true)
	editForm(a, func(f *preferences.Form) { f.GitExecutable = "unsubmitted startup input" })
	bytes, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(bytes, &saved); err != nil {
		t.Fatal(err)
	}
	openUpdates(a, false)
	editForm(a, func(f *preferences.Form) { f.GitExecutable = "" })
	a.resume.panels = &saved.Panels
	a.resume.input = workspace.NewInputs(saved.Inputs, a.resume.input.Focus(), a.resume.input.Pending(), a.resume.input.Restoring())
	original := a.updates.State.Transaction()
	roots := a.commands.Count()
	// Direct snapshot installation remains separate from startup confirmation.
	a.restorePanels()
	a.UIState()
	actual, err := m.Load()
	if err != nil || actual != original || a.updates.Confirming() || !a.updates.State.Open() || settingsForm(a).GitExecutable != "unsubmitted startup input" {
		t.Fatal("snapshot executed health or lost restored state", actual, err)
	}
	a.nextOpen()
	awaitDiagnosticOwner(t, q)()
	if a.updates.State.Transaction().Phase != "healthy" || a.commands.Count() != roots || a.prefs.GitExecutable == "unsubmitted startup input" {
		t.Fatal("startup submitted draft or created a command root")
	}
}

func TestUpdateHealthLateResultCannotInstallInReplacementScene(t *testing.T) {
	for _, mode := range []string{"manager", "transaction", "workspace", "store", "scope", "generation", "close"} {
		t.Run(mode, func(t *testing.T) {
			a, m, q := startupHealthFixture(t)
			a.nextOpen()
			late := awaitDiagnosticOwner(t, q)
			sentinel := selfupdate.Transaction{ID: "replacement", Version: "8.0.0", Phase: "installed"}
			switch mode {
			case "manager":
				setUpdateManager(a, &selfupdate.Manager{})
				setUpdateTransaction(a, sentinel)
			case "transaction":
				setUpdateTransaction(a, sentinel)
			case "workspace":
				a.resume = &workspaceRuntime{store: a.resume.store}
			case "store":
				a.resume.store = nil
			case "scope":
				m.Close()
			case "generation":
				a.updates.StopConfirming()
			case "close":
				a.closing = true
				a.updates.StopConfirming()
				m.Close()
			}
			late()
			if a.updates.State.Transaction().Phase == "healthy" || a.updates.Confirming() || a.updates.Summary(a.updatesHost()).HealthChecking {
				t.Fatal("late health entered replacement", mode, a.updates.Summary(a.updatesHost()))
			}
			if (mode == "manager" || mode == "transaction") && a.updates.State.Transaction() != sentinel {
				t.Fatal("late result replaced current transaction")
			}
		})
	}
}

func TestUpdateHealthActualSaveFailureVisibleWithoutChangingOriginalJournal(t *testing.T) {
	a, m, q := startupHealthFixture(t)
	if os.Geteuid() == 0 {
		t.Skip("save permission failure requires non-root")
	}
	path := filepath.Join(m.Metadata().StateDir, "updates")
	if err := os.Chmod(path, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0700) })
	original := a.updates.State.Transaction()
	a.updates.Task().Err = "original update error"
	openUpdates(a, true)
	a.nextOpen()
	awaitDiagnosticOwner(t, q)()
	actual, err := m.Load()
	state := a.updates.Summary(a.updatesHost())
	if err != nil || actual != original || a.updates.State.Transaction() != original || state.HealthChecking || state.HealthError == "" || state.Error != "original update error" {
		t.Fatal("failed health publication changed journal or hid error", actual, err, state)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.updatesView(c) }, 800, 800)
	if !tt.HasText(state.HealthError) || !tt.HasText("original update error") {
		t.Fatal("actual health failure not visible", tt.Texts())
	}
	bytes, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(bytes, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{input: workspace.NewInputs(saved.Inputs, "", nil, "")}, uiPost: func(func()) {}}
	setUpdateManager(b, m)
	setUpdateTransaction(b, original)
	b.resume.panels = &saved.Panels
	b.restorePanels()
	b.UIState()
	if b.updates.Summary(b.updatesHost()).HealthChecking || b.updates.Summary(b.updatesHost()).HealthError != "" || b.updates.Confirming() || b.commands.Count() != 0 {
		t.Fatal("snapshot restored health execution or runtime failure")
	}
}
