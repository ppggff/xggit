package operation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"xggit/internal/filelock"
)

type document struct {
	Version int
	Records []Record
}

const documentVersion = 2

type persistence struct {
	dir        string
	lock       *os.File
	queue      chan []Record
	stop, done chan struct{}
	blocked    bool
}

func Open(dir string) *Store {
	s := New()
	if dir == "" {
		return s
	}
	if os.MkdirAll(dir, 0700) != nil {
		s.failure = "storage-unavailable"
		return s
	}
	lockPath := filepath.Join(dir, ".writer.lock")
	if !regular(lockPath) {
		s.failure = "storage-unavailable"
		return s
	}
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		s.failure = "storage-unavailable"
		return s
	}
	if filelock.TryLock(lock) != nil {
		lock.Close()
		s.failure = "storage-in-use"
		return s
	}
	p := &persistence{dir: dir, lock: lock, queue: make(chan []Record, 1), stop: make(chan struct{}), done: make(chan struct{})}
	if entries, e := os.ReadDir(dir); e == nil {
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".history-") && entry.Type().IsRegular() {
				_ = os.Remove(filepath.Join(dir, entry.Name()))
			}
		}
	}
	s.sink = p
	records, err := read(dir)
	if err != nil {
		s.failure = "read-failed"
		p.blocked = true
	} else {
		for _, r := range records {
			if r.Status == "running" {
				r.Status = "interrupted"
				r.Finished = time.Time{}
				for i := range r.Tasks {
					if r.Tasks[i].Result == "running" {
						r.Tasks[i].Result = "interrupted"
					}
				}
			}
			s.entries = append(s.entries, r)
			data, _ := json.Marshal(r)
			s.sizes[r.ID] = len(data)
			s.bytes += len(data)
		}
	}
	go s.writeLoop(p)
	return s
}
func regular(path string) bool {
	st, err := os.Lstat(path)
	return os.IsNotExist(err) || err == nil && st.Mode().IsRegular()
}
func read(dir string) ([]Record, error) {
	path := filepath.Join(dir, "history.json")
	if !regular(path) {
		return nil, errors.New("invalid operation history file")
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil || len(data) > MaxBytes {
		return nil, errors.New("operation history exceeds limit")
	}
	var doc document
	if json.Unmarshal(data, &doc) != nil || doc.Version != 1 && doc.Version != documentVersion || len(doc.Records) > Capacity {
		return nil, errors.New("invalid operation history")
	}
	seen := map[string]bool{}
	executions := map[string]bool{}
	for i, r := range doc.Records {
		if doc.Version == 1 && r.Receipts != nil || validateReceipts(r.Receipts) != nil {
			return nil, errors.New("invalid operation receipts")
		}
		if r.Receipts != nil {
			for _, e := range r.Receipts.Executions {
				if executions[e.ID] {
					return nil, errors.New("duplicate receipt execution identity")
				}
				executions[e.ID] = true
			}
		}
		// Older UI definitions omitted action kinds for these two commands.
		// Normalize metadata only; unknown blank kinds remain protected below.
		if r.Kind == "" && r.Command != nil {
			switch r.Command.ID {
			case "commands.output":
				r.Kind = "layout"
			case "activity.panel":
				r.Kind = "open-panel"
			}
			doc.Records[i].Kind = r.Kind
		}
		if seen[r.ID] || r.Started.IsZero() || r.Kind == "" {
			return nil, errors.New("invalid or duplicate operation identity")
		}
		seen[r.ID] = true
		switch r.Status {
		case "running", "succeeded", "failed", "partial", "canceled", "interrupted":
		default:
			return nil, errors.New("invalid operation status")
		}
		if c := r.Command; c != nil && (len(c.ID) > 128 || len(c.Source) > 32 || len(c.RequestID) > 80 || len(c.Arguments) > 16<<10 || len(c.Arguments) > 0 && !json.Valid(c.Arguments)) {
			return nil, errors.New("invalid command metadata")
		}
		if c := r.Command; c != nil && (len(c.ParentRequestID) > 80 || len(c.RootRequestID) > 80 || len(c.StepID) > 80) {
			return nil, errors.New("invalid command relation")
		}
		if r.Version != 1 || r.ID == "" || len(r.ID) > 80 || len(r.Tasks) > 64 || len(r.Before) > MaxStateBytes || len(r.After) > MaxStateBytes {
			return nil, errors.New("invalid operation record")
		}
	}
	return doc.Records, nil
}
func (s *Store) persistLocked() {
	if s.sink == nil || s.sink.blocked {
		return
	}
	entries := make([]Record, len(s.entries))
	for i, r := range s.entries {
		entries[i] = clone(r)
	}
	select {
	case s.sink.queue <- entries:
	default:
		select {
		case <-s.sink.queue:
		default:
		}
		s.sink.queue <- entries
	}
}
func (s *Store) writeLoop(p *persistence) {
	defer close(p.done)
	defer p.lock.Close()
	write := func(records []Record) {
		var buffer bytes.Buffer
		encoder := json.NewEncoder(&buffer)
		encoder.SetEscapeHTML(false)
		err := encoder.Encode(document{Version: documentVersion, Records: records})
		data := bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))
		if err == nil && len(data) > MaxBytes {
			err = errors.New("operation history exceeds limit")
		}
		if err == nil {
			err = atomicWrite(p.dir, data)
		}
		s.mu.Lock()
		if err != nil {
			s.failure = "write-failed"
		} else {
			s.failure = ""
		}
		s.mu.Unlock()
	}
	for {
		select {
		case records := <-p.queue:
			write(records)
		case <-p.stop:
			for {
				select {
				case records := <-p.queue:
					write(records)
				default:
					return
				}
			}
		}
	}
}
func atomicWrite(dir string, data []byte) error {
	path := filepath.Join(dir, "history.json")
	if !regular(path) {
		return errors.New("invalid history file")
	}
	temp, err := os.CreateTemp(dir, ".history-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	_, err = temp.Write(data)
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	return err
}
func (s *Store) Close(ctx context.Context) bool {
	s.mu.Lock()
	p := s.sink
	if p == nil {
		s.mu.Unlock()
		return true
	}
	s.sink = nil
	close(p.stop)
	s.mu.Unlock()
	select {
	case <-p.done:
		return true
	case <-ctx.Done():
		return false
	}
}
