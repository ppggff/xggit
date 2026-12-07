package sessionstate

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"xggit/internal/durablefile"
)

func TestPairedSnapshotSelectsActualPersistedValueWithoutExecuting(t *testing.T) {
	for _, outcome := range []string{"before", "after", "newer", "conflict", "corrupt"} {
		t.Run(outcome, func(t *testing.T) {
			dir := t.TempDir()
			s, _, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			before, after, newer := []byte(`{"version":2,"past":["inverse"]}`), []byte(`{"version":2,"future":["inverse"]}`), []byte(`{"version":2,"newer":true}`)
			oldPrefs, newPrefs := []byte("settings-before"), []byte("settings-after")
			if err = s.PreparePairedSnapshot(before, after, oldPrefs, newPrefs); err != nil {
				t.Fatal(err)
			}
			if !s.HasPairedSnapshot() {
				t.Fatal("preparation not durable")
			}
			currentPrefs := oldPrefs
			switch outcome {
			case "after":
				currentPrefs = newPrefs
			case "newer":
				currentPrefs = newPrefs
				if err = s.Save(newer); err != nil {
					t.Fatal(err)
				}
			case "conflict":
				currentPrefs = []byte("unrelated-settings")
			case "corrupt":
				if err = os.WriteFile(s.pairedPath(), []byte(`{"Version":99}`), 0600); err != nil {
					t.Fatal(err)
				}
			}
			s.Close()
			b, raw, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			recovered, pending, err := b.RecoverPairedSnapshot(raw, currentPrefs)
			switch outcome {
			case "before":
				if err != nil || pending || !bytes.Equal(recovered, before) || b.HasPairedSnapshot() {
					t.Fatal("unpublished preparation installed", err)
				}
			case "after":
				if err != nil || !pending || !bytes.Equal(recovered, after) || !b.HasPairedSnapshot() {
					t.Fatal("actual durable preference lost matching stack", err)
				}
				recovered[0] = '!'
				again, _, _ := b.RecoverPairedSnapshot(raw, currentPrefs)
				if !bytes.Equal(again, after) {
					t.Fatal("recovery bytes alias durable candidate")
				}
				if err = b.Save(again); err != nil {
					t.Fatal(err)
				}
				if err = b.ClearPairedSnapshot(); err != nil {
					t.Fatal(err)
				}
			case "newer":
				if err != nil || pending || !bytes.Equal(recovered, newer) || b.HasPairedSnapshot() {
					t.Fatal("stale candidate replaced newer checkpoint", err)
				}
			default:
				if err == nil || !b.HasPairedSnapshot() {
					t.Fatal("ambiguous/corrupt pair discarded original evidence")
				}
			}
		})
	}
}

func TestPairedSnapshotSurvivesWorkspaceFailureAndRepeatedColdRestore(t *testing.T) {
	dir := t.TempDir()
	s, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	before, after := []byte(`{"past":["inverse"]}`), []byte(`{"future":["inverse"]}`)
	if err = s.PreparePairedSnapshot(before, after, []byte("before"), []byte("after")); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0700)
	if err = s.Save(after); err == nil {
		t.Fatal("failed workspace save hidden")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil || !bytes.Equal(raw, before) {
		t.Fatal("failed save destroyed original checkpoint", err)
	}
	s.Close()
	for i := 0; i < 2; i++ {
		b, raw, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		recovered, pending, err := b.RecoverPairedSnapshot(raw, []byte("after"))
		if err != nil || !pending || !bytes.Equal(recovered, after) {
			t.Fatal("cold recovery lost actual inverse", err)
		}
		if err = b.Save(recovered); err == nil {
			t.Fatal("permission failure not retained")
		}
		b.Close()
	}
	if err = os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	b, raw, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	recovered, _, err := b.RecoverPairedSnapshot(raw, []byte("after"))
	if err != nil {
		t.Fatal(err)
	}
	if err = b.Save(recovered); err != nil {
		t.Fatal(err)
	}
	if err = b.ClearPairedSnapshot(); err != nil {
		t.Fatal(err)
	}
	if b.HasPairedSnapshot() {
		t.Fatal("settled recovery retained preparation")
	}
}

func TestPairedSnapshotWorkspaceSyncFailureInvalidatesCachedBytes(t *testing.T) {
	if os.Geteuid() <= 0 {
		t.Skip("requires POSIX directory permissions and an unprivileged user")
	}
	dir := t.TempDir()
	store, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	before, after := []byte(`{"past":["inverse"]}`), []byte(`{"future":["inverse"]}`)
	oldSettings, newSettings := []byte("before"), []byte("after")
	if err = store.PreparePairedSnapshot(before, after, oldSettings, newSettings); err != nil {
		t.Fatal(err)
	}
	// Write and traverse are allowed, but opening the directory to sync it fails.
	if err = os.Chmod(dir, 0300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0700) })
	var syncErr *durablefile.RenameSyncError
	if err = store.Save(after); !errors.As(err, &syncErr) || !store.HasPairedSnapshot() {
		t.Fatalf("expected visible rename with uncertain durability and retained journal: %v", err)
	}
	if data, err := os.ReadFile(store.path); err != nil || !bytes.Equal(data, after) {
		t.Fatalf("failure did not happen after replacement: %s %v", data, err)
	}

	if err = os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = store.Save(before); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(store.path); err != nil || !bytes.Equal(data, before) {
		t.Fatalf("old checkpoint hash hid a real rewrite: %s %v", data, err)
	}
	recovered, pending, err := store.RecoverPairedSnapshot(before, newSettings)
	if err != nil || !pending || !bytes.Equal(recovered, after) {
		t.Fatalf("matching settings no longer recover the pair: %s %v %v", recovered, pending, err)
	}
}

func TestPairedSnapshotDirectorySyncAtPreparationAndCleanup(t *testing.T) {
	if os.Geteuid() <= 0 {
		t.Skip("requires POSIX directory permissions and an unprivileged user")
	}
	dir := t.TempDir()
	store, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	setMode := func(mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { os.Chmod(dir, 0700) })
	before, after := []byte(`{"past":["inverse"]}`), []byte(`{"future":["inverse"]}`)
	oldSettings, newSettings := []byte("before"), []byte("after")
	if err = store.Save(before); err != nil {
		t.Fatal(err)
	}
	setMode(0300)
	var syncErr *durablefile.RenameSyncError
	if err = store.PreparePairedSnapshot(before, after, oldSettings, newSettings); !errors.As(err, &syncErr) || !store.HasPairedSnapshot() {
		t.Fatalf("preparation did not surface uncertainty after journal replacement: %v", err)
	}
	setMode(0700)
	data, pending, err := store.RecoverPairedSnapshot(before, oldSettings)
	if err != nil || pending || !bytes.Equal(data, before) || store.HasPairedSnapshot() {
		t.Fatalf("uncommitted journal recovery changed the workspace: %s %v %v", data, pending, err)
	}

	if err = store.PreparePairedSnapshot(before, after, oldSettings, newSettings); err != nil {
		t.Fatal(err)
	}
	if err = store.Save(after); err != nil {
		t.Fatal(err)
	}
	setMode(0300)
	if err = store.ClearPairedSnapshot(); err == nil || store.HasPairedSnapshot() {
		t.Fatalf("expected visible journal removal with uncertain durability: %v", err)
	}
	if err = store.ClearPairedSnapshot(); err == nil {
		t.Fatal("missing journal hid the pending directory sync")
	}
	setMode(0700)
	if err = store.ClearPairedSnapshot(); err != nil {
		t.Fatal(err)
	}
}
