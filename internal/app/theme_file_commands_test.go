package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/theme"
	"xggit/internal/preferences"
	"xggit/internal/themeedit"
	"xggit/internal/workspacenav"
)

func themeFileFixture(t *testing.T) (*App, chan func(), string, []byte) {
	t.Helper()
	a, _, _ := operationFixture(t)
	q := fileSelectionQueue(a)
	path := filepath.Join(t.TempDir(), "theme.json")
	data := []byte(`{"version":1,"id":"custom:foreign","name":"Imported","base":"gitweb","colors":{"ui.Background":"#102030"}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	// Local file operations must not probe, resolve or inherit this invalid Git.
	a.prefs.GitExecutable = filepath.Join(t.TempDir(), "missing-git")
	return a, q, path, data
}

func TestThemeImportAtomicActualFactSettingsAndSnapshotRestore(t *testing.T) {
	a, q, path, data := themeFileFixture(t)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "unsubmitted" })
	before := cmdkernel.Key(a.prefs)
	cancels := 0
	a.current().undoRun.cancel = func() { cancels++ }
	r := a.ExecuteUICommand(a.pageExportRequest("theme.import", themeExample{Path: path}))
	if r.Status != "accepted" || len(r.Receipts) != 0 || a.themes.State.Open() || !a.settings.State.Open() || a.chooseJob.Binding != nil || cancels != 0 {
		t.Fatal("import changed state before read success", r, cancels)
	}
	r = waitExport(t, a, q, r)
	facts := presentationFacts(r, "theme.imported")
	if r.Status != "completed" || len(facts) != 1 || a.settings.State.Open() || !a.themes.State.Open() || !themeShown(a).ReturnSettings || themeShown(a).Draft.ID != "" || themeShown(a).Hex != "#102030" || settingsForm(a).Font != "unsubmitted" || cmdkernel.Key(a.prefs) != before {
		t.Fatal("import applied/saved or lost settings draft", r)
	}
	f := theme.EditorFact.In(facts[0].After)
	if f.FilePath != path || f.FileBytes != len(data) || f.FileKey != fmt.Sprintf("%x", sha256.Sum256(data)) || f.EditorKey != cmdkernel.Key(themeShown(a)) || r.Tasks[0].Binding != nil || r.Tasks[0].ExecutionID != r.RequestID {
		t.Fatal("missing actual owned read fact", r)
	}
	stored := storedReceipts(t, a, r.ActionID)
	if stored.History == nil || len(stored.History.Executions) != 1 || stored.History.Executions[0].Route != "dedicated" {
		t.Fatal(stored)
	}
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	snapshot, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var w workspaceState
	if err := json.Unmarshal(snapshot, &w); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &w.Panels}}
	b.restorePanels()
	if cmdkernel.Key(themeShown(b)) != cmdkernel.Key(themeShown(a)) || b.chooseJob.Busy || b.exports.Slot().Busy || b.commands.Count() != 0 || settingsForm(b).Font != "unsubmitted" {
		t.Fatal("restore executed import or lost draft")
	}
}

func TestThemeImportFailuresAndDialogCancelLeaveOriginalState(t *testing.T) {
	for _, scenario := range []string{"invalid", "oversize", "directory", "fifo", "missing", "dialog-error", "dialog-cancel"} {
		t.Run(scenario, func(t *testing.T) {
			a, q, path, _ := themeFileFixture(t)
			themeRun(t, a, "theme.editor", cmdexec.Empty{})
			themeRun(t, a, "theme.draft", themeExample{Fields: []cmdexec.FormField{{Name: "hex", Value: "#12"}}})
			before, prefs := cmdkernel.Key(themeShown(a)), cmdkernel.Key(a.prefs)
			want := "failed"
			switch scenario {
			case "invalid":
				os.WriteFile(path, []byte(`{"bad":true}`), 0600)
			case "oversize":
				os.WriteFile(path, bytes.Repeat([]byte("x"), 65537), 0600)
			case "directory":
				path = filepath.Dir(path)
			case "fifo":
				path = filepath.Join(filepath.Dir(path), "pipe")
				if err := syscall.Mkfifo(path, 0600); err != nil {
					t.Fatal(err)
				}
			case "missing":
				path += "-missing"
			case "dialog-error":
				path = ""
				a.themeOpen = func(mygo.OpenDialogOptions) ([]string, error) { return nil, errors.New("owned picker failed") }
			case "dialog-cancel":
				path = ""
				want = "canceled"
				a.themeOpen = func(mygo.OpenDialogOptions) ([]string, error) { return nil, nil }
			}
			r := waitExport(t, a, q, a.ExecuteUICommand(a.pageExportRequest("theme.import", themeExample{Path: path})))
			taskStatus := "error"
			if want == "canceled" {
				taskStatus = "canceled"
			}
			if r.Status != want || len(r.Receipts) != 0 || cmdkernel.Key(themeShown(a)) != before || cmdkernel.Key(a.prefs) != prefs || r.Tasks[0].Status != taskStatus {
				t.Fatal("failed import replaced original", r)
			}
			found := false
			for _, record := range a.actions.Snapshot() {
				if record.ID == r.ActionID {
					found = true
					if record.Status != want || want == "canceled" && record.AfterApplied {
						t.Fatal("actual cancellation misreported", record.Status, record.AfterApplied)
					}
				}
			}
			if !found {
				t.Fatal("missing operation outcome")
			}
		})
	}
}

func TestThemeImportLateResultsCannotReplaceNewDraftOrRun(t *testing.T) {
	for _, scenario := range []string{"cancel-reopen", "task-cancel", "settings", "new-run", "exit"} {
		t.Run(scenario, func(t *testing.T) {
			a, q, path, _ := themeFileFixture(t)
			themeRun(t, a, "theme.editor", cmdexec.Empty{})
			entered, release := make(chan struct{}), make(chan struct{})
			a.themeOpen = func(mygo.OpenDialogOptions) ([]string, error) { close(entered); <-release; return []string{path}, nil }
			r := a.ExecuteUICommand(a.pageExportRequest("theme.import", cmdexec.Empty{}))
			<-entered
			switch scenario {
			case "cancel-reopen":
				themeRun(t, a, "theme.cancel", cmdexec.Empty{})
				themeRun(t, a, "theme.editor", themeExample{Target: "gitweb"})
			case "task-cancel":
				a.cancelTaskFromUI(a.jobCancelRequest(&a.chooseJob))
			case "settings":
				editForm(a, func(f *preferences.Form) { f.Font = "replacement" })
			case "new-run":
				a.commands.run = "other-run"
			case "exit":
				a.cancelUICommands()
				a.chooseJob.Stop()
				a.closing = true
			}
			before := cmdkernel.Key(themeShown(a))
			close(release)
			fileSelectionApply(t, q)
			r, _ = a.UICommandResult(r.RequestID)
			if r.Status != "canceled" || len(r.Receipts) != 0 || cmdkernel.Key(themeShown(a)) != before {
				t.Fatal("late import changed replacement state", r)
			}
		})
	}
}

func TestThemeExportFrozenLocalFileAndActualFact(t *testing.T) {
	a, q, _, _ := themeFileFixture(t)
	themeRun(t, a, "theme.editor", themeExample{Target: "gitweb"})
	original := themeedit.Clone(themeShown(a).Draft)
	path := filepath.Join(t.TempDir(), "export.json")
	entered, release := make(chan struct{}), make(chan struct{})
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { close(entered); <-release; return path, nil }
	r := a.ExecuteUICommand(a.pageExportRequest("theme.export", cmdexec.Empty{}))
	if r.Status != "accepted" || len(r.Receipts) != 0 || a.exports.Slot().Binding != nil {
		t.Fatal(r)
	}
	<-entered
	themeRun(t, a, "theme.edit", themeExample{Name: "new draft", Role: "ui.Text", Color: "#102030"})
	themeRun(t, a, "theme.cancel", cmdexec.Empty{})
	a.sessions = workspacenav.Tabs[*session]{}
	close(release)
	r = waitExport(t, a, q, r)
	data, err := os.ReadFile(path)
	var got themeedit.Definition
	decodeErr := json.Unmarshal(data, &got)
	facts := presentationFacts(r, "file.exported")
	if err != nil || decodeErr != nil || r.Status != "completed" || cmdkernel.Key(got) != cmdkernel.Key(original) || len(facts) != 1 || a.themes.State.Open() || len(a.prefs.CustomThemes) != 0 {
		t.Fatal("export retargeted draft", r, err)
	}
	f := feature.ExportFact.In(facts[0].After)
	if f.Kind != "theme" || f.Source.PageID != "" || f.Destination != path || f.Bytes != int64(len(data)) || f.Key != fmt.Sprintf("%x", sha256.Sum256(data)) || a.exports.State.Path() != path || r.Tasks[0].Binding != nil {
		t.Fatal("wrong export fact", r)
	}
	assertNoExportTemps(t, path)
}

func TestThemeExportSavedDefinitionAndConfirmedDialogOutcomes(t *testing.T) {
	for _, scenario := range []string{"saved", "confirmed-replace", "dialog-cancel", "dialog-error"} {
		t.Run(scenario, func(t *testing.T) {
			a, q, _, _ := themeFileFixture(t)
			themeRun(t, a, "theme.editor", themeExample{Target: "gitweb"})
			themeRun(t, a, "theme.save", cmdexec.Empty{})
			id := a.prefs.Theme
			args := themeExample{Target: id}
			path := filepath.Join(t.TempDir(), "theme.json")
			if scenario == "saved" {
				args.Path = path
			}
			if scenario == "confirmed-replace" {
				os.WriteFile(path, []byte("confirmed previous contents"), 0600)
			}
			a.exportSave = func(mygo.SaveDialogOptions) (string, error) {
				if scenario == "dialog-cancel" {
					return "", nil
				}
				if scenario == "dialog-error" {
					return "", errors.New("owned save dialog error")
				}
				return path, nil
			}
			before := cmdkernel.Key(a.prefs)
			r := waitExport(t, a, q, a.ExecuteUICommand(a.pageExportRequest("theme.export", args)))
			if cmdkernel.Key(a.prefs) != before || a.themes.State.Open() {
				t.Fatal("export applied editor or preferences", r)
			}
			if scenario == "dialog-cancel" || scenario == "dialog-error" {
				want := "failed"
				if scenario == "dialog-cancel" {
					want = "canceled"
				}
				if r.Status != want || len(r.Receipts) != 0 {
					t.Fatal(r)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("failed export created destination", err)
				}
			} else {
				data, err := os.ReadFile(path)
				var got themeedit.Definition
				if err != nil || json.Unmarshal(data, &got) != nil || got.ID != id || r.Status != "completed" || len(presentationFacts(r, "file.exported")) != 1 {
					t.Fatal(r, err)
				}
			}
			assertNoExportTemps(t, path)
		})
	}
}

func TestThemeExportExplicitPathNoClobberFailureAndCancel(t *testing.T) {
	for _, scenario := range []string{"exists", "raced", "cancel", "failure"} {
		t.Run(scenario, func(t *testing.T) {
			a, q, _, _ := themeFileFixture(t)
			themeRun(t, a, "theme.editor", cmdexec.Empty{})
			path := filepath.Join(t.TempDir(), "out.json")
			if scenario == "exists" {
				os.WriteFile(path, []byte("owned"), 0600)
			}
			if scenario == "failure" {
				path = filepath.Join(path, "no-parent.json")
			}
			before := cmdkernel.Key(themeShown(a))
			r := a.ExecuteUICommand(a.pageExportRequest("theme.export", themeExample{Path: path}))
			if scenario == "exists" {
				if r.Status != "rejected" || len(r.Receipts) != 0 {
					t.Fatal(r)
				}
				return
			}
			callback := <-q
			if scenario == "raced" {
				os.WriteFile(path, []byte("new destination"), 0600)
			}
			if scenario == "cancel" {
				a.cancelTaskFromUI(a.jobCancelRequest(a.exports.Slot()))
			}
			callback()
			r, _ = a.UICommandResult(r.RequestID)
			want := "failed"
			if scenario == "cancel" {
				want = "canceled"
			}
			if r.Status != want || len(r.Receipts) != 0 || a.exports.State.Path() != "" || cmdkernel.Key(themeShown(a)) != before {
				t.Fatal(r)
			}
			if scenario == "raced" {
				data, _ := os.ReadFile(path)
				if string(data) != "new destination" {
					t.Fatal("overwrote raced file")
				}
			}
			if scenario == "cancel" {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("canceled file installed", err)
				}
			}
			assertNoExportTemps(t, path)
		})
	}
}

func TestThemeFilePaletteDismissalUsesActualOriginalExecution(t *testing.T) {
	for _, scenario := range []string{"success", "recording-disabled", "failure", "canceled", "replacement", "selection", "selection-aba"} {
		t.Run(scenario, func(t *testing.T) {
			a, q, path, _ := themeFileFixture(t)
			themeRun(t, a, "navigation.open", cmdexec.Empty{})
			if scenario == "recording-disabled" {
				a.actions.Clear()
				a.actions.SetEnabled(false)
				a.prefs.OperationsDisabled = true
			}
			if scenario == "failure" {
				os.WriteFile(path, []byte(`bad`), 0600)
			}
			req := exportRequest("theme.import", themeExample{Path: path})
			req.Source = "palette"
			r := a.ExecuteUICommand(req)
			if !a.navigator.Open() || len(r.Receipts) != 0 {
				t.Fatal("palette closed before actual result", r)
			}
			if scenario == "replacement" {
				query := "replacement"
				themeRun(t, a, "navigation.input", navigatorInput{Query: &query})
			}
			if scenario == "selection" || scenario == "selection-aba" {
				original := a.navigator.SelectedID()
				themeRun(t, a, "navigation.select", navigatorInput{Direction: "next"})
				if a.navigator.SelectedID() == original {
					t.Fatal("fixture has no second candidate")
				}
				if scenario == "selection-aba" {
					themeRun(t, a, "navigation.select", navigatorInput{Target: original})
				}
			}
			if scenario == "canceled" {
				a.chooseJob.Stop()
			}
			fileSelectionApply(t, q)
			r, _ = a.UICommandResult(r.RequestID)
			closed := presentationFacts(r, "panel.closed")
			if scenario == "success" || scenario == "recording-disabled" {
				if r.Status != "completed" || a.navigator.Open() || len(closed) != 1 || feature.PanelFact.In(closed[0].After).Panel != "navigator" {
					t.Fatal(r)
				}
				if scenario == "recording-disabled" && len(a.actions.Snapshot()) != 0 {
					t.Fatal("disabled recorder retained action")
				}
				for _, receipt := range r.Receipts {
					if receipt.ExecutionID != r.RequestID {
						t.Fatal("unrelated close root")
					}
				}
			} else if !a.navigator.Open() || len(closed) != 0 {
				t.Fatal("closed failed or replacement palette", r)
			}
		})
	}
}
