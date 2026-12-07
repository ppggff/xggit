package durablefile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// RenameSyncError means the replacement is visible, but its directory
// entry could not be confirmed durable. Recovery data must stay available.
type RenameSyncError struct{ Err error }

func (e *RenameSyncError) Error() string { return fmt.Sprintf("sync after replacement: %v", e.Err) }
func (e *RenameSyncError) Unwrap() error { return e.Err }

// Write closes and syncs a same-directory temporary file before replacing
// the target. If fixedTemp is empty, it creates a private temporary name.
func Write(path, fixedTemp string, data []byte) error {
	dir := filepath.Dir(path)
	var file *os.File
	var err error
	if fixedTemp == "" {
		file, err = os.CreateTemp(dir, ".checkpoint-*")
	} else {
		file, err = os.OpenFile(fixedTemp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	}
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = Replace(file.Name(), path); err != nil {
		return err
	}
	if err = SyncDir(dir); err != nil {
		return &RenameSyncError{Err: err}
	}
	return nil
}

// MkdirAll makes new directory entries durable from the first existing parent.
func MkdirAll(path string) error {
	path = filepath.Clean(path)
	if info, err := os.Stat(path); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", path)
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	parent := filepath.Dir(path)
	if parent == path {
		return fmt.Errorf("directory %s is unavailable", path)
	}
	if err := MkdirAll(parent); err != nil {
		return err
	}
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return SyncDir(parent)
}
