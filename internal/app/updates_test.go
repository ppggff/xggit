package app

import (
	"context"
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

func TestUpdateInstallSnapshotFailureReportsFailedCommand(t *testing.T) {
	a, m, _, candidate := managedUpdateCommandFixture(t)
	called := false
	candidate.install = func(context.Context, string, func(int64, int64)) error { called = true; return nil }
	if err := os.Mkdir(filepath.Join(workspacePath(), "window.json"), 0700); err != nil {
		t.Fatal(err)
	}
	result := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
	data, ok := result.Data.(commandKernelInstallation)
	tx, err := m.Load()
	if result.Status != "failed" || result.Error == nil || result.Error.Code != "update_snapshot_failed" || !ok || !data.Checkpointed || data.Prepared || called || a.updates.job.busy || a.updates.installing || tx.ID != "" || err != nil {
		t.Fatal(result.Status, result.Error, result.Data, tx, err)
	}
	if a.UIState().Updates.Error == "" || len(presentationFacts(result, "update.checkpoint.saved")) != 1 || len(presentationFacts(result, "update.snapshot.captured")) != 0 {
		t.Fatal("failed snapshot lost real prefix", result)
	}
}

func TestUpdateCommandsCancelWaitsAndStateRestoreDoesNotReplay(t *testing.T) {
	a, q, original, finish := blockingManagedInstall(t)
	a.updates.open = true
	canceled := 0
	originalCancel := a.updates.job.cancel
	a.updates.job.cancel = func() { canceled++; originalCancel() }
	before := a.UIState()
	a.updates.installationProgress.report(2, 10)
	if a.UIState().Token == before.Token {
		t.Fatal("update progress absent from token")
	}
	a.updates.installationProgress.report(10, 10)
	if result := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`)); result.Status != "rejected" || canceled != 0 {
		t.Fatal("verification could be canceled", result)
	}
	a.updates.installationProgress.report(2, 10)
	result := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`))
	if result.Status != "completed" || canceled != 1 || !a.updates.job.busy || !a.UIState().Updates.Installing || !a.UIState().Updates.CancelRequested {
		t.Fatal(result, canceled)
	}
	if result := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`)); result.Status != "rejected" || canceled != 1 {
		t.Fatal("repeated cancel was not blocked", result)
	}
	if result := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`)); result.Status != "rejected" {
		t.Fatal("unsettled install allowed replacement", result)
	}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: defaults(), resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	if !b.updates.open || b.updates.job.busy || b.updates.installing || b.updates.candidate != nil || b.updates.job.cancel != nil || b.updateUIState().CancelRequested || b.updateUIState().CancelToken != "" {
		t.Fatal("restore replayed update")
	}
	if v := b.UIState().Updates; v.Downloaded != 0 || v.Total != 0 {
		t.Fatal("restored download progress", v)
	}
	finish()
	awaitDiagnosticOwner(t, q)()
	if got := mustUICommandResult(t, a, original.RequestID); got.Status != "canceled" {
		t.Fatal(got.Status, got.Error)
	}
}

func TestUpdatePersistentFailureIsVisibleAndBlocksResidualCandidate(t *testing.T) {
	for _, phase := range []string{"preparing", "installing", "installed", "recovering", "recovery-failed"} {
		a := &App{prefs: defaults()}
		a.updates.open = true
		a.updates.manager = &selfupdate.Manager{}
		a.updates.candidate = &updateOffer{Summary: updateexec.Summary{Version: "1.1.0"}}
		a.updates.transaction = selfupdate.Transaction{ID: strings.Repeat("a", 32), Phase: phase, From: "1.0.0", Version: "1.1.0", Error: "fixture disk failure"}
		tt := ui.NewTester(func(c *ui.Context) { a.updatesView(c) }, 800, 800)
		if !tt.HasText("fixture disk failure") {
			t.Fatal("persisted transaction error is hidden", phase)
		}
		if a.updateCommandDisabled("updates.install") == "" {
			t.Fatal("pending recovery permits install", phase)
		}
		if a.UIState().Updates.Phase != phase {
			t.Fatal("missing update transaction state")
		}
	}
}

func TestUnconfiguredUpdatePanelShowsVersionAndCloses(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		a := &App{prefs: defaults()}
		a.prefs.Language = locale
		a.updates.open = true
		tt := ui.NewTester(func(c *ui.Context) { a.updatesView(c) }, 720, 680)
		tt.SetLocale(locale)
		if !tt.HasText(localize(locale, "此构建尚未配置更新源")) {
			t.Fatal("missing disabled reason")
		}
		if a.updateCommandDisabled("updates.check") == "" {
			t.Fatal("unconfigured build can check updates")
		}
		if err := tt.Click(localize(locale, "关闭")); err != nil {
			t.Fatal(err)
		}
		if a.updates.open {
			t.Fatal("modal did not close")
		}
	}
}
func TestDownloadCancelKeepsTaskAliveUntilWorkerAcknowledges(t *testing.T) {
	a, q, original, finish := blockingManagedInstall(t)
	a.updates.open = true
	tt := ui.NewTester(func(c *ui.Context) { a.updatesView(c) }, 720, 680)
	if err := tt.Click("取消下载"); err != nil {
		t.Fatal(err)
	}
	if !a.updateUIState().CancelRequested || !a.updates.job.busy || !a.updateUIState().Installing {
		t.Fatal("cancel hid in-flight installation")
	}
	if got := mustUICommandResult(t, a, original.RequestID); got.Status != "accepted" {
		t.Fatal("button ended task before worker acknowledgment", got.Status)
	}
	finish()
	awaitDiagnosticOwner(t, q)()
	if got := mustUICommandResult(t, a, original.RequestID); got.Status != "canceled" {
		t.Fatal(got.Status, got.Error)
	}
}
