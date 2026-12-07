package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/filelock"
)

func fixture(t *testing.T) *Manager {
	t.Helper()
	root := t.TempDir()
	target := filepath.Join(root, "xggit.app")
	os.Mkdir(target, 0700)
	os.WriteFile(filepath.Join(target, "version"), []byte("1.0.0"), 0600)
	m, err := Open(target, filepath.Join(root, "state"), "test.xggit", "1.0.0", "darwin-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.copy = func(ctx context.Context, from, to string) error {
		data, err := os.ReadFile(filepath.Join(from, "version"))
		if err != nil {
			return err
		}
		if err = os.MkdirAll(to, 0700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, "version"), data, 0600)
	}
	m.verify = func(ctx context.Context, path, id, version, arch string) error {
		data, err := os.ReadFile(filepath.Join(path, "version"))
		if err != nil {
			return err
		}
		if string(data) != version {
			return errors.New("version mismatch")
		}
		return nil
	}
	return m
}
func version(t *testing.T, m *Manager) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(m.Target, "version"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
func files() []StateFile {
	return []StateFile{{Path: "settings.json", Data: []byte("before settings"), Exists: true}, {Path: "workspace/session.json", Data: []byte("before session"), Exists: true}}
}
func prepare(t *testing.T, m *Manager) Transaction {
	t.Helper()
	tx, err := m.Prepare(context.Background(), "1.1.0", files())
	if err != nil {
		t.Fatal(err)
	}
	return tx
}
func install(t *testing.T, m *Manager, tx Transaction) {
	t.Helper()
	if _, err := m.Install(context.Background(), tx, func(ctx context.Context) error {
		return os.WriteFile(filepath.Join(m.Target, "version"), []byte("1.1.0"), 0600)
	}); err != nil {
		t.Fatal(err)
	}
}
func TestUpdateInstallHealthAndRecoveryRoundTrip(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	install(t, m, tx)
	if version(t, m) != "1.1.0" {
		t.Fatal("new version absent")
	}
	m = reopenHealthFixture(t, m, "1.1.0")
	expected, loadErr := m.Load()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if _, err := m.Healthy(t.Context(), expected, ""); err != nil {
		t.Fatal(err)
	}
	record, _ := m.Load()
	if record.Phase != "healthy" {
		t.Fatal(record)
	}
	os.MkdirAll(filepath.Join(m.StateDir, "workspace"), 0700)
	os.WriteFile(filepath.Join(m.StateDir, "settings.json"), []byte("after settings"), 0600)
	os.WriteFile(filepath.Join(m.StateDir, "workspace/session.json"), []byte("after session"), 0600)
	if err := m.Recover(context.Background(), tx.ID); err != nil {
		t.Fatal(err)
	}
	if version(t, m) != "1.0.0" {
		t.Fatal("previous version not restored")
	}
	data, _ := os.ReadFile(filepath.Join(m.StateDir, "settings.json"))
	if string(data) != "before settings" {
		t.Fatal(string(data))
	}
	var after []StateFile
	data, _ = os.ReadFile(filepath.Join(m.dir(tx.ID), "after-state.json"))
	json.Unmarshal(data, &after)
	if string(after[0].Data) != "after settings" {
		t.Fatal(after)
	}
	record, _ = m.Load()
	if record.Phase != "recovered" {
		t.Fatal(record)
	}
}
func TestTargetIsExclusiveAcrossDifferentStateDirectories(t *testing.T) {
	m := fixture(t)
	if second, err := Open(m.Target, t.TempDir(), m.Identity, m.Version, m.Architecture); err == nil {
		second.Close()
		t.Fatal("shared target has two update owners")
	}
}
func TestWrongVersionAndDownloadFailureKeepPreviousApplication(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		t.Run(map[bool]string{false: "download", true: "metadata"}[wrong], func(t *testing.T) {
			m := fixture(t)
			tx := prepare(t, m)
			_, err := m.Install(context.Background(), tx, func(ctx context.Context) error {
				if !wrong {
					return context.Canceled
				}
				return os.WriteFile(filepath.Join(m.Target, "version"), []byte("9.9.9"), 0600)
			})
			if err == nil || version(t, m) != "1.0.0" {
				t.Fatal(err)
			}
			record, _ := m.Load()
			if record.Phase != "failed" {
				t.Fatal(record)
			}
		})
	}
}
func TestFailedAutomaticRestoreKeepsRecoveryTransaction(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	copyBundle := m.copy
	m.copy = func(context.Context, string, string) error { return errors.New("disk unavailable") }
	_, err := m.Install(context.Background(), tx, func(context.Context) error {
		return os.WriteFile(filepath.Join(m.Target, "version"), []byte("9.9.9"), 0600)
	})
	if err == nil {
		t.Fatal("restore failure hidden")
	}
	record, _ := m.Load()
	if record.Phase != "recovery-failed" {
		t.Fatal(record)
	}
	if _, err := m.Prepare(context.Background(), "2.0.0", files()); err == nil {
		t.Fatal("unresolved bundle recovery allowed another update")
	}
	m.copy = copyBundle
	if err := m.Recover(context.Background(), tx.ID); err != nil {
		t.Fatal(err)
	}
	if version(t, m) != "1.0.0" {
		t.Fatal("previous bundle not recovered")
	}
}

func TestFinalJournalFailureRollsBackSwappedBundle(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	_, err := m.Install(context.Background(), tx, func(ctx context.Context) error {
		if err := os.WriteFile(filepath.Join(m.Target, "version"), []byte("1.1.0"), 0600); err != nil {
			return err
		}
		path := filepath.Join(m.root, "transaction.json")
		if err := os.Rename(path, path+".retained"); err != nil {
			return err
		}
		return os.Mkdir(path, 0700)
	})
	if err == nil || version(t, m) != "1.0.0" {
		t.Fatal("new bundle survived failed commit", err)
	}
	if _, err := os.Stat(m.Backup(tx)); err != nil {
		t.Fatal(err)
	}
}
func TestRecoveryFailureBlocksNextUpdateAndCanBeRetried(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	install(t, m, tx)
	os.MkdirAll(filepath.Join(m.StateDir, "workspace"), 0700)
	os.WriteFile(filepath.Join(m.StateDir, "settings.json"), []byte("after settings"), 0600)
	session := filepath.Join(m.StateDir, "workspace/session.json")
	os.WriteFile(session, []byte("after session"), 0600)
	copy := m.copy
	m.copy = func(ctx context.Context, from, to string) error {
		if err := copy(ctx, from, to); err != nil {
			return err
		}
		os.Remove(session)
		return os.Mkdir(session, 0700)
	}
	if err := m.Recover(context.Background(), tx.ID); err == nil {
		t.Fatal("state failure hidden")
	}
	record, _ := m.Load()
	if record.Phase != "recovery-failed" {
		t.Fatal(record)
	}
	if _, err := m.Prepare(context.Background(), "2.0.0", files()); err == nil {
		t.Fatal("unresolved recovery allowed another update")
	}
	m.copy = copy
	os.Remove(session)
	if err := m.Recover(context.Background(), tx.ID); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(session)
	if string(data) != "before session" {
		t.Fatal(string(data))
	}
	var after []StateFile
	data, _ = os.ReadFile(filepath.Join(m.dir(tx.ID), "after-state.json"))
	json.Unmarshal(data, &after)
	if string(after[1].Data) != "after session" {
		t.Fatal("retry replaced original after-state", after)
	}
}
func TestRecoveryRejectsLiveSessionAndWrongIdentity(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	os.MkdirAll(filepath.Join(m.StateDir, "workspace"), 0700)
	f, _ := os.OpenFile(filepath.Join(m.StateDir, "workspace/session.lock"), os.O_CREATE|os.O_RDWR, 0600)
	defer f.Close()
	if err := filelock.TryLock(f); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(context.Background(), tx.ID); err == nil || !strings.Contains(err.Error(), "quit all") {
		t.Fatal(err)
	}
	f.Close()
	if err := m.Recover(context.Background(), strings.Repeat("0", 32)); err == nil {
		t.Fatal("wrong recovery accepted")
	}
}
func TestStatePathsCannotEscapeBackupContract(t *testing.T) {
	m := fixture(t)
	if _, err := m.Prepare(context.Background(), "1.1.0", []StateFile{{Path: "../../repository/.git/config", Exists: true}}); err == nil {
		t.Fatal("unsafe state path accepted")
	}
}

func TestCatalogRecoveryPreservesBytesAndRejectsActiveWriter(t *testing.T) {
	m := fixture(t)
	before := []byte(`{"version":999,"future":"preserve exactly"}`)
	snapshot := append(files(), StateFile{Path: "catalog.json", Data: before, Exists: true})
	tx, err := m.Prepare(context.Background(), "1.1.0", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	install(t, m, tx)
	file := filepath.Join(m.StateDir, "catalog.json")
	after := []byte(`{"version":1000}`)
	if err := os.WriteFile(file, after, 0600); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(m.StateDir, "catalog.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := filelock.TryLock(lock); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(context.Background(), tx.ID); err == nil {
		t.Fatal("active catalog writer overwritten")
	}
	if got, _ := os.ReadFile(file); string(got) != string(after) {
		t.Fatal("failed recovery changed catalog")
	}
	lock.Close()
	if err := m.Recover(context.Background(), tx.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != string(before) {
		t.Fatal("catalog recovery changed original bytes")
	}
}

func TestUpdateKeepsLargeCollaborationExportSeparateFromRecovery(t *testing.T) {
	m := fixture(t)
	archiveBlock := strings.Repeat("x", 1<<20)
	snapshot := append(files(), StateFile{Path: "collaboration.json", Exists: true, WriteBackup: func(w io.Writer) error {
		for range MaxState/len(archiveBlock) + 1 {
			if _, err := io.WriteString(w, archiveBlock); err != nil {
				return err
			}
		}
		return nil
	}})
	tx, err := m.Prepare(t.Context(), "1.1.0", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	archived, err := os.Stat(filepath.Join(m.dir(tx.ID), "collaboration-backup.json"))
	if err != nil || archived.Size() <= MaxState || archived.Mode().Perm() != 0600 {
		t.Fatal("large collaboration backup not retained separately", err)
	}
	install(t, m, tx)
	path := filepath.Join(m.StateDir, "collaboration.json")
	live := []byte(`{"Version":2,"Revision":8,"Shards":{}}`)
	if err := os.WriteFile(path, live, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(t.Context(), tx.ID); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(live) {
		t.Fatal("app recovery overwrote live collaboration state", err)
	}
}
