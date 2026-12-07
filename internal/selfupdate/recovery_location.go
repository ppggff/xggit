package selfupdate

import (
	"crypto/sha256"
	"fmt"
	"os"
)

// RecoveryLocation is authority to validate one retained file, not an installed
// snapshot or an instruction to execute its script. UI receives Metadata only.
type RecoveryLocation struct {
	manager     *Manager
	transaction Transaction
	path        string
	info        os.FileInfo
	digest      [32]byte
}
type RecoveryMetadata struct {
	Target, Identity, TransactionID, Version, Path, SHA256 string
	Bytes                                                  int64
}

func RecoveryAvailable(t Transaction) bool {
	if t.ID == "" {
		return false
	}
	switch t.Phase {
	case "preparing", "installing", "staging", "staged", "installed", "healthy", "failed", "recovering", "recovery-failed":
		return true
	}
	return false
}
func (m *Manager) CaptureRecovery(expected Transaction) (RecoveryLocation, error) {
	if !RecoveryAvailable(expected) {
		return RecoveryLocation{}, fmt.Errorf("no retained recovery tool")
	}
	current, err := m.Load()
	if err != nil {
		return RecoveryLocation{}, err
	}
	if current != expected {
		return RecoveryLocation{}, fmt.Errorf("recovery transaction changed")
	}
	path := m.RecoveryScript(current)
	info, err := os.Lstat(path)
	if err != nil {
		return RecoveryLocation{}, err
	}
	if !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return RecoveryLocation{}, fmt.Errorf("recovery tool is not a regular executable file")
	}
	data, err := readLimited(path, 16<<10)
	if err != nil {
		return RecoveryLocation{}, err
	}
	return RecoveryLocation{manager: m, transaction: current, path: path, info: info, digest: sha256.Sum256(data)}, nil
}
func (r RecoveryLocation) Metadata() RecoveryMetadata {
	var size int64
	if r.info != nil {
		size = r.info.Size()
	}
	return RecoveryMetadata{Target: r.transaction.Target, Identity: r.transaction.Identity, TransactionID: r.transaction.ID, Version: r.transaction.Version, Path: r.path, SHA256: fmt.Sprintf("%x", r.digest), Bytes: size}
}
func (r RecoveryLocation) Validate() error {
	if r.manager == nil || r.info == nil {
		return fmt.Errorf("missing retained recovery location")
	}
	current, err := r.manager.Load()
	if err != nil {
		return err
	}
	if current != r.transaction {
		return fmt.Errorf("recovery transaction changed")
	}
	info, err := os.Lstat(r.path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !os.SameFile(r.info, info) || info.Size() != r.info.Size() || info.Mode() != r.info.Mode() || !info.ModTime().Equal(r.info.ModTime()) {
		return fmt.Errorf("retained recovery tool changed")
	}
	data, err := readLimited(r.path, 16<<10)
	if err != nil {
		return err
	}
	if sha256.Sum256(data) != r.digest {
		return fmt.Errorf("retained recovery tool contents changed")
	}
	return nil
}
