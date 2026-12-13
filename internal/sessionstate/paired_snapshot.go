package sessionstate

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"xggit/internal/durablefile"
)

// Paired snapshots are declarative recovery data, never commands. A workspace
// candidate is installed only when the other file proves that its corresponding
// value actually reached disk. A newer workspace always wins over the candidate.
type pairedSnapshot struct {
	Version                               int
	Before, SettingsBefore, SettingsAfter [32]byte
	Snapshot                              json.RawMessage
}

func (s *Store) pairedPath() string {
	return filepath.Join(filepath.Dir(s.path), "paired-snapshot.json")
}

// PreparePairedSnapshot first flushes the exact currently published workspace.
// Its candidate remains private until the external file matches settingsAfter.
func (s *Store) PreparePairedSnapshot(before, after, settingsBefore, settingsAfter []byte) error {
	if len(after) > MaxBytes || !json.Valid(after) {
		return errors.New("invalid paired workspace candidate")
	}
	if err := s.Save(before); err != nil {
		return err
	}
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("session store closed")
	}
	path := s.pairedPath()
	if _, err := os.Lstat(path); err == nil {
		return errors.New("pending paired snapshot requires recovery")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// MarshalWrite consumes the candidate synchronously. Only the
	// independent envelope bytes are passed to the durable writer.
	v := pairedSnapshot{Version: 1, Before: sha256.Sum256(before), SettingsBefore: sha256.Sum256(settingsBefore), SettingsAfter: sha256.Sum256(settingsAfter), Snapshot: after}
	if v.SettingsBefore == v.SettingsAfter {
		return errors.New("paired preference value did not change")
	}
	var data bytes.Buffer
	data.Grow(len(after) + 1024)
	if err := jsonv2.MarshalWrite(&data, v, json.DefaultOptionsV1()); err != nil {
		return err
	}
	return durablefile.Write(path, "", data.Bytes())
}

func (s *Store) HasPairedSnapshot() bool {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	_, err := os.Lstat(s.pairedPath())
	return !errors.Is(err, os.ErrNotExist)
}

// ClearPairedSnapshot follows a durable workspace save or a settings failure
// before replacement. Retry a failed removal sync even if the file is gone.
func (s *Store) ClearPairedSnapshot() error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	return s.clearPairedSnapshot()
}
func (s *Store) clearPairedSnapshot() error {
	err := os.Remove(s.pairedPath())
	if err == nil {
		s.pairedRemovalPending = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if s.pairedRemovalPending {
		if err := durablefile.SyncDir(filepath.Dir(s.path)); err != nil {
			return err
		}
		s.pairedRemovalPending = false
	}
	return nil
}

// RecoverPairedSnapshot returns detached bytes for the snapshot installer. It
// does not write preferences, run Git, resume a job or execute a user intention.
// The caller retains the journal until a normal workspace Save has succeeded.
func (s *Store) RecoverPairedSnapshot(workspace, settings []byte) ([]byte, bool, error) {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	f, err := os.Open(s.pairedPath())
	if errors.Is(err, os.ErrNotExist) {
		return workspace, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	data, err := readCheckpoint(f, MaxBytes+4096)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, false, err
	}
	if len(data) > MaxBytes+4096 {
		return nil, false, errors.New("paired snapshot too large")
	}
	var v pairedSnapshot
	if err = json.Unmarshal(data, &v); err != nil || v.Version != 1 || len(v.Snapshot) > MaxBytes || !json.Valid(v.Snapshot) || v.SettingsBefore == v.SettingsAfter {
		return nil, false, errors.New("invalid paired snapshot; original files retained")
	}
	if sha256.Sum256(workspace) != v.Before {
		// A previous process may have replaced the workspace immediately
		// before exiting. Confirm that entry before removing its recovery data.
		if err := durablefile.SyncDir(filepath.Dir(s.path)); err != nil {
			return nil, false, err
		}
		return workspace, false, s.clearPairedSnapshot()
	}
	switch sha256.Sum256(settings) {
	case v.SettingsAfter:
		// RawMessage.UnmarshalJSON has already detached the candidate from data.
		return v.Snapshot, true, nil
	case v.SettingsBefore:
		return workspace, false, s.clearPairedSnapshot()
	default:
		return nil, false, fmt.Errorf("paired preference snapshot no longer matches; original files retained")
	}
}
