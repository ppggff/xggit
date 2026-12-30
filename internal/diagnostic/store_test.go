package diagnostic

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func archive(t *testing.T, s *Store) []Entry {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	entries, err := s.Archive(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}
func closeStore(t *testing.T, s *Store) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !s.Close(ctx) {
		t.Fatal("log drain timed out")
	}
}
func TestPersistenceRestartClearAndUnfinishedSpan(t *testing.T) {
	dir := t.TempDir()
	s := New()
	s.StartDisk(dir)
	ctx, finish := s.Begin(context.Background(), "/secret/path", "app", "load-history")
	_, gitDone := s.Begin(ctx, "/secret/path", "git", "log")
	gitDone("ok", 0)
	entries := archive(t, s)
	if len(entries) != 2 || entries[0].Result != "running" || entries[1].Parent != entries[0].ID || entries[1].Repository != entries[0].Repository {
		t.Fatal(entries)
	}
	// Clear must remove queued writes too. An old task cannot resurrect cleared logs.
	commitMaintenanceFixture(t, s, "all")
	_, newDone := s.Begin(context.Background(), "/secret/path", "app", "load-file")
	newDone("ok", 0)
	finish("ok", 0)
	entries = archive(t, s)
	if len(entries) != 1 || entries[0].Operation != "load-file" {
		t.Fatal(entries)
	}
	closeStore(t, s)
	fresh := New()
	fresh.StartDisk(dir)
	defer closeStore(t, fresh)
	entries = archive(t, fresh)
	if len(entries) != 1 || entries[0].Run == fresh.Run() || entries[0].Run != s.Run() {
		t.Fatal(entries)
	}
	b, _ := json.Marshal(entries)
	if strings.Contains(string(b), "secret") {
		t.Fatal("private path retained")
	}
}
func TestRotationBoundsAndTailRecovery(t *testing.T) {
	dir := t.TempDir()
	s := New()
	s.StartDisk(dir)
	for i := 0; i < 10000; i++ {
		_, done := s.Begin(context.Background(), "/repo", "app", "load-history")
		done("ok", 0)
		if i%200 == 199 {
			archive(t, s)
		}
	}
	closeStore(t, s)
	for _, name := range filenames {
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil || st.Size() > FileLimit || st.Mode().Perm() != 0600 {
			t.Fatal(name, st, err)
		}
	}
	path := filepath.Join(dir, "read-current.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("{\"incomplete\"")
	f.Close()
	entries, err := readArchive(dir)
	if err != nil || len(entries) == 0 || entries[len(entries)-1].ID != 10000 || entries[len(entries)-1].Result != "ok" {
		t.Fatal(len(entries), err)
	}
	if s.Status().Dropped != 0 {
		t.Fatal("unexpected queue loss")
	}
}
func TestDiskFailureDoesNotBlockMemoryAndArchiveIsSanitized(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "not-a-directory")
	if err := os.WriteFile(file, []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	s := New()
	s.StartDisk(filepath.Join(file, "logs"))
	_, done := s.Begin(context.Background(), "/secret", "app", "/secret/query")
	done("error", -1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := s.Archive(ctx); err == nil {
		t.Fatal("unreadable storage reported success")
	}
	if s.Status().Enabled || s.Status().Failure == "" || s.Snapshot()[0].Operation != "other" {
		t.Fatal(s.Status(), s.Snapshot())
	}
	closeStore(t, s)
	dir := t.TempDir()
	e := Entry{ID: 1, Run: s.Run(), Started: time.Now(), Repository: "repo-1", Kind: "app", Operation: "load-file", Result: "running"}
	good, _ := json.Marshal(e)
	e.Operation = "secret search"
	bad, _ := json.Marshal(e)
	if err := os.WriteFile(filepath.Join(dir, "read-current.jsonl"), append(append(good, '\n'), append(bad, '\n')...), 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := readArchive(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}
func TestQueueOverflowAndBoundedShutdown(t *testing.T) {
	s := New()
	// Hold the writer until after Close. Each span offers a start and a
	// completion. Let the queue fill up halfway through the next span.
	const complete, spans = 64, 74
	d := &diskSink{dir: t.TempDir(), queue: make(chan diskMessage, 2*complete+1), stop: make(chan struct{}), done: make(chan struct{})}
	d.failure.Store("")
	d.config.Store(s.config)
	s.sink = d
	for range spans {
		_, done := s.Begin(context.Background(), "", "app", "load-file")
		done("ok", 0)
	}
	if s.Status().Dropped != uint64(2*spans-cap(d.queue)) || len(s.Snapshot()) != spans || len(d.queue) != cap(d.queue) {
		t.Fatal(s.Status())
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if s.Close(ctx) {
		t.Fatal("blocked writer incorrectly drained")
	}
	_, done := s.Begin(context.Background(), "", "app", "load-file")
	done("ok", 0)
	// The caller stopped waiting. The detached writer must still finish
	// exactly the accepted prefix and release its budget before signalling done.
	d.writeLoop()
	if len(d.queue) != 0 || d.queuedBytes.Load() != 0 || d.failure.Load() != "" {
		t.Fatal("failed to drain the original queue", len(d.queue), d.queuedBytes.Load(), d.failure.Load())
	}
	entries, err := readArchive(d.dir)
	if err != nil || len(entries) != complete+1 {
		t.Fatal("unexpected archive after shutdown", len(entries), err)
	}
	for i, row := range entries {
		want := "ok"
		if i == complete {
			want = "running"
		}
		if row.ID != uint64(i+1) || row.Result != want {
			t.Fatal("lost or replayed a queued record", i, row.ID, row.Result)
		}
	}
}
func TestCompletionAfterVisibleRingEvictionAndShutdown(t *testing.T) {
	dir := t.TempDir()
	s := New()
	s.StartDisk(dir)
	_, done := s.Begin(context.Background(), "/repo", "app", "load-history")
	for i := 0; i < Capacity+1; i++ {
		_, f := s.Begin(context.Background(), "/repo", "git", "log")
		f("ok", 0)
		if i%200 == 199 {
			archive(t, s)
		}
	}
	done("ok", 0)
	entries := archive(t, s)
	if entries[0].Result != "ok" {
		t.Fatal(entries[0])
	}
	_, _ = s.Begin(context.Background(), "", "app", "load-file")
	closeStore(t, s)
	// Plain archive read observes graceful shutdown separately from interrupted runs.
	entries, err := readArchive(dir)
	if err != nil || entries[len(entries)-1].Result != "shutdown" {
		t.Fatal(entries, err)
	}
}
func TestRepositoryInheritance(t *testing.T) {
	s := New()
	ctx, _ := s.Begin(context.Background(), "/repo", "app", "preview-resource")
	_, done := s.Begin(ctx, "", "app", "preview-image")
	done("ok", 0)
	v := s.Snapshot()
	if v[0].Repository != v[1].Repository || v[1].Parent != v[0].ID {
		t.Fatal(fmt.Sprint(v))
	}
}

func TestLogDirectoryHasOneProcessWriter(t *testing.T) {
	dir := t.TempDir()
	s := New()
	s.StartDisk(dir)
	_, done := s.Begin(context.Background(), "/repo", "app", "load-file")
	done("ok", 0)
	_, running := s.Begin(context.Background(), "/repo", "app", "load-history")
	archive(t, s)
	path := filepath.Join(dir, "read-current.jsonl")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestDiagnosticLockHelper$")
	cmd.Env = append(os.Environ(), "XGGIT_DIAGNOSTIC_LOCK_FIXTURE="+dir)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatal("second process changed owner's logs", err)
	}
	running("ok", 0)
	closeStore(t, s)
	fresh := New()
	fresh.StartDisk(dir)
	archive(t, fresh)
	if !fresh.Status().Enabled {
		t.Fatal("lock not released", fresh.Status())
	}
	closeStore(t, fresh)
}
func TestDiagnosticLockHelper(t *testing.T) {
	dir := os.Getenv("XGGIT_DIAGNOSTIC_LOCK_FIXTURE")
	if dir == "" {
		t.Skip("subprocess only")
	}
	s := New()
	s.StartDisk(dir)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	entries, err := s.Archive(ctx)
	if err == nil || len(entries) != 0 || s.Status().Failure != "storage-in-use" {
		t.Fatal("non-owner imported foreign records", entries, err, s.Status())
	}
	scope, captureErr := s.CaptureMaintenance("all")
	if captureErr != nil {
		t.Fatal(captureErr)
	}
	if lease, prepareErr := scope.Prepare(ctx); prepareErr == nil {
		lease.Discard()
		t.Fatal("non-owner prepared mutation")
	}
	entries, err = s.Archive(ctx)
	if err == nil || len(entries) != 0 {
		t.Fatal("non-owner archive after clear", entries, err)
	}
	_, done := s.Begin(context.Background(), "", "app", "load-file")
	done("ok", 0)
	closeStore(t, s)
}
func TestRunningTaskSurvivesRingEvictionAndClearDropsQueuedRecords(t *testing.T) {
	s := New()
	dir := t.TempDir()
	s.StartDisk(dir)
	_, finish := s.Begin(context.Background(), "/repo", "app", "load-history")
	for i := 0; i < Capacity*2; i++ {
		_, done := s.Begin(context.Background(), "/repo", "git", "log")
		done("ok", 0)
	}
	found := false
	for _, e := range s.Snapshot() {
		if e.ID == 1 && e.Result == "running" {
			found = true
		}
	}
	if !found {
		t.Fatal("running task evicted")
	}
	commitMaintenanceFixture(t, s, "all")
	finish("ok", 0)
	if len(archive(t, s)) != 0 {
		t.Fatal("queued records resurrected after clear")
	}
	_, done := s.Begin(context.Background(), "/repo", "app", "load-file")
	done("ok", 0)
	if entries := archive(t, s); len(entries) != 1 || entries[0].Operation != "load-file" {
		t.Fatal(entries)
	}
	closeStore(t, s)
}
