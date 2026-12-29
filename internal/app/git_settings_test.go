package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
	"xggit/internal/previewexec"
)

func gitSettingQueue(t *testing.T, a *App) (chan func(), func(string) cmdexec.Result) {
	t.Helper()
	queue := make(chan func(), 100)
	a.uiPost = func(fn func()) { queue <- fn }
	wait := func(id string) cmdexec.Result {
		deadline := time.After(10 * time.Second)
		for {
			result, ok := a.UICommandResult(id)
			if !ok {
				t.Fatal("missing result")
			}
			if result.Status != "accepted" {
				return result
			}
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("timeout")
			}
		}
	}
	return queue, wait
}
func appGitWrapper(t *testing.T) string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "Git with spaces")
	quote := "'" + strings.ReplaceAll(real, "'", "'\"'\"'") + "'"
	if err = os.WriteFile(file, []byte("#!/bin/sh\nexec "+quote+" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return file
}
func TestGitConfigureValidatesBeforeCommitAndKeepsFailedDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	wrapper := appGitWrapper(t)
	result := a.ExecuteUICommand(a.pageCommandRequest("git.configure", string(cmdexec.EncodeArgs(settingExample{Executable: cmdexec.Text(wrapper)}))))
	if result.Status != "accepted" || a.prefs.GitExecutable != "" {
		t.Fatal(result)
	}
	if done := wait(result.RequestID); done.Status != "completed" {
		t.Fatal(done)
	}
	if a.prefs.GitExecutable != wrapper || a.UIState().Git.Active.Path != wrapper || !a.UIState().Git.Verified {
		t.Fatal(a.UIState().Git)
	}
	saved, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.GitExecutable = filepath.Join(t.TempDir(), "missing") })
	editForm(a, func(f *preferences.Form) { f.FontSize = 22 })
	failed := a.ExecuteUICommand(a.pageCommandRequest("settings.apply", "{}"))
	if got := wait(failed.RequestID); got.Status != "failed" {
		t.Fatal(got)
	}
	after, _ := os.ReadFile(prefPath())
	if string(saved) != string(after) || a.prefs.GitExecutable != wrapper || a.prefs.FontSize != 13 || !a.settings.State.Open() || settingsForm(a).FontSize != 22 {
		t.Fatal("failed candidate changed preferences")
	}
	editForm(a, func(f *preferences.Form) { f.GitExecutable = "" })
	canceled := a.ExecuteUICommand(a.pageCommandRequest("settings.apply", "{}"))
	showSettings(a, false) // Esc or another panel must not save pending settings.
	if got := wait(canceled.RequestID); got.Status != "canceled" || a.prefs.GitExecutable != wrapper {
		t.Fatal(got)
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.GitExecutable = "" })
	editForm(a, func(f *preferences.Form) { f.FontSize = 22 })
	success := a.ExecuteUICommand(a.pageCommandRequest("settings.apply", "{}"))
	if got := wait(success.RequestID); got.Status != "completed" || a.settings.State.Open() || a.prefs.GitExecutable != "" || a.prefs.FontSize != 22 {
		t.Fatal(got)
	}
	b := &App{}
	b.load()
	if b.prefs.GitExecutable != "" || b.prefs.FontSize != 22 {
		t.Fatal("saved settings not restored")
	}
}
func TestGitConfigurationWriteFailureAndStaleCancellation(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, wait := gitSettingQueue(t, a)
	wrapper := appGitWrapper(t)
	result := a.ExecuteUICommand(a.pageCommandRequest("git.configure", string(cmdexec.EncodeArgs(settingExample{Executable: cmdexec.Text(wrapper)}))))
	fn := <-queue
	// Force atomic replacement to fail after a successful probe.
	if err := os.Mkdir(prefPath(), 0700); err != nil {
		t.Fatal(err)
	}
	fn()
	if done := wait(result.RequestID); done.Status != "failed" || done.Error.Code != "settings_save_failed" || a.prefs.GitExecutable != "" {
		t.Fatal(done)
	}
	record := retainedCommandRecord(t, a, result.ActionID)
	if record.Status != "partial" || !record.AfterApplied || record.Receipts == nil || len(record.Receipts.Items) != 1 || record.Receipts.Items[0].Effects[0].Kind != "git.probed" {
		t.Fatal("save failure lost actual probe in operation record", record.Status)
	}
	os.Remove(prefPath())
	result = a.ExecuteUICommand(a.pageCommandRequest("git.configure", string(cmdexec.EncodeArgs(settingExample{Executable: cmdexec.Text(wrapper)}))))
	fn = <-queue
	gitTask(a).Stop()
	fn()
	if done := wait(result.RequestID); done.Status != "canceled" || a.prefs.GitExecutable != "" {
		t.Fatal(done)
	}
}
func TestGitDraftRestoresWithoutApplyingOrReplayingProbe(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	a.prefs.GitExecutable = "/active/git"
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.GitExecutable = "/unsaved/git" })
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var state workspaceState
	if err = json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &state.Panels}}
	b.restorePanels()
	if !b.settings.State.Open() || b.prefs.GitExecutable != "/active/git" || settingsForm(b).GitExecutable != "/unsaved/git" || gitTask(b).Busy || gitProgram(b).Verified {
		t.Fatal("restore applied a draft or replayed a probe")
	}
	if b.UIState().Drafts.Settings.GitExecutable != "/unsaved/git" || b.UIState().Git.Configured != "/active/git" {
		t.Fatal("state omits draft/configuration distinction")
	}
}
func TestTaskGitExecutorSnapshotSurvivesConfigurationChangeAndChaining(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, _ := gitSettingQueue(t, a)
	a.prefs.GitExecutable = "/old/git"
	var parent, child, other cmdexec.Slot
	seen := make(chan string, 3)
	a.task(&parent, func(ctx context.Context) (func(), error) {
		seen <- gitread.ExecutorFromContext(ctx).Executable
		return func() {
			a.task(&child, func(ctx context.Context) (func(), error) {
				seen <- gitread.ExecutorFromContext(ctx).Executable
				return nil, nil
			})
		}, nil
	})
	a.prefs.GitExecutable = "/new/git"
	(<-queue)()
	(<-queue)()
	a.task(&other, func(ctx context.Context) (func(), error) {
		seen <- gitread.ExecutorFromContext(ctx).Executable
		return nil, nil
	})
	(<-queue)()
	got := []string{<-seen, <-seen, <-seen}
	if strings.Join(got, ",") != "/old/git,/old/git,/new/git" {
		t.Fatal(got)
	}
}

func TestMarkdownResourceUsesCapturedGitExecutor(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-git")
	repo := &gitread.Repo{Path: t.TempDir()}
	lifetime, err := previewexec.New(repo, gitread.NewBinding(gitread.Executor{Executable: missing}), previewexec.Document{Revision: strings.Repeat("a", 40), Path: "README.md", HasSource: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lifetime.Close()
	lifetime.Start()
	_, err = lifetime.Client().LoadImage("image.png")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal("Markdown bypassed configured Git", err)
	}
}
