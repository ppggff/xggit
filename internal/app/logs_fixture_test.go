package app

import (
	"encoding/base64"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/logs"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
)

// showLogs gives the console records as if it had read them from the store.
func showLogs(a *App, entries ...diagnostic.Entry) {
	a.logs.Adopt(logs.NewSnapshot(diagnostic.Default.Run(), nil, entries))
}

// setLogs changes the console as a restored window does. Its records come with
// showLogs afterwards.
func setLogs(a *App, edit func(*logs.Saved)) {
	v := a.logs.Save()
	edit(&v)
	a.logs.Restore(v)
}

// restoreLogs gives the console the view that another window has saved.
func restoreLogs(a *App, saved logs.SavedConsole) {
	setLogs(a, func(v *logs.Saved) { v.Logs = saved })
}

// showLogRecord opens a console that has read only one record, and the record.
func showLogRecord(a *App, e diagnostic.Entry, section string) {
	setLogs(a, func(v *logs.Saved) {
		v.Diagnostics, v.Logs.DetailOpen, v.Logs.DetailRun, v.Logs.DetailID, v.Logs.Section = true, true, e.Run, e.ID, section
		v.Logs.Reading = nil
	})
	showLogs(a, e)
}

// logFixtureEntries are four records of two runs.
func logFixtureEntries() []diagnostic.Entry {
	run, now := diagnostic.Default.Run(), time.Now()
	return []diagnostic.Entry{
		{Run: "older", ID: 1, Repository: "repo-1", Kind: "app", Operation: "load-file", Started: now.Add(-time.Hour), Result: "interrupted"},
		{Run: run, ID: 1, Repository: "repo-1", Kind: "app", Operation: "load-history", Started: now, Result: "ok", ActionID: "action-A"},
		{Run: run, ID: 2, Parent: 1, Repository: "repo-1", Kind: "git", Operation: "log", Started: now, Result: "ok", ActionID: "action-A", Detail: &diagnostic.Detail{Executable: "git", Args: []string{"log", "sensitive-argument"}, Stdout: []byte("Alpha alpha\nAlpha other\n"), Stderr: []byte{'e', 0, 255}}},
		{Run: run, ID: 3, Repository: "repo-2", Kind: "git", Operation: "show", Started: now, Result: "timeout"},
	}
}

// watchLogs lets the console follow the store as a restored window does, and
// then shows the records of the fixture again.
func watchLogs(t *testing.T, a *App, q chan func()) {
	t.Helper()
	a.logs.Resume(a.logsHost())
	awaitDiagnosticOwner(t, q)()
	if !logState(a).Watching {
		t.Fatal("the console does not follow the store")
	}
	showLogs(a, logFixtureEntries()...)
}

// logPanel is the console as the next frame offers it.
func logPanel(a *App) logs.Panel {
	var p logs.Panel
	_ = ui.NewTester(func(c *ui.Context) { p = a.logsPanel(c) }, 1100, 800)
	return p
}

// logFocus counts the commands that have asked for the keyboard in the text.
func logFocus(a *App) uint64 { return logPanel(a).Model.Detail().BodyFocusSerial }

// logReport is what copying the filtered list gives.
func logReport(t *testing.T, a *App) string {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c) }, 500, 300)
	diagnosticExecute(t, a, "copy", `{"scope":"filtered"}`)
	return tt.Clipboard()
}

// replaceLogConsole puts another session of the console, with the same
// conditions, in the place of the one shown.
func replaceLogConsole(t *testing.T, a *App) {
	t.Helper()
	before := a.logs.State.Session()
	a.logs.State = a.logs.State.Closed()
	v := a.logs.State.Save()
	v.Diagnostics = true
	a.logs.State = logs.Restore(v)
	if a.logs.State.Session() == before {
		t.Fatal("the console was not replaced")
	}
}

func logState(a *App) logs.Summary { return a.logs.Summary(a.logsHost()) }

func logTask(a *App) *cmdexec.Slot   { task, _ := a.logs.Slots(); return task }
func logFollow(a *App) *cmdexec.Slot { _, follow := a.logs.Slots(); return follow }

// logReading is the reading that commands have given the shown text.
func logReading(a *App) stdreader.ReadingState {
	return a.logs.State.Save().Logs.Reading[a.logs.State.Section()]
}

func logText(t *testing.T, a *App) string {
	t.Helper()
	v, err := a.logs.Text(a.commandRun())
	if err != nil {
		t.Fatal(err)
	}
	return v.Text.String()
}

// logBinary is how output that is no text is shown and copied.
func logBinary(output []byte) string {
	return "[base64]\n" + base64.StdEncoding.EncodeToString(output)
}

func manyLogs(n int) []diagnostic.Entry {
	entries := make([]diagnostic.Entry, n)
	for i := range entries {
		entries[i] = diagnostic.Entry{ID: uint64(i + 1), Run: "fixture", Started: time.Unix(int64(i), 0), Kind: "git", Operation: "log", Repository: "repo-1", Result: "ok"}
		if i%4 == 0 {
			entries[i].Kind, entries[i].Operation = "app", "load-history"
		} else {
			entries[i].Parent = uint64(i - i%4 + 1)
		}
	}
	return entries
}
