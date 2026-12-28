package sessionstate

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

// BackupLegacy writes the exact old bytes once. Never replace a
// conflicting backup or acknowledge one before sync and rename.
func BackupLegacy(root string, legacy []byte) error {
	if len(legacy) == 0 {
		return nil
	}
	dir := filepath.Join(root, "schema-backups")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	name := filepath.Join(dir, fmt.Sprintf("session-v1-%x.json", sha256.Sum256(legacy)))
	if data, err := os.ReadFile(name); err == nil {
		if !bytes.Equal(data, legacy) {
			return fmt.Errorf("会话版本备份不匹配")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(dir, ".session-migration-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(legacy)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), name)
	}
	return err
}
