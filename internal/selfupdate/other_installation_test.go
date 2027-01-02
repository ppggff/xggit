package selfupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// secondInstallation opens another copy of the application with the state of m.
func secondInstallation(t *testing.T, m *Manager) *Manager {
	t.Helper()
	target := filepath.Join(t.TempDir(), "xggit.app")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "version"), []byte("1.0.0"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.Close()
	next, err := Open(target, m.StateDir, m.Identity, "1.0.0", m.Architecture)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.Close)
	next.copy, next.verify = m.copy, m.verify
	return next
}

func TestAFinishedUpdateOfAnotherInstallationIsNotOurs(t *testing.T) {
	for _, phase := range []string{"healthy", "failed", "recovered"} {
		t.Run(phase, func(t *testing.T) {
			m := fixture(t)
			tx := prepare(t, m)
			tx.Phase = phase
			if err := m.save(tx); err != nil {
				t.Fatal(err)
			}
			next := secondInstallation(t, m)
			if current, err := next.Load(); err != nil || current != (Transaction{}) {
				t.Fatal(current, err)
			}
			if err := next.Recover(context.Background(), tx.ID); err == nil {
				t.Fatal("recovered another installation")
			}
			mine := prepare(t, next)
			if _, err := os.Stat(next.Backup(tx)); err != nil {
				t.Fatal("removed the other backup before this update is healthy", err)
			}
			install(t, next, mine)
			if current, err := next.Load(); err != nil || current.ID != mine.ID || current.Target != next.Target || version(t, m) != "1.0.0" {
				t.Fatal(current, err)
			}
		})
	}
}

func TestAnUnfinishedUpdateOfAnotherInstallationIsKept(t *testing.T) {
	for _, phase := range []string{"preparing", "installing", "staging", "staged", "installed", "recovering", "recovery-failed"} {
		t.Run(phase, func(t *testing.T) {
			m := fixture(t)
			tx := prepare(t, m)
			tx.Phase = phase
			if err := m.save(tx); err != nil {
				t.Fatal(err)
			}
			journal := filepath.Join(m.root, "transaction.json")
			before, _ := os.ReadFile(journal)
			next := secondInstallation(t, m)
			_, loadErr := next.Load()
			_, prepareErr := next.Prepare(context.Background(), "1.1.0", files())
			for _, err := range []error{loadErr, prepareErr} {
				var other *OtherInstallationError
				if !errors.As(err, &other) || other.Target != m.Target || other.Recovery != m.RecoveryScript(tx) {
					t.Fatal(err)
				}
			}
			if after, err := os.ReadFile(journal); err != nil || string(after) != string(before) {
				t.Fatal("changed the journal of another installation", err)
			}
			if _, err := os.Stat(m.RecoveryScript(tx)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAnotherIdentityAtTheSamePathIsAnotherInstallation(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	m.Identity = "test.other"
	var other *OtherInstallationError
	if _, err := m.Load(); !errors.As(err, &other) {
		t.Fatal(err)
	}
	if err := m.save(tx); err == nil {
		t.Fatal("saved the transaction of another installation")
	}
}

func TestADamagedRecordIsNotTakenForAnotherInstallation(t *testing.T) {
	m := fixture(t)
	for name, record := range map[string]string{
		"id":        `{"Schema":1,"ID":"../x","Target":"/other.app","Identity":"test.xggit","Phase":"healthy"}`,
		"schema":    `{"Schema":2,"ID":"738dfc65ebd6c372da9d15a788f9e4b9","Target":"/other.app","Identity":"test.xggit","Phase":"healthy"}`,
		"target":    `{"Schema":1,"ID":"738dfc65ebd6c372da9d15a788f9e4b9","Target":"","Identity":"test.xggit","Phase":"healthy"}`,
		"phase":     `{"Schema":1,"ID":"738dfc65ebd6c372da9d15a788f9e4b9","Target":"/other.app","Identity":"test.xggit","Phase":"later"}`,
		"identity":  `{"Schema":1,"ID":"738dfc65ebd6c372da9d15a788f9e4b9","Target":"/other.app","Phase":"healthy"}`,
		"own phase": `{"Schema":1,"ID":"738dfc65ebd6c372da9d15a788f9e4b9","Target":"` + m.Target + `","Identity":"test.xggit","Phase":"later"}`,
	} {
		if err := os.WriteFile(filepath.Join(m.root, "transaction.json"), []byte(record), 0o600); err != nil {
			t.Fatal(err)
		}
		var other *OtherInstallationError
		if _, err := m.Load(); err == nil || errors.As(err, &other) {
			t.Error(name, err)
		}
	}
}
