package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"xggit/internal/diagnostic"
	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

// The source/candidate transport is an explicit test service; bundle signing,
// Prepare, copying, verification, journal and rollback use the real domain IO.
// This does not exercise MyGo's feed/download or native application UI.
type updateInstallFixtureCandidate struct {
	info    updateexec.Summary
	install func(context.Context, string, func(int64, int64)) error
}

func (c *updateInstallFixtureCandidate) Summary() updateexec.Summary { return c.info }
func (c *updateInstallFixtureCandidate) Install(ctx context.Context, target string, progress func(int64, int64)) error {
	return c.install(ctx, target, progress)
}

func writeSignedUpdateFixture(t *testing.T, path, version string) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("real signed application fixture requires macOS")
	}
	if err := os.MkdirAll(filepath.Join(path, "Contents/MacOS"), 0700); err != nil {
		t.Fatal(err)
	}
	bytes, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "Contents/MacOS/xggit"), bytes, 0755); err != nil {
		t.Fatal(err)
	}
	metadata := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd"><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>test.xggit.update-owned</string><key>CFBundleExecutable</key><string>xggit</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleVersion</key><string>1</string><key>CFBundleShortVersionString</key><string>%s</string><key>XGGitVersion</key><string>%s</string><key>XGGitTarget</key><string>darwin-%s</string></dict></plist>`, version, version, runtime.GOARCH)
	if err := os.WriteFile(filepath.Join(path, "Contents/Info.plist"), []byte(metadata), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", path).CombinedOutput(); err != nil {
		t.Fatalf("sign own fixture: %v: %s", err, out)
	}
}

func managedUpdateCommandFixture(t *testing.T) (*App, *selfupdate.Manager, chan func(), *updateInstallFixtureCandidate) {
	t.Helper()
	a, _, q, checker := updateCommandFixture(t)
	// The check-only fixture's empty target is not an installable bundle. Close
	// that exact owner, then admit this separate owned signed application.
	a.updates.manager.Close()
	root := t.TempDir()
	target, candidate := filepath.Join(root, "owned.app"), filepath.Join(root, "candidate.app")
	writeSignedUpdateFixture(t, target, "1.0.0")
	writeSignedUpdateFixture(t, candidate, "1.1.0")
	m, err := selfupdate.Open(target, filepath.Dir(prefPath()), "test.xggit.update-owned", "1.0.0", "darwin-"+runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	a.updates.manager = m
	checker.target = m.Metadata().Target
	offered := &updateInstallFixtureCandidate{info: updateexec.Summary{Version: "1.1.0"}}
	staged, aside := filepath.Join(root, "staged.app"), filepath.Join(root, "aside.app")
	offered.install = func(ctx context.Context, target string, progress func(int64, int64)) error {
		progress(32, 64)
		if err := selfupdate.CopyBundle(ctx, candidate, staged); err != nil {
			return err
		}
		if err := os.Rename(target, aside); err != nil {
			return err
		}
		if err := os.Rename(staged, target); err != nil {
			return err
		}
		progress(64, 64)
		return nil
	}
	checker.check = func(context.Context) (updateexec.Candidate, error) { return offered, nil }
	a.loadWorkspace()
	if a.resume == nil || a.resume.store == nil || a.resume.blocked {
		t.Fatal("owned workspace did not open")
	}
	originalStore := a.resume.store
	t.Cleanup(func() { originalStore.Close() })
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	if r := mustUICommandResult(t, a, r.RequestID); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	return a, m, q, offered
}

func TestUpdateInstallManagedFixtureHasRealSignedOwnedTarget(t *testing.T) {
	a, m, _, _ := managedUpdateCommandFixture(t)
	if err := selfupdate.VerifyBundle(t.Context(), m.Metadata().Target, m.Metadata().Identity, "1.0.0", m.Metadata().Architecture); err != nil {
		t.Fatal(err)
	}
	if a.updates.candidate == nil || a.updates.candidate.capability == nil || a.updates.candidate.version != a.updates.offerVersion {
		t.Fatal("public check did not retain original offer")
	}
}

func TestUpdateInstallPublishesRealOwnedBundleAndIndependentProgress(t *testing.T) {
	a, m, q, candidate := managedUpdateCommandFixture(t)
	original := candidate.install
	var lateProgress func(int64, int64)
	candidate.install = func(ctx context.Context, target string, progress func(int64, int64)) error {
		lateProgress = progress
		return original(ctx, target, progress)
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
	if r.Status != "accepted" || a.updates.job.binding != nil || !a.updates.installing {
		t.Fatal(r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	data, ok := got.Data.(commandKernelInstallation)
	actual, err := m.Load()
	if got.Status != "completed" || !ok || !data.Installed || !data.Prepared || !data.Started || !data.CandidateVerified || !data.TerminalSaved || data.Version != "1.1.0" || data.Target != m.Metadata().Target || data.TransactionID != actual.ID || err != nil || actual.Phase != "installed" || len(presentationFacts(got, "update.transaction.settled")) != 1 {
		t.Fatal("missing actual installation", got.Status, got.Error, got.Data, actual, err)
	}
	if err := selfupdate.VerifyBundle(t.Context(), m.Metadata().Target, m.Metadata().Identity, "1.1.0", m.Metadata().Architecture); err != nil {
		t.Fatal(err)
	}
	if a.updates.currentInstall != nil || a.updates.installationProgress != nil || a.commands.executions[r.RequestID].auxiliary.updateInstall != nil || a.updates.candidate != nil || a.updates.installing {
		t.Fatal("terminal retained installation authority")
	}
	before := a.updateUIState()
	lateProgress(900, 900)
	after := a.updateUIState()
	if before.Downloaded != 64 || after.Downloaded != 64 || after.Total != 64 {
		t.Fatal("late progress rewrote completed run", before, after)
	}
	facts := presentationFacts(got, "update.transaction.settled")
	facts[0].After.Installation.Version = "mutated"
	if presentationFacts(mustUICommandResult(t, a, r.RequestID), "update.transaction.settled")[0].After.Installation.Version != "1.1.0" {
		t.Fatal("installation receipt leaked shared state")
	}
}

func TestUpdateInstallCancellationSettlesActualBeforeAndAfterReplacement(t *testing.T) {
	for _, replaced := range []bool{false, true} {
		t.Run(fmt.Sprint(replaced), func(t *testing.T) {
			a, m, q, candidate := managedUpdateCommandFixture(t)
			store, prior := diagnostic.New(), diagnostic.Default
			diagnostic.Default = store
			t.Cleanup(func() { diagnostic.Default = prior; store.Close(context.Background()) })
			original := candidate.install
			entered, acknowledged, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var releaseOnce sync.Once
			t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
			candidate.install = func(ctx context.Context, target string, progress func(int64, int64)) error {
				if replaced {
					if err := original(ctx, target, func(int64, int64) {}); err != nil {
						return err
					}
				}
				progress(1, 10)
				close(entered)
				<-ctx.Done()
				close(acknowledged)
				<-release
				return ctx.Err()
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("installer did not start")
			}
			c := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`))
			if c.Status != "completed" || !a.updates.job.busy || !a.updates.installing {
				t.Fatal("cancel released unsettled transaction", c, a.updates.job.busy)
			}
			select {
			case <-acknowledged:
			case <-time.After(5 * time.Second):
				t.Fatal("original download not canceled")
			}
			if got := mustUICommandResult(t, a, r.RequestID); got.Status != "accepted" {
				t.Fatal("root settled before rollback", got.Status, got.Error)
			}
			releaseOnce.Do(func() { close(release) })
			awaitDiagnosticOwner(t, q)()
			got := mustUICommandResult(t, a, r.RequestID)
			data, ok := got.Data.(commandKernelInstallation)
			tx, err := m.Load()
			if got.Status != "canceled" || !ok || data.Installed || !data.Prepared || !data.Started || !data.TerminalSaved || data.Phase != "failed" || data.Restored != replaced || data.PreviousVerified == replaced || err != nil || tx.Phase != "failed" || tx.ID != data.TransactionID || a.updates.job.busy || a.updates.installing || a.updates.job.completed || a.updates.job.result != "canceled" {
				t.Fatal("cancellation did not describe actual rollback", got.Status, got.Error, got.Data, tx, err)
			}
			if err := selfupdate.VerifyBundle(t.Context(), m.Metadata().Target, m.Metadata().Identity, "1.0.0", m.Metadata().Architecture); err != nil {
				t.Fatal(err)
			}
			entries := store.Snapshot()
			if len(entries) != 1 || entries[0].Result != "canceled" {
				t.Fatal("actual cancellation span became success", entries)
			}
		})
	}
}

func TestUpdateInstallFailurePreservesActualRestorationAndJournalFacts(t *testing.T) {
	for _, mode := range []string{"download", "restore", "journal"} {
		t.Run(mode, func(t *testing.T) {
			a, m, q, candidate := managedUpdateCommandFixture(t)
			original := candidate.install
			candidate.install = func(ctx context.Context, target string, progress func(int64, int64)) error {
				if mode == "download" {
					return errors.New("owned download failed")
				}
				if err := original(ctx, target, progress); err != nil {
					return err
				}
				if mode == "restore" {
					tx, err := m.Load()
					if err != nil {
						return err
					}
					if err := os.WriteFile(filepath.Join(m.Backup(tx), "Contents/MacOS/xggit"), []byte("owned damaged backup"), 0755); err != nil {
						return err
					}
					return context.Canceled
				}
				journal := filepath.Join(m.Metadata().StateDir, "updates/transaction.json")
				if err := os.Rename(journal, journal+".retained"); err != nil {
					return err
				}
				return os.Mkdir(journal, 0700)
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			awaitDiagnosticOwner(t, q)()
			got := mustUICommandResult(t, a, r.RequestID)
			data, ok := got.Data.(commandKernelInstallation)
			if got.Status != "failed" || got.Error == nil || got.Error.Code != "update_install_failed" || !ok || !data.Prepared || !data.Started || data.Installed || a.updates.job.completed || a.updates.installing || a.updates.job.busy {
				t.Fatal("installation failure became success/cancellation", mode, got.Status, got.Error, got.Data)
			}
			actualVersion := "1.0.0"
			switch mode {
			case "download":
				if !data.PreviousVerified || data.Restored || !data.TerminalSaved || data.Phase != "failed" {
					t.Fatal(data)
				}
			case "restore":
				actualVersion = "1.1.0"
				if data.PreviousVerified || data.Restored || !data.TerminalSaved || data.Phase != "recovery-failed" || a.updates.transaction.Phase != "recovery-failed" {
					t.Fatal("rollback failure hidden", data, a.updates.transaction)
				}
			case "journal":
				if !data.CandidateVerified || !data.Restored || data.TerminalSaved || data.LastSavedPhase != "installing" || data.Phase != "failed" || len(presentationFacts(got, "update.transaction.unsaved")) != 1 || a.updates.transaction.Phase != "installing" {
					t.Fatal("failed journal became durable terminal", data, a.updates.transaction)
				}
			}
			if err := selfupdate.VerifyBundle(t.Context(), m.Metadata().Target, m.Metadata().Identity, actualVersion, m.Metadata().Architecture); err != nil {
				t.Fatal(err)
			}
			if mode != "journal" {
				tx, err := m.Load()
				if err != nil || tx.ID != data.TransactionID || tx.Phase != data.Phase {
					t.Fatal(tx, err, data)
				}
			}
		})
	}
}

func TestUpdateInstallLateResultCannotPublishIntoReplacement(t *testing.T) {
	for _, mode := range []string{"manager", "transaction", "offer", "progress", "workspace", "generation", "closing"} {
		t.Run(mode, func(t *testing.T) {
			a, m, q, _ := managedUpdateCommandFixture(t)
			r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			late := awaitDiagnosticOwner(t, q)
			sentinel := selfupdate.Transaction{ID: "replacement", Phase: "healthy", Version: "8.0.0"}
			replacement := &updateOffer{Summary: updateexec.Summary{Version: "8.1.0"}, version: 9}
			progress := &updateDownloadProgress{}
			progress.downloaded.Store(3)
			progress.total.Store(10)
			switch mode {
			case "manager":
				a.updates.manager = &selfupdate.Manager{}
				a.updates.transaction = sentinel
				a.updates.candidate = replacement
			case "transaction":
				a.updates.transaction = sentinel
			case "offer":
				a.updates.candidate = replacement
				a.updates.offerVersion = 9
			case "progress":
				a.updates.installationProgress = progress
			case "workspace":
				a.resume = &workspaceRuntime{store: a.resume.store}
			case "generation":
				a.updates.job.stop()
			case "closing":
				a.closing = true
				a.cancelUICommands()
				a.updates.job.stop()
				m.Close()
			}
			late()
			got := mustUICommandResult(t, a, r.RequestID)
			if got.Status != "canceled" || len(presentationFacts(got, "update.transaction.settled")) != 0 {
				t.Fatal("late install entered replacement", mode, got.Status, got.Error)
			}
			if (mode == "manager" || mode == "transaction") && a.updates.transaction != sentinel {
				t.Fatal("late journal replaced current transaction")
			}
			if (mode == "manager" || mode == "offer") && a.updates.candidate != replacement {
				t.Fatal("late installation consumed replacement offer")
			}
			if mode == "progress" && (a.updates.installationProgress != progress || a.updateUIState().Downloaded != 3) {
				t.Fatal("late cleanup consumed new progress")
			}
		})
	}
}

func TestUpdateInstallRejectsOldProjectionAndMissingContracts(t *testing.T) {
	a, _, _, _ := managedUpdateCommandFixture(t)
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{"projectionToken":"old"}`)); got.Status != "rejected" || a.updates.job.busy {
		t.Fatal("old projection started installation", got)
	}
	a.updates.candidate.capability = nil
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`)); got.Status != "rejected" || a.updates.job.busy {
		t.Fatal("missing candidate capability started installation", got)
	}
	if err := a.applyAuxiliary(&uiCommandExecution{result: UICommandResult{CommandID: "updates.install"}}); err == nil {
		t.Fatal("missing formal installation contract accepted")
	}

	d, ok := findCommand("updates.install")
	if !ok || commandNeedsForm(d) {
		t.Fatal("optional projection forced installation form")
	}
}

func TestUpdateInstallActualSuccessWinsLateDownloadCancellation(t *testing.T) {
	a, m, q, candidate := managedUpdateCommandFixture(t)
	store, prior := diagnostic.New(), diagnostic.Default
	diagnostic.Default = store
	t.Cleanup(func() { diagnostic.Default = prior; store.Close(context.Background()) })
	original := candidate.install
	replaced, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	candidate.install = func(ctx context.Context, target string, progress func(int64, int64)) error {
		if err := original(ctx, target, func(done, total int64) {
			if done < total {
				progress(done, total)
			}
		}); err != nil {
			return err
		}
		close(replaced)
		<-release
		// The backend has actually replaced the application. Its success remains
		// authoritative if a cancellation requested near that boundary arrives late.
		return nil
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	select {
	case <-replaced:
	case <-time.After(5 * time.Second):
		t.Fatal("replacement did not complete")
	}
	c := a.ExecuteUICommand(a.pageCommandRequest("updates.cancel", `{}`))
	if c.Status != "completed" || !a.updates.job.busy {
		t.Fatal(c)
	}
	releaseOnce.Do(func() { close(release) })
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	data, ok := got.Data.(commandKernelInstallation)
	actual, err := m.Load()
	if got.Status != "completed" || !ok || !data.Installed || !data.TerminalSaved || err != nil || actual.Phase != "installed" || !a.updates.job.completed || a.updates.job.result != "ok" {
		t.Fatal("late cancellation relabeled installed application", got.Status, got.Error, got.Data, actual, err)
	}
	if err := selfupdate.VerifyBundle(t.Context(), m.Metadata().Target, m.Metadata().Identity, "1.1.0", m.Metadata().Architecture); err != nil {
		t.Fatal(err)
	}
	entries := store.Snapshot()
	if len(entries) != 1 || entries[0].Result != "ok" {
		t.Fatal("late cancellation relabeled successful work span", entries)
	}
}

func TestUpdateInstallSnapshotRestoresPanelAndDraftWithoutRuntimeOrReplay(t *testing.T) {
	a, m, q, _ := managedUpdateCommandFixture(t)
	a.updates.open = true
	a.settingsDraft.GitExecutable = "owned unapplied input"
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	if got := mustUICommandResult(t, a, r.RequestID); got.Status != "completed" {
		t.Fatal(got.Status, got.Error)
	}
	bytes, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(bytes, &saved); err != nil {
		t.Fatal(err)
	}
	tx, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	checker := a.updates.backend.checker.(*updateCheckFixtureClient)
	original := checker.check
	var checks atomic.Int64
	checker.check = func(ctx context.Context) (updateexec.Candidate, error) { checks.Add(1); return original(ctx) }
	t.Cleanup(func() { checker.check = original })
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{inputs: saved.Inputs}, uiPost: func(func()) {}}
	// An executable check service is intentionally present: absence of replay
	// cannot be explained by an unavailable backend. This isolates panel snapshot
	// installation; complete native startup/health remains separate acceptance.
	b.updates.manager = m
	b.updates.backend = a.updates.backend
	t.Cleanup(func() { b.updates.job.stop(); b.cancelUICommands() })
	for i := 0; i < 2; i++ {
		b.resume.panels = &saved.Panels
		b.restorePanels()
		b.UIState()
		if !b.updates.open || b.updates.job.busy || b.updates.installing || b.updates.candidate != nil || b.updates.currentInstall != nil || b.updates.installationProgress != nil || b.settingsDraft.GitExecutable != "owned unapplied input" || len(b.commands.executions) != 0 || checks.Load() != 0 {
			t.Fatal("snapshot replayed update or applied draft", i, b.updateUIState(), checks.Load())
		}
	}
	after, err := m.Load()
	if err != nil || after != tx || b.prefs.GitExecutable != a.prefs.GitExecutable {
		t.Fatal("snapshot changed actual transaction/applied settings", after, err)
	}
}
