package selfupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPreparationDiskFullCleansOnlyUnpublishedBackupAndCanRetry(t *testing.T) {
	m := fixture(t)
	old := prepare(t, m)
	if _, err := m.Install(context.Background(), old, func(context.Context) error { return context.Canceled }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	copyBundle := m.copy
	m.copy = func(_ context.Context, _, to string) error {
		if err := os.MkdirAll(to, 0700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(to, "partial"), []byte("fixture"), 0600); err != nil {
			return err
		}
		return &os.PathError{Op: "write", Path: to, Err: syscall.ENOSPC}
	}
	failed, err := m.Prepare(context.Background(), "1.1.0", files())
	if !errors.Is(err, syscall.ENOSPC) {
		t.Fatal(err)
	}
	if _, err = os.Stat(m.dir(failed.ID)); !os.IsNotExist(err) {
		t.Fatal("partial backup leaked", err)
	}
	if _, err = os.Stat(m.Backup(old)); err != nil {
		t.Fatal("previous recovery removed", err)
	}
	current, err := m.Load()
	if err != nil || current.ID != old.ID || version(t, m) != "1.0.0" {
		t.Fatal(current, err)
	}
	m.copy = copyBundle
	prepare(t, m)
}

func TestReadOnlyInstallParentKeepsOldApplicationAndRecovery(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root bypasses ordinary directory permissions")
	}
	m := fixture(t)
	tx := prepare(t, m)
	dir := filepath.Dir(m.Target)
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0700) })
	_, err := m.Install(context.Background(), tx, func(context.Context) error {
		_, err := os.MkdirTemp(dir, ".fixture-update-")
		return err
	})
	if !errors.Is(err, os.ErrPermission) || version(t, m) != "1.0.0" {
		t.Fatal(err)
	}
	current, err := m.Load()
	if err != nil || current.Phase != "failed" {
		t.Fatal(current, err)
	}
	if _, err = os.Stat(m.RecoveryScript(tx)); err != nil {
		t.Fatal(err)
	}
}

func TestFailedReplacementDiskFullRestoresThenCanUpgradeAgain(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	_, err := m.Install(context.Background(), tx, func(context.Context) error {
		if err := os.WriteFile(filepath.Join(m.Target, "version"), []byte("broken replacement"), 0600); err != nil {
			return err
		}
		return &os.PathError{Op: "write", Path: m.Target, Err: syscall.ENOSPC}
	})
	if !errors.Is(err, syscall.ENOSPC) || version(t, m) != "1.0.0" {
		t.Fatal(err)
	}
	if err := m.Recover(context.Background(), tx.ID); err != nil {
		t.Fatal(err)
	}
	next, err := m.Prepare(context.Background(), "1.2.0", files())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(m.Backup(tx)); err != nil {
		t.Fatal("retry preparation removed previous recovery", err)
	}
	if _, err := m.Install(context.Background(), next, func(context.Context) error {
		return os.WriteFile(filepath.Join(m.Target, "version"), []byte("1.2.0"), 0600)
	}); err != nil {
		t.Fatal(err)
	}
	m = reopenHealthFixture(t, m, "1.2.0")
	expected, loadErr := m.Load()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if _, err := m.Healthy(t.Context(), expected, ""); err != nil {
		t.Fatal(err)
	}
	current, err := m.Load()
	if err != nil || current.Phase != "healthy" || version(t, m) != "1.2.0" {
		t.Fatal(current, err)
	}
	if _, err = os.Stat(m.Backup(tx)); !os.IsNotExist(err) {
		t.Fatal("successful next update did not prune old transaction", err)
	}
}
