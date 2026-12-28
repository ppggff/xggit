package sessionstate

import (
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBackupLegacyNeverReplacesConflicts(t *testing.T) {
	root := t.TempDir()
	data := []byte("  old\r\n")
	if err := BackupLegacy(root, nil); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := BackupLegacy(root, data); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(root, "schema-backups")
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != fmt.Sprintf("session-v1-%x.json", sha256.Sum256(data)) {
		t.Fatal(files, err)
	}
	name := filepath.Join(dir, files[0].Name())
	if b, err := os.ReadFile(name); err != nil || string(b) != string(data) {
		t.Fatal(err, string(b))
	}
	if err := os.WriteFile(name, []byte("conflict"), 0600); err != nil {
		t.Fatal(err)
	}
	if BackupLegacy(root, data) == nil || BackupLegacy(name, data) == nil {
		t.Fatal("bad backup accepted")
	}
	if b, err := os.ReadFile(name); err != nil || string(b) != "conflict" {
		t.Fatal(err, string(b))
	}
}
func TestWindowStoreKeepsPreviousOnFailure(t *testing.T) {
	root := t.TempDir()
	st := Window[float64](root)
	if v, err := st.LoadWindowStates(); err != nil || v != nil {
		t.Fatal(v, err)
	}
	if err := st.SaveWindowStates(map[string]float64{"x": 42}); err != nil {
		t.Fatal(err)
	}
	if st.SaveWindowStates(map[string]float64{"x": math.NaN()}) == nil {
		t.Fatal("bad data")
	}
	if v, err := st.LoadWindowStates(); err != nil || v["x"] != 42 {
		t.Fatal(v, err)
	}
	path := filepath.Join(root, "window.json")
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadWindowStates(); err == nil {
		t.Fatal("invalid json")
	}
	blocked := Window[int](path)
	if blocked.SaveWindowStates(nil) == nil {
		t.Fatal("bad parent")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadWindowStates(); err == nil {
		t.Fatal("directory read")
	}
	if st.SaveWindowStates(nil) == nil {
		t.Fatal("cannot replace directory")
	}
}
