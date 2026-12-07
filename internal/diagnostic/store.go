// Package diagnostic stores bounded, content-free operation traces.
package diagnostic

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"sync"
	"time"
)

const Capacity = 500
const ArchiveCapacity = 2000

type Entry struct {
	ActionID   string `json:",omitempty"`
	ID         uint64
	Run        string
	Parent     uint64 `json:",omitempty"`
	Started    time.Time
	Duration   time.Duration
	Repository string
	Kind       string
	Operation  string
	Result     string
	ExitCode   int
	Detail     *Detail `json:",omitempty"`
}
type Store struct {
	maintenanceVersion uint64
	mu                 sync.Mutex
	next               uint64
	cleared            uint64
	run                string
	entries            []Entry
	repos              map[[32]byte]string
	active             map[uint64]Entry
	sink               *diskSink
	config             Config
	captureBytes       int
}
type parentKey struct{}
type parent struct {
	run  string
	id   uint64
	repo string
}

func New() *Store {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("cannot generate diagnostic session identifier")
	}
	return &Store{run: hex.EncodeToString(b[:]), repos: make(map[[32]byte]string), active: make(map[uint64]Entry), config: Defaults()}
}

var Default = New()

func (s *Store) Run() string { return s.run }

// Callers supply static operation names only. An allowlist also protects future
// instrumentation from accidentally using a path, query or error as a label.
var operations = map[string]bool{
	"sftp-read": true, "sftp-size": true, "sftp-submodule": true, "ssh-tools-read": true, "ssh-tools-size": true, "ssh-tools-submodule": true,
	"log": true, "rev-parse": true, "symbolic-ref": true, "hash-object": true, "for-each-ref": true, "worktree": true, "stash": true, "config": true, "ls-tree": true, "cat-file": true, "diff": true, "show": true, "status": true, "ls-files": true, "blame": true, "grep": true, "diff-tree": true, "rev-list": true, "merge-base": true, "show-ref": true, "capability-probe": true, "check-attr": true, "format-patch": true,
	"probe-ssh": true, "remote-resource": true, "probe-git": true, "session-start": true, "session-end": true, "choose-repository": true, "open-repository": true, "refresh-repository": true, "switch-worktree": true, "load-version-files": true, "open-fixed-file-page": true, "load-history": true, "load-commit": true, "file-statistics": true, "load-file": true, "load-tree": true, "filter-tree": true, "load-directory": true, "load-blame": true, "load-tags": true, "load-submodules": true, "load-ref-scope": true, "locate-commit": true, "search-code": true, "load-search-result": true, "restore-page": true, "replay-search": true, "generate-artifact": true, "export-file": true, "diagnostics-read": true, "prepare-log-maintenance": true, "preview-image": true, "preview-resource": true, "preview-mermaid": true, "other": true,
}

func validResult(result string) bool {
	switch result {
	case "running", "ok", "canceled", "timeout", "limit", "object-unavailable", "ssh-error", "git-not-found", "exit", "error", "interrupted", "shutdown", "unobserved":
		return true
	}
	return false
}
func (s *Store) repositoryLocked(path string) string {
	if path == "" {
		return "app"
	}
	key := sha256.Sum256([]byte(path))
	if token := s.repos[key]; token != "" {
		return token
	}
	if len(s.repos) >= Capacity {
		s.repos = make(map[[32]byte]string)
	}
	token := fmt.Sprintf("repo-%d", s.next+1)
	s.repos[key] = token
	return token
}
func (s *Store) Repository(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repos[sha256.Sum256([]byte(path))]
}
func (s *Store) Begin(ctx context.Context, path, kind, operation string) (context.Context, func(string, int)) {
	ctx, done := s.BeginDetail(ctx, path, kind, operation, nil)
	return ctx, func(result string, code int) { done(result, code, nil) }
}
func (s *Store) BeginDetail(ctx context.Context, path, kind, operation string, initial *Detail) (context.Context, func(string, int, *Detail)) {
	if !operations[operation] {
		operation = "other"
	}
	if kind != "git" {
		kind = "app"
	}
	s.mu.Lock()
	if s.config.Level == "off" {
		s.mu.Unlock()
		return ctx, func(string, int, *Detail) {}
	}
	repo := s.repositoryLocked(path)
	if p, ok := ctx.Value(parentKey{}).(parent); ok && path == "" && p.run == s.run {
		repo = p.repo
	}
	s.next++
	e := Entry{ID: s.next, Run: s.run, Started: time.Now(), Repository: repo, Kind: kind, Operation: operation, Result: "running", ExitCode: -1}
	if id, ok := ctx.Value(actionKey{}).(string); ok && len(id) <= 80 {
		e.ActionID = id
	}
	if p, ok := ctx.Value(parentKey{}).(parent); ok && p.run == s.run {
		e.Parent = p.id
	}
	if s.config.Detailed() {
		e.Detail = cloneDetail(initial)
	}
	if len(s.entries) == Capacity {
		copy(s.entries, s.entries[1:])
		s.entries = s.entries[:Capacity-1]
	}
	if len(s.active) >= Capacity {
		var oldest uint64
		for id := range s.active {
			if oldest == 0 || id < oldest {
				oldest = id
			}
		}
		delete(s.active, oldest)
	}
	s.active[e.ID] = e
	if s.config.permits(e) {
		s.entries = append(s.entries, e)
	}
	s.trimDetailsLocked()
	s.emitLocked(e)
	s.mu.Unlock()
	var once sync.Once
	return context.WithValue(ctx, parentKey{}, parent{s.run, e.ID, e.Repository}), func(result string, code int, detail *Detail) {
		once.Do(func() {
			if !validResult(result) {
				result = "error"
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			// Finish may have aged out of the visible ring but is still required on disk.
			// A clear changes the generation so late completion cannot resurrect old data.
			delete(s.active, e.ID)
			if s.config.Detailed() {
				e.Detail = cloneDetail(detail)
			} else {
				e.Detail = nil
			}
			e.Duration = time.Since(e.Started)
			e.Result = result
			e.ExitCode = code
			found := false
			for i := len(s.entries) - 1; i >= 0; i-- {
				if s.entries[i].ID == e.ID {
					found = true
					if s.config.permits(e) {
						s.entries[i] = e
					} else {
						s.entries = append(s.entries[:i], s.entries[i+1:]...)
					}
					break
				}
			}
			if !found && e.ID > s.cleared && s.config.permits(e) {
				if len(s.entries) == Capacity {
					s.entries = s.entries[1:]
				}
				s.entries = append(s.entries, e)
			}
			s.trimDetailsLocked()
			if e.ID > s.cleared {
				s.emitLocked(e)
			}
		})
	}
}
func (s *Store) Snapshot() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// Callers own s.mu; export admission captures policy/cut and this exact memory
// snapshot in the same critical section. Active spans may outlive ring entries.
func (s *Store) snapshotLocked() []Entry {
	out := append([]Entry(nil), s.entries...)
	seen := make(map[uint64]bool, len(out))
	for _, e := range out {
		seen[e.ID] = true
	}
	for id, e := range s.active {
		if !seen[id] {
			out = append(out, e)
		}
	}
	for i := range out {
		out[i].Detail = cloneDetail(out[i].Detail)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (s *Store) emitLocked(e Entry) {
	if s.sink != nil && s.config.Save && s.config.permits(e) {
		s.sink.offer(diskMessage{entry: e, epoch: s.sink.epoch.Load(), generation: s.sink.generation.Load()})
	}
}
