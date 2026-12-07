// Package operation retains logical user actions independently of diagnostic logs.
// Records describe intent and outcome; they are not executable undo commands.
package operation

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

const Capacity = 500
const MaxBytes = 4 << 20
const MaxStateBytes = 32 << 10

type Task struct {
	Kind, Run string
	ID        uint64
	Result    string
}
type CommandInfo struct {
	ParentRequestID    string `json:",omitempty"`
	RootRequestID      string `json:",omitempty"`
	StepID             string `json:",omitempty"`
	DefinitionRevision uint64 `json:",omitempty"`
	ID                 string
	Source             string
	RequestID          string
	Arguments          json.RawMessage
	BeforeRevision     uint64
}
type Record struct {
	Receipts                                     *ReceiptHistory `json:",omitempty"`
	Command                                      *CommandInfo    `json:",omitempty"`
	Version                                      int
	ID, Kind, Target, Repository, RepositoryPath string
	Started, Finished                            time.Time
	Status                                       string
	Before, After                                json.RawMessage
	AfterApplied                                 bool
	StateOmitted                                 bool
	Tasks                                        []Task
	TaskOverflow                                 bool
}
type Store struct {
	mu       sync.Mutex
	run      string
	next     uint64
	revision uint64
	entries  []Record
	sizes    map[string]int
	bytes    int
	enabled  bool
	sink     *persistence
	failure  string
}

func Token() string {
	var data [12]byte
	if _, err := rand.Read(data[:]); err != nil {
		panic("cannot create operation identity")
	}
	return hex.EncodeToString(data[:])
}
func New() *Store                        { return &Store{run: Token(), sizes: make(map[string]int), enabled: true} }
func (s *Store) SetEnabled(enabled bool) { s.mu.Lock(); s.enabled = enabled; s.mu.Unlock() }
func (s *Store) Enabled() bool           { s.mu.Lock(); defer s.mu.Unlock(); return s.enabled }
func clone(r Record) Record {
	r.Receipts = cloneReceipts(r.Receipts)
	if r.Command != nil {
		cmd := *r.Command
		cmd.Arguments = append(json.RawMessage(nil), cmd.Arguments...)
		r.Command = &cmd
	}
	r.Before = append(json.RawMessage(nil), r.Before...)
	r.After = append(json.RawMessage(nil), r.After...)
	r.Tasks = append([]Task(nil), r.Tasks...)
	return r
}
func state(data []byte) (json.RawMessage, bool) {
	if len(data) == 0 {
		return nil, false
	}
	if len(data) > MaxStateBytes || !json.Valid(data) {
		return nil, true
	}
	return append(json.RawMessage(nil), data...), false
}
func shorten(s string) string {
	if len(s) > 4096 {
		return s[:4096]
	}
	return s
}
func (s *Store) Begin(kind, target, repo, path string, before []byte) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.enabled {
		return ""
	}
	s.next++
	data, omitted := state(before)
	r := Record{Version: 1, ID: fmt.Sprintf("%s-%d", s.run, s.next), Kind: shorten(kind), Target: shorten(target), Repository: shorten(repo), RepositoryPath: shorten(path), Started: time.Now(), Status: "running", Before: data, StateOmitted: omitted}
	s.entries = append(s.entries, r)
	s.changedLocked(r.ID)
	return r.ID
}
func (s *Store) Task(id, kind, run string, traceID uint64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.entries {
		r := &s.entries[i]
		if r.ID != id {
			continue
		}
		if len(r.Tasks) >= 64 {
			r.TaskOverflow = true
			s.changedLocked(id)
			return -1
		}
		r.Tasks = append(r.Tasks, Task{Kind: shorten(kind), Run: shorten(run), ID: traceID, Result: "running"})
		index := len(r.Tasks) - 1
		s.changedLocked(id)
		return index
	}
	return -1
}
func (s *Store) TaskResult(id string, index int, result string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.entries {
		r := &s.entries[i]
		if r.ID == id && index >= 0 && index < len(r.Tasks) {
			r.Tasks[index].Result = result
			s.changedLocked(id)
			return
		}
	}
}
func (s *Store) Finish(id, status string, after []byte, applied bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch status {
	case "succeeded", "failed", "partial", "canceled", "interrupted":
	default:
		status = "failed"
	}
	for i := range s.entries {
		r := &s.entries[i]
		if r.ID != id || r.Status != "running" {
			continue
		}
		data, omitted := state(after)
		r.After = data
		r.StateOmitted = r.StateOmitted || omitted
		r.AfterApplied = applied
		if status == "canceled" {
			for i := range r.Tasks {
				if r.Tasks[i].Result == "running" {
					r.Tasks[i].Result = "canceled"
				}
			}
		}
		r.Status = status
		r.Finished = time.Now()
		s.changedLocked(id)
		return
	}
}
func (s *Store) changedLocked(ids ...string) {
	s.revision++
	changed := make(map[string]bool, len(ids))
	for _, id := range ids {
		changed[id] = true
	}
	for _, r := range s.entries {
		if changed[r.ID] {
			data, _ := json.Marshal(r)
			s.bytes += len(data) - s.sizes[r.ID]
			s.sizes[r.ID] = len(data)
		}
	}
	for len(s.entries) > Capacity || s.bytes > MaxBytes-1024 {
		r := s.entries[0]
		s.bytes -= s.sizes[r.ID]
		delete(s.sizes, r.ID)
		copy(s.entries, s.entries[1:])
		s.entries = s.entries[:len(s.entries)-1]
	}
	s.persistLocked()
}
func (s *Store) Snapshot() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Record, len(s.entries))
	for i, r := range s.entries {
		out[i] = clone(r)
		out[i].Receipts = s.receiptProjectionLocked(r)
	}
	return out
}
func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revision++
	s.entries = nil
	s.sizes = make(map[string]int)
	s.bytes = 0
	if s.sink != nil {
		s.failure = ""
		s.sink.blocked = false
	}
	s.persistLocked()
}
func (s *Store) Status() string { s.mu.Lock(); defer s.mu.Unlock(); return s.failure }

func (s *Store) Revision() uint64 { s.mu.Lock(); defer s.mu.Unlock(); return s.revision }

// Metadata does not clone retained state payloads. Closed history panels can
// expose their status without copying the bounded record store every frame.
func (s *Store) Metadata() (revision uint64, count int, enabled bool, failure string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revision, len(s.entries), s.enabled, s.failure
}

func (s *Store) Repository(id, label, path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.entries {
		r := &s.entries[i]
		if r.ID == id {
			r.Repository = shorten(label)
			r.RepositoryPath = shorten(path)
			s.changedLocked(id)
			return
		}
	}
}

func (s *Store) Command(id, command, source, request string, args json.RawMessage, revision uint64) {
	if id == "" || len(command) > 128 || len(source) > 32 || len(request) > 80 || len(args) > 16<<10 || len(args) > 0 && !json.Valid(args) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.entries {
		if s.entries[i].ID == id {
			s.entries[i].Command = &CommandInfo{ID: shorten(command), Source: shorten(source), RequestID: shorten(request), Arguments: append(json.RawMessage(nil), args...), BeforeRevision: revision}
			s.changedLocked(id)
			return
		}
	}
}

// Relation metadata describes the actual admitted call tree, never a replay or
// an inverse payload. Missing/evicted/disabled records do not affect execution.
func (s *Store) LinkCommand(id, parent, root, step string, revision uint64) {
	if id == "" || len(parent) > 80 || len(root) > 80 || len(step) > 80 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.entries {
		if s.entries[i].ID == id && s.entries[i].Command != nil {
			c := s.entries[i].Command
			c.ParentRequestID, c.RootRequestID, c.StepID, c.DefinitionRevision = parent, root, step, revision
			s.changedLocked(id)
			return
		}
	}
}
