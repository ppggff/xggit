package operation

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// data is immutable once published. Pending and in-flight snapshots may
// still reference it after a later change, eviction, or Clear.
type encodedRecord struct {
	size int
	data []byte
}

func (s *Store) indexRecordLocked(r Record) {
	entry := encodedRecord{}
	if s.sink != nil && !s.sink.blocked {
		// Preserve literal arguments, including raw JSON near its size limit.
		// A failed encoding leaves a missing record, rejected by writeHistory.
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(r); err == nil {
			entry.data = bytes.TrimSuffix(b.Bytes(), []byte("\n"))
		}
	}
	// Retain the original HTML-escaped eviction budget. Only a record
	// containing literal HTML characters can differ from json.Marshal.
	entry.size = len(entry.data)
	if entry.data == nil || bytes.ContainsAny(entry.data, "<>&") {
		data, _ := json.Marshal(r)
		entry.size = len(data)
	}
	s.bytes += entry.size - s.encoded[r.ID].size
	s.encoded[r.ID] = entry
}

type persistence struct {
	dir        string
	lock       *os.File
	queue      chan [][]byte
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
	p := &persistence{dir: dir, lock: lock, queue: make(chan [][]byte, 1), stop: make(chan struct{}), done: make(chan struct{})}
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
			s.indexRecordLocked(r)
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
	entries := make([][]byte, len(s.entries))
	for i := range s.entries {
		entries[i] = s.encoded[s.entries[i].ID].data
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
	buffer := bufio.NewWriterSize(io.Discard, 64<<10)
	write := func(records [][]byte) {
		err := atomicWrite(p.dir, records, buffer)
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

// Stream the same compact v2 document without building a second full copy.
func writeHistory(w *bufio.Writer, records [][]byte) error {
	header := fmt.Sprintf(`{"Version":%d,"Records":[`, documentVersion)
	const end = "]}"

	size := len(header) + len(end) + max(0, len(records)-1)
	for _, record := range records {
		if len(record) == 0 {
			return errors.New("invalid encoded operation record")
		}
		size += len(record)
		if size > MaxBytes {
			return errors.New("operation history exceeds limit")
		}
	}
	// bufio.Writer retains the first write error and reports it on Flush.
	w.WriteString(header)
	for i, record := range records {
		if i > 0 {
			w.WriteByte(',')
		}
		w.Write(record)
	}
	w.WriteString(end)
	return w.Flush()
}

func atomicWrite(dir string, records [][]byte, buffer *bufio.Writer) error {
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
	buffer.Reset(temp)
	err = writeHistory(buffer, records)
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
