package diagnostic

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLevelsSavingAndRuntimePolicy(t *testing.T) {
	s := New()
	dir := t.TempDir()
	s.StartDisk(dir)
	defer closeStore(t, s)
	cfg := Defaults()
	cfg.Level = "error"
	s.Configure(cfg)
	_, done := s.Begin(context.Background(), "/repo", "git", "log")
	done("ok", 0)
	_, done = s.Begin(context.Background(), "/repo", "git", "show")
	done("exit", 128)
	entries := archive(t, s)
	if len(entries) != 1 || entries[0].Result != "exit" {
		t.Fatal(entries)
	}
	cfg.Level = "warn"
	s.Configure(cfg)
	_, done = s.Begin(context.Background(), "/repo", "git", "show")
	done("limit", -1)
	if len(archive(t, s)) != 2 {
		t.Fatal("warn did not retain limit")
	}
	cfg.Save = false
	s.Configure(cfg)
	archive(t, s)
	_, done = s.Begin(context.Background(), "/repo", "app", "load-file")
	done("error", -1)
	if entries := archive(t, s); len(entries) != 2 || s.Status().Saving {
		t.Fatal(entries, s.Status())
	}
	if len(s.Snapshot()) != 3 {
		t.Fatal("saving disabled also disabled memory logs")
	}
	cfg.Save = true
	cfg.Level = "info"
	s.Configure(cfg)
	_, done = s.Begin(context.Background(), "/repo", "app", "load-history")
	archive(t, s)
	cfg.Level = "off"
	s.Configure(cfg)
	done("ok", 0)
	for _, e := range s.Snapshot() {
		if e.Operation == "load-history" && e.Result == "running" {
			t.Fatal("completed task still active")
		}
	}
}
func TestAgeCleanupFileCountAndCrashTemporaryRecovery(t *testing.T) {
	dir := t.TempDir()
	s := New()
	cfg := Defaults()
	cfg.Days = 0
	cfg.Files = 1
	s.Configure(cfg)
	old := Entry{ID: 1, Run: s.Run(), Started: time.Now().AddDate(0, 0, -20), Repository: "app", Kind: "app", Operation: "load-file", Result: "ok"}
	fresh := old
	fresh.ID = 2
	fresh.Started = time.Now()
	a, _ := json.Marshal(old)
	b, _ := json.Marshal(fresh)
	data := append(append(a, '\n'), append(b, '\n')...)
	if err := os.WriteFile(filepath.Join(dir, "read-current.jsonl"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "read-2.jsonl"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".log-clean-crash"), []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	s.StartDisk(dir)
	defer closeStore(t, s)
	if got := archive(t, s); len(got) != 2 {
		t.Fatal(got)
	}
	for _, name := range []string{"read-2.jsonl", ".log-clean-crash"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatal("retention left orphan", name, err)
		}
	}
	cfg.Days = 1
	s.Configure(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	commitMaintenanceFixture(t, s, "expired")
	got, err := s.Archive(ctx)
	if err != nil || len(got) != 1 || got[0].ID != 2 {
		t.Fatal(got, err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "read-current.jsonl"))
	if strings.Contains(string(raw), old.Started.Format(time.RFC3339)) {
		t.Fatal("expired record remained on disk")
	}
}
func TestDetailBudgetCountsOverlappingAndAgedOutSpansOnce(t *testing.T) {
	s := New()
	// The active copies alone would put the upper bound over budget.
	shared := &Detail{Stdout: make([]byte, DetailBudget/2)}
	s.entries = []Entry{{ID: 2, Detail: shared}, {ID: 3, Detail: &Detail{}}}
	s.active[2] = s.entries[0]
	s.trimDetailsLocked()
	if s.entries[0].Detail == nil || s.active[2].Detail == nil {
		t.Fatal("evicted an active entry counted twice")
	}
	s.active[1] = Entry{ID: 1, Detail: &Detail{Stdout: make([]byte, DetailBudget/2)}}
	s.trimDetailsLocked()
	if s.entries[0].Detail != nil || s.active[2].Detail != nil || s.entries[1].Detail == nil || s.active[1].Detail == nil {
		t.Fatal("aged-out span was ignored or eviction order changed")
	}
}

func TestDetailedRetentionBudgetAndQueueByteBound(t *testing.T) {
	s := New()
	cfg := Defaults()
	cfg.Level = "debug"
	cfg.CaptureGit = true
	s.Configure(cfg)
	detail := &Detail{Executable: "git", Stdout: []byte(strings.Repeat("x", 1<<20))}
	for i := 0; i < 20; i++ {
		_, done := s.BeginDetail(context.Background(), "/repo", "git", "show", nil)
		done("ok", 0, detail)
	}
	size := 0
	for _, e := range s.Snapshot() {
		size += detailSize(e.Detail)
	}
	if size > DetailBudget {
		t.Fatal(size)
	}
	limit, release := s.CaptureLimit()
	if limit == 0 {
		t.Fatal("debug capture unavailable")
	}
	release()
	d := &diskSink{queue: make(chan diskMessage, 100)}
	for i := 0; i < 40; i++ {
		d.offer(diskMessage{entry: Entry{ID: uint64(i + 1), Detail: detail}})
	}
	if d.queuedBytes.Load() > DetailBudget || d.dropped.Load() == 0 {
		t.Fatal(d.queuedBytes.Load(), d.dropped.Load())
	}
	cfg.Level = "info"
	s.Configure(cfg)
	limit, release = s.CaptureLimit()
	release()
	if limit != 0 {
		t.Fatal("detailed capture active outside Debug")
	}
}
