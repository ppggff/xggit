// Package commanddefs stores user-authored definitions, never execution state.
package commanddefs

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

const Version = 1
const MaxBytes = 2 << 20
const MaxRecords = 128
const MaxRecordBytes = 64 << 10

type Document struct {
	Version int               `json:"version"`
	Records []json.RawMessage `json:"records"`
}

// Store holds an independent writer lock. Existing unsupported/corrupt files
// are never initialized over. Unknown individual records stay opaque.
type Store struct {
	mu      sync.Mutex
	path    string
	lock    *os.File
	records []json.RawMessage
	key     string
	closed  bool
}

func key(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func clone(records []json.RawMessage) []json.RawMessage {
	out := make([]json.RawMessage, len(records))
	for i, r := range records {
		out[i] = bytes.Clone(r)
	}
	return out
}
func read(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if len(data) > MaxBytes {
		return nil, errors.New("definition document exceeds limit")
	}
	return data, e
}
func validateRecords(records []json.RawMessage) error {
	if records == nil || len(records) > MaxRecords {
		return errors.New("invalid definition record count")
	}
	for _, r := range records {
		if len(r) > MaxRecordBytes || !json.Valid(r) {
			return errors.New("invalid definition record size or JSON")
		}
	}
	return nil
}
func Open(dir string) (*Store, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(filepath.Join(dir, "definitions.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = filelock.TryLock(f); e != nil {
		f.Close()
		return nil, e
	}
	s := &Store{path: filepath.Join(dir, "definitions.json"), lock: f, records: []json.RawMessage{}}
	data, e := read(s.path)
	if errors.Is(e, os.ErrNotExist) {
		s.key = "missing"
		return s, nil
	}
	if e == nil {
		var doc Document
		d := json.NewDecoder(bytes.NewReader(data))
		d.DisallowUnknownFields()
		e = d.Decode(&doc)
		if e == nil && d.Decode(&struct{}{}) != io.EOF {
			e = errors.New("trailing definition data")
		}
		if e == nil && doc.Version != Version {
			e = errors.New("unsupported definition document version")
		}
		if e == nil {
			e = validateRecords(doc.Records)
		}
		if e == nil {
			s.records = clone(doc.Records)
			s.key = key(data)
			return s, nil
		}
	}
	f.Close()
	return nil, fmt.Errorf("definition document preserved: %w", e)
}
func (s *Store) Snapshot() ([]json.RawMessage, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.records), s.key
}

// Replace is synchronous and atomic. Callers validate semantic candidates first;
// an external edit or failed rename leaves the live snapshot and original intact.
func (s *Store) Replace(expected string, records []json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("definition store closed")
	}
	if expected != s.key {
		return errors.New("definition collection changed")
	}
	if e := validateRecords(records); e != nil {
		return e
	}
	current, e := read(s.path)
	diskKey := key(current)
	if errors.Is(e, os.ErrNotExist) {
		diskKey = "missing"
		e = nil
	}
	if e != nil {
		return e
	}
	if diskKey != s.key {
		return errors.New("definition file changed outside the application")
	}
	data, e := json.MarshalIndent(Document{Version, records}, "", "  ")
	if e != nil {
		return e
	}
	data = append(data, '\n')
	if len(data) > MaxBytes {
		return errors.New("definition document exceeds limit")
	}
	if e = atomicWrite(s.path, data, func() error {
		body, err := read(s.path)
		observed := key(body)
		if errors.Is(err, os.ErrNotExist) {
			observed = "missing"
			err = nil
		}
		if err != nil {
			return err
		}
		if observed != s.key {
			return errors.New("definition file changed outside the application")
		}
		return nil
	}); e != nil {
		return e
	}
	s.records = clone(records)
	s.key = key(data)
	return nil
}
func atomicWrite(name string, data []byte, check func() error) error {
	f, e := os.CreateTemp(filepath.Dir(name), ".definitions-*")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(data)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e == nil {
		e = check()
	}
	if e == nil {
		e = os.Rename(tmp, name)
	}
	return e
}
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		s.lock.Close()
	}
}
