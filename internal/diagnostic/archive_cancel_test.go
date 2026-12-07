package diagnostic

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A valid cancelable context that triggers cancellation at a deterministic
// cooperative check, after parsing has begun, rather than racing a short timer.
type archiveCancelContext struct {
	context.Context
	cancel context.CancelFunc
	checks int
}

func (c *archiveCancelContext) Err() error {
	c.checks++
	if c.checks == 4 {
		c.cancel()
	}
	return c.Context.Err()
}
func TestArchiveParsingHonorsCancellationWithoutPublishingPartialRecords(t *testing.T) {
	dir := t.TempDir()
	cfg := Defaults()
	cfg.Files = 1
	var data []byte
	for i := 1; i <= 10; i++ {
		line, err := json.Marshal(Entry{ID: uint64(i), Run: "0123456789abcdef01234567", Started: time.Now(), Kind: "git", Operation: "log", Repository: "repo-1", Result: "ok"})
		if err != nil {
			t.Fatal(err)
		}
		data = append(append(data, line...), '\n')
	}
	if err := os.WriteFile(filepath.Join(dir, "read-current.jsonl"), data, 0600); err != nil {
		t.Fatal(err)
	}
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &archiveCancelContext{Context: base, cancel: cancel}
	if entries, err := readArchiveContext(ctx, dir, cfg); !errors.Is(err, context.Canceled) || len(entries) != 0 || ctx.checks < 4 {
		t.Fatal(len(entries), err, ctx.checks)
	}
	s := New()
	s.Configure(cfg)
	s.StartDisk(dir)
	defer closeStore(t, s)
	if _, err := s.Archive(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	_, done := s.Begin(context.Background(), "/fixture", "git", "show")
	done("ok", 0)
	if entries := archive(t, s); len(entries) != 11 || s.Status().Failure != "" {
		t.Fatal(len(entries), s.Status())
	}
}
