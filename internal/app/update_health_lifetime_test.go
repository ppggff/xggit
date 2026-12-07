package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/buildinfo"
	"xggit/internal/selfupdate"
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
	a.updates.manager = m
	t.Cleanup(a.stopUpdateHealth)
	return a, m, q
}

func TestUpdateHealthStartsFromCompletedStartupWithoutUserRootOrPaint(t *testing.T) {
	a, m, q := startupHealthFixture(t)
	original := a.updates.transaction
	before, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	roots := len(a.commands.executions)
	a.UIState()
	a.UIState()
	tt := ui.NewTester(func(c *ui.Context) { a.updatesView(c) }, 800, 800)
	_ = tt
	actual, err := m.Load()
	if err != nil || actual != before || a.updates.health != nil || a.updates.healthChecked {
		t.Fatal("projection or drawing started health", actual, err)
	}
	a.nextOpen()
	if !a.updateUIState().HealthChecking || a.updates.health == nil || a.updates.health.transaction != original || a.updates.health.manager != m || a.updates.health.generation == 0 || len(a.commands.executions) != roots {
		t.Fatal("startup did not own independent original health", a.updateUIState())
	}
	if restart := a.ExecuteUICommand(a.pageCommandRequest("app.restart", `{}`)); restart.Status != "rejected" || a.restartPending() {
		t.Fatal("restart raced an unacknowledged health lifecycle", restart)
	}
	awaitDiagnosticOwner(t, q)()
	actual, err = m.Load()
	if err != nil || actual.Phase != "healthy" || actual.ID != original.ID || a.updates.transaction != actual || a.updates.health != nil || a.updateUIState().HealthChecking || a.updateUIState().HealthError != "" || len(a.commands.executions) != roots {
		t.Fatal("actual health was not installed independently", actual, err, a.updateUIState())
	}
	saved, err := os.ReadFile(filepath.Join(m.Metadata().StateDir, "updates/transaction.json"))
	if err != nil {
		t.Fatal(err)
	}
	a.nextOpen()
	a.finishWorkspaceStartup()
	a.UIState()
	after, err := os.ReadFile(filepath.Join(m.Metadata().StateDir, "updates/transaction.json"))
	if err != nil || string(after) != string(saved) || a.updates.health != nil || len(a.commands.executions) != roots {
		t.Fatal("startup confirmation repeated", err)
	}
}

func TestUpdateHealthWaitsForStartupOwnersAndSnapshotInstallation(t *testing.T) {
	for _, mode := range []string{"queue", "open", "panel", "blocked", "missing-store", "update-job"} {
		t.Run(mode, func(t *testing.T) {
			a, m, _ := startupHealthFixture(t)
			expected := a.updates.transaction
			switch mode {
			case "queue":
				a.openQueue = []string{"not opened"}
			case "open":
				a.openJob.busy = true
			case "panel":
				a.resume.panels = &savedPanels{}
			case "blocked":
				a.resume.blocked = true
			case "missing-store":
				a.resume.store = nil
			case "update-job":
				a.updates.job.busy = true
			}
			a.startUpdateHealth()
			actual, err := m.Load()
			if err != nil || actual != expected || a.updates.health != nil || a.updates.healthChecked {
				t.Fatal("unfinished startup was confirmed", actual, err)
			}
		})
	}
	a, m, q := startupHealthFixture(t)
	a.updates.open = true
	a.settingsDraft.GitExecutable = "unsubmitted startup input"
	bytes, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(bytes, &saved); err != nil {
		t.Fatal(err)
	}
	a.updates.open = false
	a.settingsDraft.GitExecutable = ""
	a.resume.panels = &saved.Panels
	a.resume.inputs = saved.Inputs
	original := a.updates.transaction
	roots := len(a.commands.executions)
	// Direct snapshot installation remains separate from startup confirmation.
	a.restorePanels()
	a.UIState()
	actual, err := m.Load()
	if err != nil || actual != original || a.updates.health != nil || !a.updates.open || a.settingsDraft.GitExecutable != "unsubmitted startup input" {
		t.Fatal("snapshot executed health or lost restored state", actual, err)
	}
	a.nextOpen()
	awaitDiagnosticOwner(t, q)()
	if a.updates.transaction.Phase != "healthy" || len(a.commands.executions) != roots || a.prefs.GitExecutable == "unsubmitted startup input" {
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
				a.updates.manager = &selfupdate.Manager{}
				a.updates.transaction = sentinel
			case "transaction":
				a.updates.transaction = sentinel
			case "workspace":
				a.resume = &workspaceRuntime{store: a.resume.store}
			case "store":
				a.resume.store = nil
			case "scope":
				m.Close()
			case "generation":
				a.stopUpdateHealth()
			case "close":
				a.closing = true
				a.stopUpdateHealth()
				m.Close()
			}
			late()
			if a.updates.transaction.Phase == "healthy" || a.updates.health != nil || a.updateUIState().HealthChecking {
				t.Fatal("late health entered replacement", mode, a.updateUIState())
			}
			if (mode == "manager" || mode == "transaction") && a.updates.transaction != sentinel {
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
	original := a.updates.transaction
	a.updates.job.err = "original update error"
	a.updates.open = true
	a.nextOpen()
	awaitDiagnosticOwner(t, q)()
	actual, err := m.Load()
	state := a.updateUIState()
	if err != nil || actual != original || a.updates.transaction != original || state.HealthChecking || state.HealthError == "" || state.Error != "original update error" {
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
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{inputs: saved.Inputs}, uiPost: func(func()) {}}
	b.updates.manager = m
	b.updates.transaction = original
	b.resume.panels = &saved.Panels
	b.restorePanels()
	b.UIState()
	if b.updateUIState().HealthChecking || b.updateUIState().HealthError != "" || b.updates.health != nil || len(b.commands.executions) != 0 {
		t.Fatal("snapshot restored health execution or runtime failure")
	}
}
