package app

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"xggit/internal/feature/workspace"
	"xggit/internal/operation"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/feature/updates"
	"xggit/internal/preferences"
	"xggit/internal/selfupdate"
	"xggit/internal/sessionstate"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"

	"github.com/egoist/mygo/ui"
)

// The source/candidate transport is an explicit test service; bundle signing,
// Prepare, copying, verification, journal and rollback use the real domain IO.
// This does not exercise MyGo's feed/download or native application UI.
type updateInstallFixtureCandidate struct {
	info         updateexec.Summary
	localInstall func(context.Context, string, func(int64, int64), selfupdate.InstallTransaction) error
	install      func(context.Context, string, func(int64, int64)) error
}

func (c *updateInstallFixtureCandidate) Summary() updateexec.Summary { return c.info }
func (c *updateInstallFixtureCandidate) Install(ctx context.Context, target string, progress func(int64, int64), transact selfupdate.InstallTransaction) error {
	if c.localInstall != nil {
		return c.localInstall(ctx, target, progress, transact)
	}
	return transact(func(ctx context.Context) error { return c.install(ctx, target, progress) })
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
	a.updates.Manager().Close()
	root := t.TempDir()
	target, candidate := filepath.Join(root, "owned.app"), filepath.Join(root, "candidate.app")
	writeSignedUpdateFixture(t, target, "1.0.0")
	writeSignedUpdateFixture(t, candidate, "1.1.0")
	m, err := selfupdate.Open(target, filepath.Dir(prefPath()), "test.xggit.update-owned", "1.0.0", "darwin-"+runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	setUpdateManager(a, m)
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
	// Losing the ability to settle a transaction must stop even its
	// checkpoint and installer start. Never touch a daily bundle.
	denied := withoutCommandEffect(t, a, "updates.install", `{}`, "update.transaction.settled")
	if denied.Status != "failed" || len(denied.Receipts) != 0 || len(denied.Tasks) != 0 || a.updates.Task().Busy || a.updates.State.Installing() {
		t.Fatal("installer started before all required stages were admitted", denied.Status, denied.Error)
	}
	if err := selfupdate.VerifyBundle(t.Context(), m.Metadata().Target, m.Metadata().Identity, "1.0.0", m.Metadata().Architecture); err != nil {
		t.Fatal(err)
	}
	if !updateInstallable(a) {
		t.Fatal("public check did not retain original offer")
	}
}

func TestLocalUpdateDetectsAndInstallsSignedSameVersionBuild(t *testing.T) {
	a, manager, queue, _ := managedUpdateCommandFixture(t)
	metadata := manager.Metadata()
	previousVersion, previousBuild := buildinfo.Version, buildinfo.Build
	buildinfo.Version, buildinfo.Build = metadata.Version, "1"
	t.Cleanup(func() { buildinfo.Version, buildinfo.Build = previousVersion, previousBuild })

	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	publicKey := base64.StdEncoding.EncodeToString(public)
	candidate := filepath.Join(t.TempDir(), "xggit.app")
	writeSignedUpdateFixture(t, candidate, metadata.Version)
	for _, bundle := range []string{metadata.Target, candidate} {
		plist := filepath.Join(bundle, "Contents/Info.plist")
		commands := []string{"-c", "Add XGGitUpdateKey string " + publicKey}
		if bundle == candidate {
			commands = append(commands, "-c", "Set CFBundleVersion 2")
			executable := filepath.Join(bundle, "Contents/MacOS")
			// Both signed executables need the running architecture. Keep their
			// size independent of the test suite and coverage instrumentation.
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n"), 0600); err != nil {
				t.Fatal(err)
			}
			build := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-o", "program", "main.go")
			build.Dir = dir
			if output, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build update fixture: %v: %s", err, output)
			}
			binary, err := os.ReadFile(filepath.Join(dir, "program"))
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"xggit", "xggitctl"} {
				if err = os.WriteFile(filepath.Join(executable, name), binary, 0755); err != nil {
					t.Fatal(err)
				}
			}
			if output, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", "--identifier", metadata.Identity+".ctl", filepath.Join(executable, "xggitctl")).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, output)
			}
		}
		if output, err := exec.Command("/usr/libexec/PlistBuddy", append(commands, plist)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, output)
		}
		if output, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", bundle).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, output)
		}
	}

	inbox := filepath.Join(metadata.StateDir, selfupdate.LocalUpdateDirectory)
	if err := os.Mkdir(inbox, 0700); err != nil {
		t.Fatal(err)
	}
	zip := filepath.Join(inbox, "package.zip")
	if output, err := exec.Command("/usr/bin/ditto", "-c", "-k", "--sequesterRsrc", "--keepParent", candidate, zip).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	contents, err := os.ReadFile(zip)
	if err != nil {
		t.Fatal(err)
	}
	release := selfupdate.LocalRelease{Schema: 1, Identity: metadata.Identity, Target: metadata.Architecture,
		Version: metadata.Version, Build: "2", Size: int64(len(contents)), SHA256: fmt.Sprintf("%x", sha256.Sum256(contents))}
	manifest, err := selfupdate.SignLocalRelease(release, key)
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(inbox, selfupdate.LocalManifestName(release.Target))
	writeManifest := func(manifest selfupdate.LocalManifest) {
		t.Helper()
		data, err := json.Marshal(manifest)
		if err == nil {
			err = os.WriteFile(manifestPath, data, 0600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	archivePath := filepath.Join(inbox, release.ArchiveName())
	if err := os.Rename(zip, archivePath); err != nil {
		t.Fatal(err)
	}
	running, err := selfupdate.ReadBundle(t.Context(), metadata.Target)
	if err != nil {
		t.Fatal(err)
	}
	forged := manifest
	forged.Notes = "altered"
	writeManifest(forged)
	if offer, err := selfupdate.CheckLocalRelease(t.Context(), metadata.StateDir, running); err == nil || offer != nil {
		t.Fatalf("accepted altered manifest: %v %v", offer, err)
	}
	writeManifest(manifest)
	contents[0] ^= 1
	if err := os.WriteFile(archivePath, contents, 0600); err != nil {
		t.Fatal(err)
	}
	if offer, err := selfupdate.CheckLocalRelease(t.Context(), metadata.StateDir, running); err == nil || offer != nil {
		t.Fatalf("accepted altered archive: %v %v", offer, err)
	}
	contents[0] ^= 1
	if err := os.WriteFile(archivePath, contents, 0600); err != nil {
		t.Fatal(err)
	}
	checker := updateChecker(a)
	checker.check = func(ctx context.Context) (updateexec.Candidate, error) {
		offer, err := selfupdate.CheckLocalRelease(ctx, metadata.StateDir, running)
		if offer == nil || err != nil {
			return nil, err
		}
		return &updateInstallFixtureCandidate{info: updateexec.Summary{Version: offer.Version, Build: offer.Build},
			localInstall: func(ctx context.Context, target string, progress func(int64, int64), transact selfupdate.InstallTransaction) error {
				return selfupdate.InstallLocalRelease(ctx, metadata.StateDir, target, running, *offer, progress, transact)
			}}, nil
	}
	updateSchedule(a).Start(time.Now())
	a.updates.WatchInbox(a.updatesHost())
	awaitDiagnosticOwner(t, queue)()
	if a.updates.Summary(a.updatesHost()).CandidateBuild != "2" || !a.updates.Offers() {
		t.Fatal("the inbox did not publish an update for the same version", a.updates.Summary(a.updatesHost()))
	}
	roots := a.commands.Len()
	a.updates.WatchInbox(a.updatesHost())
	if a.commands.Len() != roots {
		t.Fatal("the same manifest started another check")
	}
	// An earlier healthy upgrade must stay recoverable across both a failed
	// recheck and changes between a successful check and the install click.
	prior, err := manager.Prepare(t.Context(), running.Version, nil)
	if err != nil {
		t.Fatal(err)
	}
	done, err := manager.Install(t.Context(), prior, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	prior, err = manager.Healthy(t.Context(), done.LastSaved, running.Build)
	if err != nil {
		t.Fatal(err)
	}
	setUpdateTransaction(a, prior)
	run := func(id string) cmdexec.Result {
		t.Helper()
		r := a.ExecuteUICommand(a.pageCommandRequest(id, "{}"))
		if r.Status != "accepted" {
			t.Fatal(id, r.Status, r.Error)
		}
		awaitDiagnosticOwner(t, queue)()
		return mustUICommandResult(t, a, r.RequestID)
	}
	originalCheck := checker.check
	for _, mode := range []string{"offline", "manifest", "archive"} {
		token := a.updates.Token(a.commandRun())
		if mode == "archive" {
			contents[0] ^= 1
			if err := os.WriteFile(archivePath, contents, 0600); err != nil {
				t.Fatal(err)
			}
		} else {
			writeManifest(forged)
		}
		id := "updates.install"
		if mode == "offline" {
			id = "updates.check"
			checker.localRejected = true
			checker.check = func(ctx context.Context) (updateexec.Candidate, error) {
				if _, err := originalCheck(ctx); err == nil {
					return nil, nil
				}
				return nil, errors.New("fixture offline")
			}
		}
		got := run(id)
		state := a.updates.Summary(a.updatesHost())
		if got.Status != "failed" || len(presentationFacts(got, "update.offer.invalidated")) != 1 || len(presentationFacts(got, "update.transaction.prepared")) != 0 || !state.LocalRejected || state.Candidate != "" || state.CandidateBuild != "" || a.updates.Offers() || updateDisabled(a, "updates.install") == "" || token == state.Token {
			t.Fatal(mode, got.Status, got.Error, state)
		}
		if current, err := manager.Load(); err != nil || current != prior || state.TransactionID != prior.ID || !state.RecoveryAvailable {
			t.Fatal(mode, current, err, state)
		}
		if _, err := os.Stat(manager.RecoveryScript(prior)); err != nil {
			t.Fatal(err)
		}
		writeManifest(manifest)
		if mode == "archive" {
			contents[0] ^= 1
			if err := os.WriteFile(archivePath, contents, 0600); err != nil {
				t.Fatal(err)
			}
		}
		checker.localRejected = false
		checker.check = originalCheck
		if retry := run("updates.check"); retry.Status != "completed" || a.updates.Summary(a.updatesHost()).CandidateBuild != "2" || a.updates.Summary(a.updatesHost()).LocalRejected {
			t.Fatal(mode, retry.Status, retry.Error, a.updates.Summary(a.updatesHost()))
		}
		if _, err := prepareUpdate(a, "updates.install", formUpdateExample{ProjectionToken: token}); err == nil {
			t.Fatal("old install token accepted")
		}
	}
	openTestPanel(t, a, "app.updates", cmdexec.Empty{})
	tt := ui.NewTester(a.updatesView, 800, 640)
	if err := tt.Click("安装本地更新"); err != nil {
		t.Fatal(err)
	}
	awaitDiagnosticOwner(t, queue)()
	tx, err := manager.Load()
	if err != nil || tx.Phase != "installed" || tx.FromBuild != "1" || tx.Build != "2" {
		t.Fatal("the numbered installation was not recorded", tx, err)
	}
	if _, err := os.Stat(manager.RecoveryScript(tx)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("重启并使用新版本") {
		t.Fatal("same-version update did not offer a restart")
	}
	a.confirmUpdate()
	if a.updates.Confirming() {
		t.Fatal("the old running build tried to confirm the update")
	}
	buildinfo.Build = "2"
	a.updates.State = updates.State{}.WithTransaction(a.updates.State.Transaction()).WithOpen(a.updates.State.Open(), a.updates.State.Session())
	a.confirmUpdate()
	awaitDiagnosticOwner(t, queue)()
	tx, err = manager.Load()
	if err != nil || tx.Phase != "healthy" || tx.Build != "2" {
		t.Fatal("the new running build did not confirm the update", tx, err)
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
	if r.Status != "accepted" || a.updates.Task().Binding != nil || !a.updates.State.Installing() || !a.resume.persisted {
		t.Fatal(r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	data, ok := got.Data.(updatecontrol.InstallFact)
	actual, err := m.Load()
	if got.Status != "completed" || !ok || !data.Installed || !data.Prepared || !data.Started || !data.CandidateVerified || !data.TerminalSaved || data.Version != "1.1.0" || data.Target != m.Metadata().Target || data.TransactionID != actual.ID || err != nil || actual.Phase != "installed" || len(presentationFacts(got, "update.transaction.settled")) != 1 {
		t.Fatal("missing actual installation", got.Status, got.Error, got.Data, actual, err)
	}
	saved, err := os.ReadFile(filepath.Join(m.Metadata().StateDir, "updates/transactions", actual.ID, "state.json"))
	if err != nil || data.SnapshotFiles == 0 || data.SnapshotKey == "" || !strings.Contains(string(saved), "settings.json") {
		t.Fatal("transaction has no state to recover", err, data, string(saved))
	}
	if err := selfupdate.VerifyBundle(t.Context(), m.Metadata().Target, m.Metadata().Identity, "1.1.0", m.Metadata().Architecture); err != nil {
		t.Fatal(err)
	}
	if _, install := updateControl(a).Running(); install != nil || !reflect.DeepEqual(taskGuardOf(a.commands.Execution(r.RequestID), a.updates.Task().Seq), feature.Gone()) || updateCandidateVersion(a) != "" || a.updates.State.Installing() {
		t.Fatal("terminal retained installation authority")
	}
	before := a.updates.Summary(a.updatesHost())
	lateProgress(900, 900)
	after := a.updates.Summary(a.updatesHost())
	if before.Downloaded != 64 || after.Downloaded != 64 || after.Total != 64 {
		t.Fatal("late progress rewrote completed run", before, after)
	}
	facts := presentationFacts(got, "update.transaction.settled")
	updates.InstallFact.In(facts[0].After).Version = "mutated"
	if updates.InstallFact.In(presentationFacts(mustUICommandResult(t, a, r.RequestID), "update.transaction.settled")[0].After).Version != "1.1.0" {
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
			if c.Status != "completed" || !a.updates.Task().Busy || !a.updates.State.Installing() {
				t.Fatal("cancel released unsettled transaction", c, a.updates.Task().Busy)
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
			data, ok := got.Data.(updatecontrol.InstallFact)
			tx, err := m.Load()
			if got.Status != "canceled" || !ok || data.Installed || !data.Prepared || !data.Started || !data.TerminalSaved || data.Phase != "failed" || data.Restored != replaced || data.PreviousVerified == replaced || err != nil || tx.Phase != "failed" || tx.ID != data.TransactionID || a.updates.Task().Busy || a.updates.State.Installing() || a.updates.Task().Completed || a.updates.Task().Result != "canceled" {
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
			data, ok := got.Data.(updatecontrol.InstallFact)
			if got.Status != "failed" || got.Error == nil || got.Error.Code != "update_install_failed" || !ok || !data.Prepared || !data.Started || data.Installed || a.updates.Task().Completed || a.updates.State.Installing() || a.updates.Task().Busy {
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
				if data.PreviousVerified || data.Restored || !data.TerminalSaved || data.Phase != "recovery-failed" || a.updates.State.Transaction().Phase != "recovery-failed" {
					t.Fatal("rollback failure hidden", data, a.updates.State.Transaction())
				}
			case "journal":
				if !data.CandidateVerified || !data.Restored || data.TerminalSaved || data.LastSavedPhase != "installing" || data.Phase != "failed" || len(presentationFacts(got, "update.transaction.unsaved")) != 1 || a.updates.State.Transaction().Phase != "installing" {
					t.Fatal("failed journal became durable terminal", data, a.updates.State.Transaction())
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

// The release feed always stages: the application is replaced after it exits.
func TestUpdateInstallStagesForExitAndKeepsRunningVersion(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(fmt.Sprint(failed), func(t *testing.T) {
			a, m, q, candidate := managedUpdateCommandFixture(t)
			candidate.info.SwapOnExit = true
			candidate.install = func(_ context.Context, _ string, progress func(int64, int64)) error {
				progress(64, 64)
				if failed {
					return errors.New("owned staging failed")
				}
				return nil
			}
			checked := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
			awaitDiagnosticOwner(t, q)()
			if got := mustUICommandResult(t, a, checked.RequestID); got.Status != "completed" {
				t.Fatal(got.Status, got.Error)
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			awaitDiagnosticOwner(t, q)()
			got := mustUICommandResult(t, a, r.RequestID)
			data, ok := got.Data.(updatecontrol.InstallFact)
			tx, err := m.Load()
			state := a.updates.Summary(a.updatesHost())
			started := presentationFacts(got, "update.transaction.started")
			if !ok || err != nil || tx.ID != data.TransactionID || a.updates.State.Transaction() != tx || data.Installed || !data.TerminalSaved || data.CandidateVerified || state.Installing || state.Downloaded != 64 ||
				len(started) != 1 || updates.InstallFact.In(started[0].After).LastSavedPhase != "staging" || len(presentationFacts(got, "update.transaction.settled")) != 1 {
				t.Fatal("staging lost its actual state", got.Status, got.Error, data, tx, err, state)
			}
			if failed {
				if got.Status != "failed" || data.Phase != "failed" || !data.PreviousVerified || state.SwapOnExit || updateCandidateVersion(a) != "1.1.0" || a.updates.Task().Completed {
					t.Fatal("failed staging was armed", got.Status, data, state)
				}
			} else if got.Status != "completed" || data.Phase != "staged" || !state.SwapOnExit || updateCandidateVersion(a) != "" || !a.updates.Task().Completed || updateDisabled(a, "updates.install") == "" {
				t.Fatal("staged update was not armed", got.Status, got.Error, data, state)
			}
			if err := selfupdate.VerifyBundle(t.Context(), m.Metadata().Target, m.Metadata().Identity, "1.0.0", m.Metadata().Architecture); err != nil {
				t.Fatal("running application was replaced before exit", err)
			}
		})
	}
}

func TestUpdateInstallPreparationFailureKeepsTheOffer(t *testing.T) {
	a, m, q, candidate := managedUpdateCommandFixture(t)
	candidate.localInstall = func(_ context.Context, _ string, _ func(int64, int64), transact selfupdate.InstallTransaction) error {
		if err := os.MkdirAll(filepath.Join(m.Metadata().StateDir, "updates/transaction.json"), 0700); err != nil {
			return err
		}
		return transact(func(context.Context) error {
			t.Error("installer ran without a saved transaction")
			return nil
		})
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	data, ok := got.Data.(updatecontrol.InstallFact)
	if got.Status != "failed" || got.Error == nil || got.Error.Code != "update_install_failed" || !ok || !data.Checkpointed || data.Prepared || data.Started || a.updates.State.Transaction().ID != "" ||
		updateCandidateVersion(a) != "1.1.0" || a.updates.State.Installing() || a.updates.Task().Completed || len(presentationFacts(got, "update.transaction.prepared")) != 0 {
		t.Fatal("unprepared installation published a transaction", got.Status, got.Error, data)
	}
}

func TestUpdateInstallLateResultCannotPublishIntoReplacement(t *testing.T) {
	for _, mode := range []string{"manager", "transaction", "offer", "workspace", "store", "blocked", "generation", "closing"} {
		t.Run(mode, func(t *testing.T) {
			a, m, q, _ := managedUpdateCommandFixture(t)
			r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			late := awaitDiagnosticOwner(t, q)
			sentinel := selfupdate.Transaction{ID: "replacement", Phase: "healthy", Version: "8.0.0"}
			replacement := updateexec.Summary{Version: "8.1.0"}
			switch mode {
			case "manager":
				setUpdateManager(a, &selfupdate.Manager{})
				setUpdateTransaction(a, sentinel)
				seedUpdateOffer(t, a, replacement)
			case "transaction":
				setUpdateTransaction(a, sentinel)
			case "offer":
				seedUpdateOffer(t, a, replacement)
			case "workspace":
				a.resume = &workspaceRuntime{store: a.resume.store}
			case "store":
				original := a.resume.store
				a.resume.store = &sessionstate.Store{}
				t.Cleanup(func() { a.resume.store = original })
			case "blocked":
				a.resume.blocked = true
			case "generation":
				a.updates.Task().Stop()
			case "closing":
				a.closing = true
				a.cancelUICommands()
				a.updates.Task().Stop()
				m.Close()
			}
			late()
			got := mustUICommandResult(t, a, r.RequestID)
			if got.Status != "canceled" || len(presentationFacts(got, "update.transaction.settled")) != 0 {
				t.Fatal("late install entered replacement", mode, got.Status, got.Error)
			}
			if a.updates.State.Installing() != (mode == "manager") {
				t.Fatal("late installation settled another manager or kept its own mark", mode)
			}
			if (mode == "manager" || mode == "transaction") && a.updates.State.Transaction() != sentinel {
				t.Fatal("late journal replaced current transaction")
			}
			if (mode == "manager" || mode == "offer") && updateCandidateVersion(a) != replacement.Version {
				t.Fatal("late installation consumed replacement offer")
			}
		})
	}
}

func TestUpdateInstallFencesItsSlotAndDownload(t *testing.T) {
	a, q, r, finish := blockingManagedInstall(t)
	e, j := a.commands.Execution(r.RequestID), a.updates.Task()
	want := cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "update-install:" + a.updates.Manager().Metadata().Target, Generation: j.Seq}}}
	if got := taskGuardOf(e, j.Seq); !reflect.DeepEqual(got, want) {
		t.Fatal("installation lost its fence", got)
	}
	if got := taskGuardOf(e, j.Seq+1); !reflect.DeepEqual(got, feature.Gone()) {
		t.Fatal("installation fenced another task", got)
	}

	p, err := prepareUpdate(a, "updates.cancel", formUpdateExample{})
	if err != nil {
		t.Fatal(err)
	}
	_, running := updateControl(a).Running()
	unlock := running.LockProgress()
	finished := make(chan struct{})
	go func() { reportInstallProgress(a, 10, 10); close(finished) }()
	select {
	case <-finished:
		t.Error("download finished while its cancellation was admitted")
	case <-time.After(50 * time.Millisecond):
	}
	unlock()
	<-finished
	if _, err := p.start(cmdexec.Result{RequestID: operation.Token(), CommandID: "updates.cancel"}); err == nil {
		t.Fatal("finished download was canceled")
	}
	reportInstallProgress(a, 1, 10)

	cancel := startPrepared(t, p, "updates.cancel")
	transaction := a.updates.State.Transaction()
	other := transaction
	other.ID = "other"
	setUpdateTransaction(a, other)
	failed := p.apply(a, cancel)
	cancel.Kernel.FinishBody(failed)
	if failed == nil || cancel.Kernel.Running() || len(cancel.Kernel.Result.Receipts) != 0 || updateControl(a).CancelRequested() {
		t.Fatal("cancellation outlived its installation's target")
	}
	setUpdateTransaction(a, transaction)
	j.Cancel()
	finish()
	awaitDiagnosticOwner(t, q)()
	if got := mustUICommandResult(t, a, r.RequestID); got.Status != "canceled" {
		t.Fatal(got.Status, got.Error)
	}
}

func TestUpdateInstallAdmissionNeedsItsTargetAndNoTask(t *testing.T) {
	for _, mode := range []string{"task", "target"} {
		a, _, _, _ := managedUpdateCommandFixture(t)
		p, err := prepareUpdate(a, "updates.install", formUpdateExample{})
		if err != nil {
			t.Fatal(err)
		}
		e := startPrepared(t, p, "updates.install")
		if mode == "task" {
			a.commands.activeTask = &cmdexec.Task{}
		} else {
			setUpdateTransaction(a, selfupdate.Transaction{ID: "other"})
		}
		err = p.apply(a, e)
		e.Kernel.FinishBody(err)
		if err == nil || e.Kernel.Running() || len(e.Kernel.Result.Receipts) != 0 || a.updates.Task().Busy || a.updates.State.Installing() {
			t.Fatal("installation was admitted", mode, err)
		}
	}
}

func TestUpdateInstallRejectsAnotherTransactionInItsJournal(t *testing.T) {
	a, m, q, candidate := managedUpdateCommandFixture(t)
	original := candidate.localInstall
	candidate.localInstall = func(ctx context.Context, target string, progress func(int64, int64), transact selfupdate.InstallTransaction) error {
		run := func() error {
			return transact(func(ctx context.Context) error { return candidate.install(ctx, target, progress) })
		}
		if original != nil {
			run = func() error { return original(ctx, target, progress, transact) }
		}
		if err := run(); err != nil {
			return err
		}
		tx, err := m.Load()
		if err != nil {
			return err
		}
		tx.ID = strings.Repeat("ab", 16)
		raw, err := json.Marshal(tx)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(m.Metadata().StateDir, "updates/transaction.json"), raw, 0600)
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	data, ok := got.Data.(updatecontrol.InstallFact)
	if got.Status != "failed" || got.Error == nil || !strings.Contains(got.Error.Message, "原更新事务已变化") || !ok || data.TransactionID != a.updates.State.Transaction().ID {
		t.Fatal("another transaction was adopted", got.Status, got.Error, data, a.updates.State.Transaction())
	}
}

func TestUpdateInstallRejectsOldProjectionAndMissingContracts(t *testing.T) {
	a, _, _, _ := managedUpdateCommandFixture(t)
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{"projectionToken":"old"}`)); got.Status != "rejected" || a.updates.Task().Busy {
		t.Fatal("old projection started installation", got)
	}
	*updateControl(a) = updatecontrol.Controller{}
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.install", `{}`)); got.Status != "rejected" || a.updates.Task().Busy {
		t.Fatal("missing offer started installation", got)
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
	if c.Status != "completed" || !a.updates.Task().Busy {
		t.Fatal(c)
	}
	releaseOnce.Do(func() { close(release) })
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	data, ok := got.Data.(updatecontrol.InstallFact)
	actual, err := m.Load()
	if got.Status != "completed" || !ok || !data.Installed || !data.TerminalSaved || err != nil || actual.Phase != "installed" || !a.updates.Task().Completed || a.updates.Task().Result != "ok" {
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
	openUpdates(a, true)
	editForm(a, func(f *preferences.Form) { f.GitExecutable = "owned unapplied input" })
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
	checker := updateChecker(a)
	original := checker.check
	var checks atomic.Int64
	checker.check = func(ctx context.Context) (updateexec.Candidate, error) { checks.Add(1); return original(ctx) }
	t.Cleanup(func() { checker.check = original })
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{input: workspace.NewInputs(saved.Inputs, "", nil, "")}, uiPost: func(func()) {}}
	// An executable check service is intentionally present: absence of replay
	// cannot be explained by an unavailable backend. This isolates panel snapshot
	// installation; complete native startup/health remains separate acceptance.
	setUpdateManager(b, m)
	setUpdateBackend(b, *updatePart[*updates.Backend](a, "backend"))
	t.Cleanup(func() { b.updates.Task().Stop(); b.cancelUICommands() })
	for i := 0; i < 2; i++ {
		b.resume.panels = &saved.Panels
		b.restorePanels()
		b.UIState()
		if !b.updates.State.Open() || b.updates.Task().Busy || b.updates.State.Installing() || updateCandidateVersion(b) != "" || updateControl(b).CancelRequested() || settingsForm(b).GitExecutable != "owned unapplied input" || b.commands.Count() != 0 || checks.Load() != 0 {
			t.Fatal("snapshot replayed update or applied draft", i, b.updates.Summary(b.updatesHost()), checks.Load())
		}
	}
	after, err := m.Load()
	if err != nil || after != tx || b.prefs.GitExecutable != a.prefs.GitExecutable {
		t.Fatal("snapshot changed actual transaction/applied settings", after, err)
	}
}
