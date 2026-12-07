package selfupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func reopenHealthFixture(t *testing.T, m *Manager, version string) *Manager {
	t.Helper()
	metadata := m.Metadata()
	copy, verify := m.copy, m.verify
	m.Close()
	next, err := Open(metadata.Target, metadata.StateDir, metadata.Identity, version, metadata.Architecture)
	if err != nil {
		t.Fatal(err)
	}
	next.copy, next.verify = copy, verify
	t.Cleanup(next.Close)
	return next
}
func installedHealthFixture(t *testing.T) (*Manager, Transaction) {
	t.Helper()
	m := fixture(t)
	tx := prepare(t, m)
	install(t, m, tx)
	m = reopenHealthFixture(t, m, "1.1.0")
	tx, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	return m, tx
}

func TestHealthConfirmsOnlyOriginalInstalledTransactionAndRunningVersion(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	install(t, m, tx)
	expected, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Healthy(t.Context(), expected, ""); err == nil {
		t.Fatal("old running application marked new candidate healthy")
	}
	m = reopenHealthFixture(t, m, "1.1.0")
	for _, mode := range []string{"empty", "id", "phase", "version", "error"} {
		bad := expected
		switch mode {
		case "empty":
			bad = Transaction{}
		case "id":
			bad.ID = "another transaction"
		case "phase":
			bad.Phase = "healthy"
		case "version":
			bad.Version = "2.0.0"
		case "error":
			bad.Error = "newer persisted fact"
		}
		if _, err := m.Healthy(t.Context(), bad, ""); err == nil {
			t.Fatal("unrelated health confirmation accepted", mode)
		}
		actual, err := m.Load()
		if err != nil || actual != expected {
			t.Fatal("rejected health changed journal", mode, actual, err)
		}
	}
	saved, err := m.Healthy(t.Context(), expected, "")
	actual, readErr := m.Load()
	if err != nil || readErr != nil || saved != actual || saved.ID != expected.ID || saved.Phase != "healthy" {
		t.Fatal(saved, err, actual, readErr)
	}
	if _, err := m.Healthy(t.Context(), expected, ""); err == nil {
		t.Fatal("repeated confirmation of old installed snapshot accepted")
	}
}

func TestHealthCancellationAndSaveFailureLeaveInstalledSnapshot(t *testing.T) {
	m, expected := installedHealthFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := m.Healthy(ctx, expected, ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("save permission failure requires non-root")
	}
	if err := os.Chmod(m.root, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(m.root, 0700) })
	if _, err := m.Healthy(t.Context(), expected, ""); err == nil {
		t.Fatal("health save failure ignored")
	}
	actual, err := m.Load()
	if err != nil || actual != expected {
		t.Fatal("failed write replaced installed journal", actual, err)
	}
}

func TestTransactionIORetainsOwnershipAndCloseCancelsWaitingHealth(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	metadata := m.Metadata()
	verify := m.verify
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(release) }) }
	t.Cleanup(finish)
	m.verify = func(ctx context.Context, path, id, version, arch string) error {
		if version == "1.1.0" {
			close(entered)
			<-release
		}
		return verify(ctx, path, id, version, arch)
	}
	installed := make(chan error, 1)
	go func() {
		_, err := m.Install(context.Background(), tx, func(context.Context) error {
			return os.WriteFile(filepath.Join(m.Target, "version"), []byte("1.1.0"), 0600)
		})
		installed <- err
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("verification did not start")
	}
	health := make(chan error, 1)
	go func() { _, err := m.Healthy(context.Background(), tx, ""); health <- err }()
	deadline := time.Now().Add(time.Second)
	for {
		m.mu.Lock()
		n := m.activeScopes
		m.mu.Unlock()
		if n >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("health did not retain original ownership while waiting")
		}
		time.Sleep(time.Millisecond)
	}
	closed := make(chan struct{})
	go func() { m.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close waited on IO journal lock")
	}
	if replacement, err := Open(metadata.Target, metadata.StateDir, metadata.Identity, metadata.Version, metadata.Architecture); err == nil {
		replacement.Close()
		t.Fatal("unacknowledged IO released ownership")
	}
	finish()
	if err := <-installed; err != nil {
		t.Fatal("actual successful independent verification lost", err)
	}
	if err := <-health; !errors.Is(err, context.Canceled) {
		t.Fatal("waiting health survived closed lifetime", err)
	}
	replacement, err := Open(metadata.Target, metadata.StateDir, metadata.Identity, metadata.Version, metadata.Architecture)
	if err != nil {
		t.Fatal("ended IO retained locks", err)
	}
	defer replacement.Close()
	actual, err := replacement.Load()
	if err != nil || actual.ID != tx.ID || actual.Phase != "installed" {
		t.Fatal("canceled health changed actual install", actual, err)
	}
}

func TestCanceledPreparedInstallationSettlesBeforeReleasingTransactionOwnership(t *testing.T) {
	m := fixture(t)
	prepared := prepare(t, m)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	calls := 0
	actual, err := m.Install(ctx, prepared, func(context.Context) error { calls++; return errors.New("must not start download") })
	saved, readErr := m.Load()
	if !errors.Is(err, context.Canceled) || readErr != nil || calls != 0 || !actual.Started || !actual.PreviousVerified || !actual.TerminalSaved || actual.Phase != "failed" || actual.LastSaved != saved || saved.ID != prepared.ID || Pending(saved.Phase) || version(t, m) != "1.0.0" {
		t.Fatal("canceled prepared transaction did not settle safely", actual, err, saved, readErr, calls)
	}
	next, err := m.Prepare(t.Context(), "1.1.0", files())
	if err != nil || next.ID == prepared.ID || next.Phase != "preparing" {
		t.Fatal("explicit retry remained blocked", next, err)
	}
}

func TestStageOnExitVerifiedOnlyByRunningCandidate(t *testing.T) {
	for _, phase := range []string{"staged", "staging", "legacy-failed"} {
		t.Run(phase, func(t *testing.T) {
			m := fixture(t)
			tx := prepare(t, m)
			out, err := m.StageOnExit(t.Context(), tx, func(context.Context) error {
				current, err := m.Load()
				if err != nil || current.Phase != "staging" || !Pending(current.Phase) || !RecoveryAvailable(current) {
					t.Fatal(current, err)
				}
				return nil
			})
			if err != nil || out.Phase != "staged" || !out.TerminalSaved || out.CandidateVerified || version(t, m) != "1.0.0" {
				t.Fatal(out, err)
			}
			expected := out.LastSaved
			if phase == "staging" {
				expected.Phase = "staging"
			}
			if phase == "legacy-failed" {
				expected.Phase, expected.Error = "failed", "another error"
				if expected.CanConfirm(expected.Version) {
					t.Fatal("unrelated failed update eligible")
				}
				expected.Error = bundleMismatch
			}
			if err := m.save(expected); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Healthy(t.Context(), expected, ""); err == nil {
				t.Fatal("old process confirmed candidate")
			}
			m = reopenHealthFixture(t, m, expected.Version)
			if _, err := m.Healthy(t.Context(), expected, ""); err == nil {
				t.Fatal("confirmed unchanged target")
			}
			if got, err := m.Load(); err != nil || got != expected {
				t.Fatal(got, err)
			}
			if err := os.WriteFile(filepath.Join(m.Target, "version"), []byte(expected.Version), 0600); err != nil {
				t.Fatal(err)
			}
			healthy, err := m.Healthy(t.Context(), expected, "")
			if err != nil || healthy.Phase != "healthy" || healthy.Error != "" || healthy.ID != tx.ID || !RecoveryAvailable(healthy) {
				t.Fatal(healthy, err)
			}
		})
	}
}

func TestArmedUpdateWithUnsavedHandoffKeepsRecovery(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission fault requires unprivileged user")
	}
	m := fixture(t)
	prepared := prepare(t, m)
	t.Cleanup(func() { _ = os.Chmod(m.root, 0700) })
	out, err := m.StageOnExit(t.Context(), prepared, func(context.Context) error {
		// The helper has already accepted the bundle when its caller next
		// tries to write the final staging receipt.
		return os.Chmod(m.root, 0500)
	})
	if err == nil || !out.Started || out.Phase != "staged" || out.TerminalSaved || out.Restored || out.CandidateVerified {
		t.Fatal(out, err)
	}
	expected, err := m.Load()
	if err != nil || expected != out.LastSaved || expected.Phase != "staging" || !RecoveryAvailable(expected) {
		t.Fatal(expected, err)
	}
	if err := os.Chmod(m.root, 0700); err != nil {
		t.Fatal(err)
	}
	m = reopenHealthFixture(t, m, prepared.Version)
	if err := os.WriteFile(filepath.Join(m.Target, "version"), []byte(prepared.Version), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := m.Healthy(t.Context(), expected, "")
	if err != nil || got.Phase != "healthy" || got.ID != prepared.ID {
		t.Fatal(got, err)
	}
}
