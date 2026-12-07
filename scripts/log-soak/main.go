// log-soak records generated events in its own temporary directory. It never
// opens the application state directory or a user repository.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"xggit/internal/diagnostic"
)

type sample struct {
	At                                                 time.Time
	Elapsed                                            string
	Events, ArchiveEntries, Files                      int
	DiskBytes, HeapLive, HeapSys, TotalAlloc, RSSBytes uint64
	Dropped                                            uint64
	SnapshotMax, ArchiveMax                            string
}
type result struct {
	PID                            int
	Root, Duration, State, Failure string
	Started                        time.Time
	Config                         diagnostic.Config
	Samples                        []sample
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() (runErr error) {
	duration := flag.Duration("duration", 2*time.Hour, "real wall-clock duration")
	receipt := flag.String("receipt", "", "new receipt file, required")
	flag.Parse()
	if *receipt == "" || *duration < time.Second || *duration > 24*time.Hour {
		return fmt.Errorf("requires a new receipt and duration between 1s and 24h")
	}
	f, err := os.OpenFile(*receipt, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	f.Close()
	root, err := os.MkdirTemp("", "xggit-log-soak-")
	if err != nil {
		return err
	}
	cfg := diagnostic.Defaults()
	cfg.Level, cfg.CaptureGit, cfg.FileMiB, cfg.Files, cfg.OutputKiB = "debug", true, 8, 8, 1024
	r := result{PID: os.Getpid(), Root: root, Started: time.Now().UTC(), Duration: duration.String(), State: "running", Config: cfg}
	if err := writeJSON(*receipt, r); err != nil {
		return err
	}
	defer func() {
		if runErr != nil {
			r.State = "failed"
			r.Failure = runErr.Error()
		} else {
			r.State = "complete"
		}
		if err := writeJSON(filepath.Join(root, "result.json"), r); runErr == nil && err != nil {
			runErr = err
		}
		writeJSON(*receipt, r)
	}()
	s := diagnostic.New()
	s.Configure(cfg)
	s.StartDisk(filepath.Join(root, "logs"))
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if !s.Close(ctx) && runErr == nil {
			runErr = fmt.Errorf("store drain timed out")
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	body := bytes.Repeat([]byte("fixture output line\n"), (1<<20)/20+1)[:1<<20]
	var retained []diagnostic.Entry
	var snapshotMax, archiveMax time.Duration
	events := 0
	archive := func() error {
		began := time.Now()
		readCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		var err error
		retained, err = s.Archive(readCtx)
		archiveMax = max(archiveMax, time.Since(began))
		return err
	}
	snapshot := func() error {
		began := time.Now()
		entries := s.Snapshot()
		snapshotMax = max(snapshotMax, time.Since(began))
		if len(entries) > diagnostic.Capacity {
			return fmt.Errorf("memory ring exceeded limit")
		}
		return nil
	}
	measure := func() error {
		if err := archive(); err != nil {
			return err
		}
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		v := sample{At: time.Now().UTC(), Elapsed: time.Since(r.Started).Round(time.Millisecond).String(), Events: events, ArchiveEntries: len(retained), HeapLive: m.HeapAlloc, HeapSys: m.HeapSys, TotalAlloc: m.TotalAlloc, Dropped: s.Status().Dropped, SnapshotMax: snapshotMax.String(), ArchiveMax: archiveMax.String()}
		if out, err := exec.Command("ps", "-p", strconv.Itoa(os.Getpid()), "-o", "rss=").Output(); err == nil {
			if kb, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64); err == nil {
				v.RSSBytes = kb * 1024
			}
		}
		paths, err := filepath.Glob(filepath.Join(root, "logs/read-*.jsonl"))
		if err != nil {
			return err
		}
		for _, p := range paths {
			st, err := os.Stat(p)
			if err != nil {
				return err
			}
			if st.Size() > int64(cfg.FileBytes()) {
				return fmt.Errorf("rotation file exceeded limit")
			}
			v.Files++
			v.DiskBytes += uint64(st.Size())
		}
		if v.Files > cfg.Files || v.DiskBytes > uint64(cfg.FileBytes()*cfg.Files) {
			return fmt.Errorf("disk retention exceeded limit")
		}
		if v.Dropped != 0 {
			return fmt.Errorf("paced fixture dropped %d writes", v.Dropped)
		}
		r.Samples = append(r.Samples, v)
		runtime.KeepAlive(retained)
		if err := writeJSON(*receipt, r); err != nil {
			return err
		}
		data, _ := json.Marshal(v)
		fmt.Println(string(data))
		return nil
	}
	if err := measure(); err != nil {
		return err
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-ticker.C:
			_, done := s.BeginDetail(ctx, "/fixture", "git", "log", &diagnostic.Detail{Executable: "git", Args: []string{"log"}})
			var d *diagnostic.Detail
			if events%50 == 0 {
				d = &diagnostic.Detail{Executable: "git", Stdout: body, OutputBytes: int64(len(body))}
			}
			done("ok", 0, d)
			events++
			if events%10 == 0 {
				if err := snapshot(); err != nil {
					return err
				}
			}
			if events%300 == 0 {
				if err := archive(); err != nil {
					return err
				}
			}
			if events%600 == 0 {
				if err := measure(); err != nil {
					return err
				}
			}
			if now.Sub(r.Started) >= *duration {
				if err := measure(); err != nil {
					return err
				}
				return nil
			}
		}
	}
}
