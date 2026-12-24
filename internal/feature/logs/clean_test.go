package logs

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"xggit/internal/diagnostic"
	"xggit/internal/stdreader"
)

func stored(t *testing.T) (*fakeHost, string) {
	t.Helper()
	h, dir := fixture(t), t.TempDir()
	h.store.StartDisk(dir)
	_, finish := h.store.Begin(t.Context(), "", "git", "log")
	finish("ok", 0)
	if _, err := h.store.Archive(t.Context()); err != nil {
		t.Fatal(err)
	}
	h.run(t, "diagnostics.select", `{"target":"`+h.key("2")+`"}`)
	return h, dir
}

func TestClearingForgetsWhatNamedItsRecords(t *testing.T) {
	h, _ := stored(t)
	l := &h.engine
	h.run(t, "diagnostics.filter", `{"query":"needle","kind":"git","repository":"repo-old","operation":"log","action":"action-A","task":"`+h.key("1")+`"}`)
	h.run(t, "diagnostics.wrap", `{"enabled":true}`)
	l.State.readings = map[string]stdreader.ReadingState{"stdout": {Find: "draft"}}
	e := h.run(t, cleanCommand, `{"mode":"all"}`)
	if len(h.store.Snapshot()) == 0 || !l.State.DetailOpen() {
		t.Fatal("cleared before the application agreed")
	}
	h.next(t)()
	h.next(t)()
	r := h.result.Data.(CleanResult)
	if r.Phase != "settled" || !r.MemoryCleared || !r.Complete || !r.Refreshed || r.Records != 0 || r.Files == 0 || len(h.store.Snapshot()) != 0 {
		t.Fatal(r, h.result.Error)
	}
	if kinds := h.kinds(e); len(kinds) != r.Files+2 || kinds[0] != "log.memory.cleared" || kinds[1] != "log.file.removed" || kinds[len(kinds)-1] != "log.snapshot.loaded" {
		t.Fatal(kinds)
	}
	c := l.Console()
	if c.Query != "needle" || c.Kind != "git" || !c.Detail.Wrap || c.Repository+c.Operation+c.Action+c.Task != "" || c.Detail.Open || c.Detail.Key != "" || l.record.loaded || len(l.State.readings) != 0 {
		t.Fatal(c)
	}
	// The writer of the store works again.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := h.store.Archive(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCleaningNeverChangesAnotherTarget(t *testing.T) {
	for name, change := range map[string]func(h *fakeHost){
		"console": (*fakeHost).replace,
		"closed":  func(h *fakeHost) { h.engine.State = h.engine.State.Closed() },
		"store":   func(h *fakeHost) { h.store = diagnostic.New() },
		"task":    func(h *fakeHost) { h.engine.task.Stop() },
		"policy": func(h *fakeHost) {
			c := h.store.Config()
			c.Level = "warn"
			h.store.Configure(c)
		},
	} {
		h, _ := stored(t)
		store := h.store
		e := h.run(t, cleanCommand, `{"mode":"all"}`)
		commit := h.next(t)
		change(h)
		commit()
		e.Kernel.Cancel("test_done", "done")
		if len(store.Snapshot()) == 0 || len(h.kinds(e)) != 0 || len(h.work) != 0 {
			t.Fatal("cleared after a change of", name)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		if _, err := store.Archive(ctx); err != nil {
			t.Fatal("the writer still waits:", name, err)
		}
		cancel()
	}
}

func TestFailedCleaningReportsWhatWasRemoved(t *testing.T) {
	h, dir := stored(t)
	removed, blocked := filepath.Join(dir, "read-2.jsonl"), filepath.Join(dir, "read-1.jsonl")
	for _, path := range []string{removed, blocked} {
		if err := os.WriteFile(path, []byte("{}\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	e := h.run(t, cleanCommand, `{"mode":"all"}`)
	commit := h.next(t)
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(blocked, "kept"), 0700); err != nil {
		t.Fatal(err)
	}
	commit()
	h.next(t)()
	r := h.result.Data.(CleanResult)
	if h.result.Error == nil || h.result.Error.Code != "log_maintenance_failed" || r.Complete || r.Files != 1 || !r.MemoryCleared || !r.Refreshed || h.engine.content.failure != "clear-failed" {
		t.Fatal(r, h.result.Error, h.engine.content.failure)
	}
	if kinds := h.kinds(e); !reflect.DeepEqual(kinds, []string{"log.memory.cleared", "log.file.removed", "log.snapshot.partial"}) {
		t.Fatal(kinds)
	}
	if _, err := os.Stat(filepath.Join(blocked, "kept")); err != nil {
		t.Fatal(err)
	}
}

func TestCleaningBelongsToTheConsoleItWasPreparedFor(t *testing.T) {
	for name, change := range map[string]func(l *Engine){
		"condition": func(l *Engine) { l.State.console.Query = "other" },
		"follow":    func(l *Engine) { l.follow.Seq++ },
		"task":      func(l *Engine) { l.task.Seq++ },
	} {
		h, _ := stored(t)
		v, e, err := h.prepare(cleanCommand, `{"mode":"all"}`)
		if err != nil {
			t.Fatal(err)
		}
		if change(&h.engine); v.Apply(h, e) == nil || len(h.work) != 0 {
			t.Fatal("cleaned after a change of", name)
		}
	}
}

// The store takes back a change that nobody will commit.
func TestHandoffKeepsNoLeaseAfterItsEnd(t *testing.T) {
	h, _ := stored(t)
	for name, discard := range map[string]func(*handoff, *diagnostic.MaintenanceLease){
		"late":   func(v *handoff, _ *diagnostic.MaintenanceLease) { v.discard() },
		"second": func(v *handoff, l *diagnostic.MaintenanceLease) { v.lease = l },
	} {
		scope, err := h.store.CaptureMaintenance("all")
		if err != nil {
			t.Fatal(err)
		}
		lease, err := scope.Prepare(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		v := &handoff{}
		discard(v, &diagnostic.MaintenanceLease{})
		if v.put(lease) == nil {
			t.Fatal("kept a lease:", name)
		}
		if _, err := lease.Commit(); err == nil {
			t.Fatal("the lease was not given back:", name)
		}
	}
}

func TestRemovedRecordsAreRecordedWhateverHappensNext(t *testing.T) {
	h, _ := stored(t)
	e := h.run(t, cleanCommand, `{"mode":"all"}`)
	h.commits = func() {
		c := h.store.Config()
		c.Level = "warn"
		h.store.Configure(c)
	}
	h.next(t)()
	if kinds := h.kinds(e); len(kinds) == 0 || kinds[0] != "log.memory.cleared" || len(h.store.Snapshot()) != 0 {
		t.Fatal("removed records without a receipt", kinds)
	}
	if h.result.Error == nil || h.result.Error.Code != "log_target_changed" || len(h.work) != 0 {
		t.Fatal("read a store that has changed", h.result.Error)
	}
}

func TestCleanedConsoleHasToReadAgain(t *testing.T) {
	h, _ := stored(t)
	l := &h.engine
	l.archived.valid = true
	before := l.content.version
	h.run(t, cleanCommand, `{"mode":"all"}`)
	h.next(t)()
	if c := l.content; !c.dirty || c.complete || len(c.entries) != 0 || c.version != before+1 || l.archived.valid {
		t.Fatal("still shows what was removed", c)
	}
}
