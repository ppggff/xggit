package diagnostic

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"testing"
	"time"
)

// Opt-in real disk exercise; never touches the user's diagnostic directory.
// XGGIT_LOG_SOAK=1 ./scripts/go.sh test ./internal/diagnostic -run TestLogSoak -v -count=1
func TestLogSoak(t *testing.T) {
	if os.Getenv("XGGIT_LOG_SOAK") != "1" {
		t.Skip("opt-in two-minute disk exercise")
	}
	s := New()
	cfg := Defaults()
	cfg.Level, cfg.CaptureGit = "debug", true
	s.Configure(cfg)
	dir := t.TempDir()
	s.StartDisk(dir)
	t.Cleanup(func() { closeStore(t, s) })
	body := bytes.Repeat([]byte("fixture output\n"), (64<<10)/15)
	var latencies []time.Duration
	var snapshotMax, archiveMax time.Duration
	var count int
	start := time.Now()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for tick := range ticker.C {
		for i := 0; i < 5; i++ {
			began := time.Now()
			_, done := s.BeginDetail(context.Background(), "/fixture", "git", "log", &Detail{Executable: "git", Args: []string{"log"}})
			var detail *Detail
			if count%10 == 0 {
				detail = &Detail{Executable: "git", Stdout: body, OutputBytes: int64(len(body))}
			}
			done("ok", 0, detail)
			latencies = append(latencies, time.Since(began))
			count++
		}
		if count%250 == 0 {
			began := time.Now()
			snapshot := s.Snapshot()
			snapshotMax = max(snapshotMax, time.Since(began))
			if len(snapshot) > Capacity {
				t.Fatal("ring exceeded", len(snapshot))
			}
		}
		if count%2500 == 0 {
			began := time.Now()
			entries := archive(t, s)
			archiveMax = max(archiveMax, time.Since(began))
			if len(entries) == 0 {
				t.Fatal("empty archive")
			}
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			t.Logf("sample elapsed=%s events=%d heap_live=%d archive_entries=%d dropped=%d", time.Since(start).Round(time.Millisecond), count, m.HeapAlloc, len(entries), s.Status().Dropped)
		}
		if tick.Sub(start) >= 120*time.Second {
			break
		}
	}
	archive(t, s)
	if s.Status().Dropped != 0 {
		t.Fatal("paced workload dropped writes", s.Status())
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	t.Logf("paced elapsed=%s events=%d p50=%s p95=%s p99=%s snapshot_max=%s archive_max=%s", time.Since(start), count, latencies[len(latencies)/2], latencies[len(latencies)*95/100], latencies[len(latencies)*99/100], snapshotMax, archiveMax)
	// A separate unpaced, concurrent burst exercises loss reporting/backpressure.
	began := time.Now()
	var wg sync.WaitGroup
	for n := 0; n < 4; n++ {
		wg.Go(func() {
			for i := 0; i < 5000; i++ {
				_, done := s.Begin(context.Background(), "/fixture", "git", "show")
				done("ok", 0)
			}
		})
	}
	wg.Wait()
	archive(t, s)
	t.Logf("burst elapsed=%s events=20000 dropped_messages=%d", time.Since(began), s.Status().Dropped)
	// Drain first, then make a marker that must survive a fresh store/restart.
	_, done := s.Begin(context.Background(), "/fixture", "app", "load-file")
	done("ok", 0)
	latest := archive(t, s)
	lastID := latest[len(latest)-1].ID
	if latest[len(latest)-1].Result != "ok" {
		t.Fatal("marker incomplete")
	}
	closeStore(t, s)
	for _, name := range filenames {
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil || st.Size() > int64(cfg.FileBytes()) {
			t.Fatal(name, st, err)
		}
	}
	fresh := New()
	fresh.StartDisk(dir)
	defer closeStore(t, fresh)
	restored := archive(t, fresh)
	if restored[len(restored)-1].ID != lastID {
		t.Fatal("restart lost final record")
	}
	cfg.Files = 1
	fresh.Configure(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	commitMaintenanceFixture(t, fresh, "expired")
	if _, err := fresh.Archive(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "read-1.jsonl")); !os.IsNotExist(err) {
		t.Fatal("rotation reduction did not clean old file", err)
	}
}
