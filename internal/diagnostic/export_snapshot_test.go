package diagnostic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExportSnapshotOwnsStorePolicyAndMemoryCut(t *testing.T) {
	s := New()
	cfg := Defaults()
	cfg.Level, cfg.CaptureGit = "debug", true
	s.Configure(cfg)
	s.StartDisk(t.TempDir())
	t.Cleanup(func() { s.Close(context.Background()) })
	_, finish := s.BeginDetail(context.Background(), "", "git", "log", &Detail{Executable: "git", Args: []string{"frozen-argument"}, Stdout: []byte("original output")})
	cut := s.CaptureExport("original capability", time.Now())
	finish("ok", 0, &Detail{Stdout: []byte("later completion")})
	_, late := s.BeginDetail(context.Background(), "", "git", "log", &Detail{Executable: "git", Args: []string{"future-argument"}})
	late("ok", 0, nil)
	prior := Default
	Default = New()
	defer func() { Default = prior }()
	var out bytes.Buffer
	if err := cut.WriteBundle(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, s.Run()) || strings.Contains(text, Default.Run()) || !strings.Contains(text, "original capability") || !strings.Contains(text, "frozen-argument") || strings.Contains(text, "future-argument") || !strings.Contains(text, "b3JpZ2luYWwgb3V0cHV0") || strings.Contains(text, "bGF0ZXIgY29tcGxldGlvbg==") || !strings.Contains(text, "running") || cut.Metadata().Cut != 1 {
		t.Fatal("export borrowed replacement Store or future mutable content", text)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := cut.WriteBundle(ctx, &out); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel ignored", err)
	}
	cfg.Days++
	s.Configure(cfg)
	out.Reset()
	if err := cut.WriteBundle(context.Background(), &out); err == nil || out.Len() != 0 {
		t.Fatal("changed policy silently retargeted accepted snapshot", err)
	}
}

func TestExportSnapshotKeepsPriorRunRecordsAcrossClockRollback(t *testing.T) {
	s := New()
	dir := t.TempDir()
	priorRun := New().Run()
	entry := Entry{Run: priorRun, ID: 77, Repository: "app", Started: time.Now().Add(time.Hour), Kind: "git", Operation: "show", Result: "ok"}
	if !validEntry(entry) {
		t.Fatal("invalid clock rollback fixture")
	}
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "read-1.jsonl"), append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	s.StartDisk(dir)
	defer s.Close(context.Background())
	cut := s.CaptureExport("", time.Now())
	var out bytes.Buffer
	if err = cut.WriteBundle(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "#77") || !strings.Contains(out.String(), priorRun[:6]) {
		t.Fatal("wall-clock cutoff discarded a valid prior-run record")
	}
}

func TestExportSnapshotCannotRetargetReopenedStorageOfSameStore(t *testing.T) {
	s := New()
	s.StartDisk(t.TempDir())
	if _, err := s.Archive(context.Background()); err != nil {
		t.Fatal(err)
	}
	cut := s.CaptureExport("", time.Now())
	if !s.Close(context.Background()) {
		t.Fatal("close")
	}
	s.StartDisk(t.TempDir())
	defer s.Close(context.Background())
	var out bytes.Buffer
	if err := cut.WriteBundle(context.Background(), &out); err == nil || out.Len() != 0 {
		t.Fatal("accepted export read replacement disk owner", err)
	}
	if err := s.CaptureExport("", time.Now()).WriteBundle(context.Background(), &out); err != nil {
		t.Fatal("new storage cannot accept a new export", err)
	}
}

func TestExportSnapshotArchiveFailureCannotProduceSuccessfulPartialBundle(t *testing.T) {
	s := New()
	dir := t.TempDir()
	s.StartDisk(dir)
	defer s.Close(context.Background())
	if _, err := s.Archive(context.Background()); err != nil {
		t.Fatal(err)
	}
	cut := s.CaptureExport("", time.Now())
	if err := os.Mkdir(filepath.Join(dir, "read-1.jsonl"), 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cut.WriteBundle(context.Background(), &out); err == nil || out.Len() != 0 {
		t.Fatal("archive failure became a successful partial bundle", err)
	}
}

func TestExportSnapshotKeepsEvictedActiveSpanAtAdmissionCut(t *testing.T) {
	for _, disk := range []bool{false, true} {
		t.Run(fmt.Sprint(disk), func(t *testing.T) {
			s := New()
			cfg := Defaults()
			cfg.Level, cfg.CaptureGit = "debug", true
			s.Configure(cfg)
			if disk {
				s.StartDisk(t.TempDir())
			}
			defer s.Close(context.Background())
			_, finish := s.BeginDetail(context.Background(), "", "git", "log", &Detail{Executable: "git", Args: []string{"evicted-active-at-cut"}, Stdout: []byte("before-cut")})
			for range Capacity {
				_, done := s.Begin(context.Background(), "", "git", "rev-parse")
				done("ok", 0)
			}
			cut := s.CaptureExport("", time.Now())
			finish("ok", 0, &Detail{Stdout: []byte("after-cut")})
			var out bytes.Buffer
			if err := cut.WriteBundle(context.Background(), &out); err != nil {
				t.Fatal(err)
			}
			text := out.String()
			if !strings.Contains(text, "evicted-active-at-cut") || !strings.Contains(text, "YmVmb3JlLWN1dA==") || strings.Contains(text, "YWZ0ZXItY3V0") || strings.Count(text, "#1 ") != 1 {
				t.Fatal("evicted active span was omitted, duplicated or replaced by late completion")
			}
		})
	}
}
