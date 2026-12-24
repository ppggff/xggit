package app

import "xggit/internal/stdwidgets"

import (
	"bytes"
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
)

func projectedFilePicker(a *App) filePickerFrame {
	var frame filePickerFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.filePickerProjection(c) }, 900, 650)
	return frame
}
func TestFilePickerRejectsOldReportsAndNativeOpenAcrossTargetReplacement(t *testing.T) {
	for _, change := range []string{"same-id-page", "epoch", "config", "snapshot", "reopen"} {
		t.Run(change, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
			readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
			frame := projectedFilePicker(a)
			tt := ui.NewTester(a.versionFilesView, 900, 650)
			bounds, ok := tt.Find("打开")
			if !ok {
				t.Fatal("open missing")
			}
			tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			switch change {
			case "same-id-page":
				replacement := *p
				replacement.commandInstance++
				a.current().pages.Replace(0, &replacement)
			case "epoch":
				a.current().commandEpoch++
			case "config":
				a.prefs.GitExecutable = "/new-config-must-not-run"
			case "snapshot":
				a.versionFiles.Snapshot += "-replacement"
				a.versionFiles.epoch++
			case "reopen":
				auxiliaryRun(t, a, "navigation.files.close", cmdexec.Args{})
				auxiliaryRun(t, a, "navigation.files.open", cmdexec.Args{})
			}
			roots, pages, selected := len(a.commands.order), a.current().pages.Len(), a.versionFiles.Selected
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			settleKeyboard(tt)
			report := navigationui.Report{Scene: frame.scene, Reading: frame.model.Values().FilePicker.Reading, Actions: []navigationui.Action{{Kind: navigationview.Activate, Scene: frame.scene, Token: frame.token, Source: "button"}}}
			err := a.consumeFilePickerReport(frame, report)
			if err == nil || len(a.commands.order) != roots || a.current().pages.Len() != pages || a.versionFiles.Selected != selected {
				t.Fatal("old picker event adopted replacement target", err)
			}
		})
	}
}
func TestFilePickerUnloadedRestoreRetainsPendingViewportWithoutReplay(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	saved := a.snapshotVersionFiles()
	saved.Position = stdwidgets.ListPosition{Row: 49, Offset: 12}
	a.restoreVersionFiles(saved)
	roots, generation := len(a.commands.order), a.current().versionFilesJob.Seq
	tt := ui.NewTester(a.versionFilesView, 900, 650)
	tt.Frame()
	tt.Frame()
	if got := a.snapshotVersionFiles(); got.Position != saved.Position || got.Selected != saved.Selected || a.versionFiles.focusQuery || a.versionFiles.focusRevision || a.current().versionFilesJob.Seq != generation || len(a.commands.order) != roots {
		t.Fatal("empty restored list overwrote pending position or replayed input", got.Position)
	}
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	if a.versionFiles.position != saved.Position || a.versionFiles.restoreList {
		t.Fatal("exact restored tree/path did not install saved position")
	}
}
func TestFilePickerSameReportDraftPrefixLoadsActualRevisionAndEmptyDraft(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	frame := projectedFilePicker(a)
	report := navigationui.Report{Scene: frame.scene, Reading: frame.model.Values().FilePicker.Reading, Actions: []navigationui.Action{
		{Kind: navigationview.Input, Name: "revision", Value: "HEAD~1", Scene: frame.scene, Token: frame.token, Source: "button"},
		{Kind: navigationview.Load, Scene: frame.scene, Token: frame.token, Source: "button"},
	}}
	roots := len(a.commands.order)
	if err := a.consumeFilePickerReport(frame, report); err != nil {
		t.Fatal(err)
	}
	pending := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	done := wait(pending)
	if done.Status != "completed" || len(a.commands.order) != roots+2 || a.versionFiles.RevisionDraft != "HEAD~1" || !a.versionFiles.Loaded {
		t.Fatal("draft prefix failed actual fixed tree load", done.Status)
	}
	frame = projectedFilePicker(a)
	report = navigationui.Report{Scene: frame.scene, Reading: frame.model.Values().FilePicker.Reading, Actions: []navigationui.Action{{Kind: navigationview.Input, Name: "revision", Value: "", Scene: frame.scene, Token: frame.token, Source: "button"}}}
	if err := a.consumeFilePickerReport(frame, report); err != nil || a.versionFiles.RevisionDraft != "" {
		t.Fatal("empty draft omitted from command arguments", err)
	}
}

func TestFilePickerSameReportEmptyMatchQueryPrefixCanActivateNewMatch(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	auxiliaryRun(t, a, "navigation.files.filter", cmdexec.Args{Query: cmdexec.Text("no-such-path")})
	frame := projectedFilePicker(a)
	if frame.model.Values().FilePicker.Selected >= 0 {
		t.Fatal("fixture not empty")
	}
	report := navigationui.Report{Scene: frame.scene, Reading: frame.model.Values().FilePicker.Reading, Actions: []navigationui.Action{{Kind: navigationview.Input, Name: "query", Value: "other", Scene: frame.scene, Token: frame.token, Source: "button"}, {Kind: navigationview.Activate, Scene: frame.scene, Token: frame.token, Source: "shortcut"}}}
	if err := a.consumeFilePickerReport(frame, report); err != nil {
		t.Fatal(err)
	}
	done := wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
	if done.CommandID != "navigation.files.activate" || done.Status != "completed" || a.current().current().query.Path != "other.txt" || a.versionFiles.Open {
		t.Fatal("query prefix lost actual new match activation", done.Status)
	}
}

func TestFilePickerSaveFailureRetainsAcceptedUIAndOldDurableSnapshot(t *testing.T) {
	a, _, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workspacePath(), "session.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.versionFilesView, 900, 650)
	tt.Type("other")
	if a.versionFiles.Query != "other" || a.versionFiles.Selected != "other.txt" {
		t.Fatal("actual UI draft not accepted")
	}
	if err = os.Chmod(workspacePath(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
	if err = a.checkpoint(true); err == nil {
		t.Fatal("real workspace save unexpectedly succeeded")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) || a.versionFiles.Query != "other" {
		t.Fatal("save failure lost accepted state or prior snapshot", err)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	if err = a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	after, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(after, &saved); err != nil {
		t.Fatal(err)
	}
	roots := len(a.commands.order)
	a.restoreVersionFiles(saved.Panels.VersionFiles)
	if a.versionFiles.Query != "other" || a.versionFiles.Selected != "other.txt" || a.versionFiles.Loaded || a.current().versionFilesJob.Busy || len(a.commands.order) != roots {
		t.Fatal("durable retry/restart snapshot replayed execution or lost accepted state")
	}
}
