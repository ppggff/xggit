package selfupdate

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryLocationRetainsExactJournalAndTool(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	location, err := m.CaptureRecovery(tx)
	if err != nil {
		t.Fatal(err)
	}
	fact := location.Metadata()
	data, err := os.ReadFile(m.RecoveryScript(tx))
	if err != nil {
		t.Fatal(err)
	}
	if fact.Target != m.Target || fact.Identity != m.Identity || fact.TransactionID != tx.ID || fact.Version != tx.Version || fact.Path != m.RecoveryScript(tx) || fact.Bytes != int64(len(data)) || fact.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal(fact)
	}
	fact.Path = "mutated copy"
	if err := location.Validate(); err != nil || location.Metadata().Path != m.RecoveryScript(tx) {
		t.Fatal("metadata changed capability", err)
	}
	if err := os.WriteFile(filepath.Join(m.Target, "version"), []byte("still original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := location.Validate(); err != nil {
		t.Fatal("unrelated app content changed recovery location", err)
	}
	if _, err := m.CaptureRecovery(Transaction{}); err == nil {
		t.Fatal("empty journal captured")
	}
	if err := (RecoveryLocation{}).Validate(); err == nil {
		t.Fatal("empty location validated")
	}
}

func TestRecoveryLocationRejectsChangedJournalOrFile(t *testing.T) {
	for _, mode := range []string{"journal", "missing", "replace", "symlink", "mode", "contents"} {
		t.Run(mode, func(t *testing.T) {
			m := fixture(t)
			tx := prepare(t, m)
			location, err := m.CaptureRecovery(tx)
			if err != nil {
				t.Fatal(err)
			}
			path := m.RecoveryScript(tx)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "journal":
				tx.Phase = "failed"
				tx.Error = "a different saved fact"
				err = m.save(tx)
			case "missing":
				err = os.Remove(path)
			case "replace":
				var b []byte
				b, err = os.ReadFile(path)
				if err == nil {
					err = os.Rename(path, path+".old")
				}
				if err == nil {
					err = os.WriteFile(path, b, info.Mode())
				}
			case "symlink":
				err = os.Rename(path, path+".old")
				if err == nil {
					err = os.Symlink(path+".old", path)
				}
			case "mode":
				err = os.Chmod(path, 0600)
			case "contents":
				var b []byte
				b, err = os.ReadFile(path)
				if err == nil {
					b[len(b)-1] ^= 1
					err = os.WriteFile(path, b, info.Mode())
				}
				if err == nil {
					err = os.Chtimes(path, info.ModTime(), info.ModTime())
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := location.Validate(); err == nil {
				t.Fatal("changed original location validated")
			}
			if mode == "journal" || mode == "missing" || mode == "symlink" || mode == "mode" {
				if _, err := m.CaptureRecovery(location.transaction); err == nil {
					t.Fatal("invalid retained tool recaptured")
				}
			}
		})
	}
}
