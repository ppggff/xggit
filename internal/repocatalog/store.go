package repocatalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"xggit/internal/filelock"
)

const MaxBytes = 8 << 20

var ErrConflict = errors.New("catalog revision changed")

// Store is single-process/single-writer. Its lock is independent of the workspace
// lock, and must be closed before restarting an application instance.
type Store struct {
	mu           sync.Mutex
	path         string
	lock         *os.File
	value        Catalog
	closed       bool
	legacySchema []byte
}

type backupManifest struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "catalog.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = filelock.TryLock(f); err != nil {
		f.Close()
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "catalog.json"), lock: f, value: New()}
	data, err := readLimited(s.path, MaxBytes)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		// Existing files must carry their own schema/maps. Decoding into New()
		// would turn {} or null into a writable empty catalog.
		var loaded Catalog
		d := json.NewDecoder(bytes.NewReader(data))
		d.DisallowUnknownFields()
		err = d.Decode(&loaded)
		if err == nil {
			var extra any
			if d.Decode(&extra) != io.EOF {
				err = errors.New("trailing catalog data")
			}
		}
		if err == nil {
			if loaded.Version == 1 {
				s.legacySchema = append([]byte(nil), data...)
				loaded.Version = Version
			}
			err = loaded.Validate()
		}
		if err == nil && loaded.Revision == 0 {
			err = errors.New("missing catalog revision")
		}
		if err == nil {
			loaded.ensureCLINames()
			s.value = loaded
		}
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("catalog preserved: %w", err)
	}
	return s, nil
}

func readLimited(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("catalog input too large")
	}
	return data, err
}

func (s *Store) Snapshot() Catalog {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value.Clone()
}

// ResolveFirst tries the keys in order against a single catalog revision.
// Only the two IDs leave the lock. Callers that need entries or profiles
// together with their references must still use a detached Snapshot.
func (s *Store) ResolveFirst(keys ...string) (Reference, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range keys {
		if ref, ok := s.value.Resolve(key); ok {
			return ref, true
		}
	}
	return Reference{}, false
}

func (s *Store) Revision() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value.Revision
}

// Update commits the migration receipt and aliases together. Legacy backup bytes
// are written once before the first migration commit; source state is untouched.
// A callback must not perform external effects or retain the candidate pointer.
func (s *Store) Update(expected uint64, backups map[string][]byte, edit func(*Catalog) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("catalog store closed")
	}
	if expected != s.value.Revision {
		return ErrConflict
	}
	next := s.value.Clone()
	if err := edit(&next); err != nil {
		return err
	}
	// Revision belongs to the store, never to a mutation callback.
	next.Revision = s.value.Revision
	if err := next.Validate(); err != nil {
		return err
	}
	next.ensureCLINames()
	before, _ := json.Marshal(s.value)
	after, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if bytes.Equal(before, after) {
		return nil
	}
	if next.LegacyImported && !s.value.LegacyImported {
		if err := s.backup(backups); err != nil {
			return err
		}
	}
	next.Revision++
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > MaxBytes {
		return errors.New("catalog too large")
	}
	if len(s.legacySchema) > 0 {
		dir := filepath.Join(filepath.Dir(s.path), "schema-backups")
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		name := filepath.Join(dir, fmt.Sprintf("catalog-v1-%x.json", sha256.Sum256(s.legacySchema)))
		prior, e := readLimited(name, MaxBytes)
		if errors.Is(e, os.ErrNotExist) {
			e = atomicWrite(name, s.legacySchema)
		} else if e == nil && !bytes.Equal(prior, s.legacySchema) {
			e = errors.New("catalog schema backup mismatch")
		}
		if e != nil {
			return e
		}
	}
	if err = atomicWrite(s.path, data); err != nil {
		return err
	}
	s.value = next.Clone()
	s.legacySchema = nil
	return nil
}

func (s *Store) backup(files map[string][]byte) error {
	root := filepath.Dir(s.path)
	target := filepath.Join(root, "catalog-legacy-backup")
	if info, err := os.Stat(target); err == nil {
		if !info.IsDir() {
			return errors.New("catalog backup destination is not a directory")
		}
		data, err := readLimited(filepath.Join(target, "manifest.json"), 4096)
		if err != nil {
			return err
		}
		var manifest backupManifest
		if json.Unmarshal(data, &manifest) != nil || manifest.Version != 1 || manifest.Files == nil {
			return errors.New("invalid legacy backup manifest")
		}
		for name, hash := range manifest.Files {
			if name != "settings.json" && name != "session.json" {
				return errors.New("invalid legacy backup filename")
			}
			data, err := readLimited(filepath.Join(target, name), 32<<20)
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
				return errors.New("legacy backup integrity check failed")
			}
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir, err := os.MkdirTemp(root, ".catalog-backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	manifest := backupManifest{Version: 1, Files: map[string]string{}}
	for name, data := range files {
		if name != "settings.json" && name != "session.json" {
			return errors.New("unsupported legacy backup file")
		}
		if len(data) > 32<<20 {
			return errors.New("legacy backup too large")
		}
		if err = atomicWrite(filepath.Join(dir, name), data); err != nil {
			return err
		}
		manifest.Files[name] = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(dir, "manifest.json"), data); err != nil {
		return err
	}
	return os.Rename(dir, target)
}

func atomicWrite(name string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".catalog-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp, name)
	}
	return err
}

func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		s.lock.Close()
	}
}
