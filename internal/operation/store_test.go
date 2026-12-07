package operation

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func closeStore(t *testing.T, s *Store) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !s.Close(ctx) {
		t.Fatal("flush timeout")
	}
}
func TestRestartIndependentHistoryAndInterruptedTasks(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	before := []byte(`{"Version":1,"Page":"history"}`)
	id := s.Begin("search", "query", "repo", "/repo", before)
	index := s.Task(id, "load-history", "trace-run", 42)
	s.TaskResult(id, index, "ok")
	s.Finish(id, "succeeded", []byte(`{"Version":1,"Commit":"abc"}`), true)
	pending := s.Begin("locate", "main", "repo", "/repo", before)
	s.Task(pending, "locate-commit", "trace-run", 43)
	closeStore(t, s)
	fresh := Open(dir)
	defer closeStore(t, fresh)
	r := fresh.Snapshot()
	if len(r) != 2 || r[0].Status != "succeeded" || !r[0].AfterApplied || r[0].Tasks[0].ID != 42 || r[1].Status != "interrupted" || r[1].Tasks[0].Result != "interrupted" {
		t.Fatal(r)
	}
	if st, err := os.Stat(filepath.Join(dir, "history.json")); err != nil || st.Mode().Perm() != 0600 || st.Size() > MaxBytes {
		t.Fatal(st, err)
	}
	r[0].Before[0] = '!'
	if fresh.Snapshot()[0].Before[0] != '{' {
		t.Fatal("snapshot aliases retained state")
	}
}
func TestBoundsDisabledClearAndLateCompletion(t *testing.T) {
	s := New()
	s.SetEnabled(false)
	if s.Begin("search", "", "", "", nil) != "" {
		t.Fatal("disabled recorder started operation")
	}
	s.SetEnabled(true)
	oversized := []byte(`{"payload":"` + strings.Repeat("x", MaxStateBytes) + `"}`)
	id := s.Begin("search", "", "", "", oversized)
	s.Finish(id, "succeeded", nil, false)
	if !s.Snapshot()[0].StateOmitted {
		t.Fatal("oversize snapshot not marked")
	}
	for i := 0; i < Capacity+100; i++ {
		id = s.Begin("favorite", "main", "repo", "/repo", nil)
		s.Finish(id, "succeeded", nil, false)
	}
	if len(s.Snapshot()) != Capacity {
		t.Fatal(len(s.Snapshot()))
	}
	s.Clear()
	s.Finish(id, "failed", nil, false)
	s.TaskResult(id, 0, "error")
	if len(s.Snapshot()) != 0 {
		t.Fatal("late completion resurrected cleared history")
	}
}
func TestSingleWriterAndCorruptionPreservedUntilClear(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	id := s.Begin("locate", "main", "repo", "/repo", nil)
	s.Finish(id, "succeeded", nil, false)
	closeStore(t, s)
	owner := Open(dir)
	before, err := os.ReadFile(filepath.Join(dir, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	other := Open(dir)
	if other.Status() != "storage-in-use" || len(other.Snapshot()) != 0 {
		t.Fatal(other.Status())
	}
	other.Clear()
	if other.Status() != "storage-in-use" {
		t.Fatal("clear hid memory-only status")
	}
	closeStore(t, other)
	closeStore(t, owner)
	after, _ := os.ReadFile(filepath.Join(dir, "history.json"))
	if string(before) != string(after) {
		t.Fatal("second writer modified history")
	}
	path := filepath.Join(dir, "history.json")
	if err := os.WriteFile(path, []byte("invalid owned fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	broken := Open(dir)
	id = broken.Begin("favorite", "main", "repo", "/repo", nil)
	broken.Finish(id, "succeeded", nil, false)
	closeStore(t, broken)
	after, _ = os.ReadFile(path)
	if string(after) != "invalid owned fixture" {
		t.Fatal("corrupt file overwritten without explicit clear")
	}
	fixed := Open(dir)
	fixed.Clear()
	closeStore(t, fixed)
	var doc document
	data, _ := os.ReadFile(path)
	if json.Unmarshal(data, &doc) != nil || doc.Version != documentVersion || len(doc.Records) != 0 {
		t.Fatal(string(data))
	}
}
func TestConcurrentCoalescedPersistenceAndCrashTemporaryCleanup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".history-orphan"), []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	s := Open(dir)
	var wg sync.WaitGroup
	for n := 0; n < 6; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				id := s.Begin("favorite", "main", "repo", "/repo", nil)
				s.Finish(id, "succeeded", nil, false)
			}
		}()
	}
	wg.Wait()
	closeStore(t, s)
	if _, err := os.Stat(filepath.Join(dir, ".history-orphan")); !os.IsNotExist(err) {
		t.Fatal("orphan remained", err)
	}
	fresh := Open(dir)
	defer closeStore(t, fresh)
	if got := fresh.Snapshot(); len(got) != 240 {
		t.Fatal(len(got))
	} else {
		for _, r := range got {
			if r.Status != "succeeded" {
				t.Fatal(r.Status)
			}
		}
	}
}

func TestCommandMetadataIsBoundedAndSnapshotIsDetached(t *testing.T) {
	s := New()
	id := s.Begin("layout", "sidebar", "repo", "/repo", nil)
	args := json.RawMessage(`{"visible":false}`)
	s.Command(id, "layout.panel", "test", "request", args, 4)
	rows := s.Snapshot()
	if rows[0].Command == nil || rows[0].Command.ID != "layout.panel" {
		t.Fatal(rows)
	}
	rows[0].Command.Arguments[0] = 'x'
	if !json.Valid(s.Snapshot()[0].Command.Arguments) {
		t.Fatal("command snapshot aliases stored arguments")
	}
	s.Command(id, "layout.panel", "test", "request", make([]byte, 17<<10), 4)
	if !json.Valid(s.Snapshot()[0].Command.Arguments) {
		t.Fatal("invalid command replaced bounded metadata")
	}
}

func TestSequenceRelationsAndLiteralArgumentsSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	id := s.Begin("command-sequence", "name", "repo", "/repo", nil)
	args := json.RawMessage(`{"text":"` + strings.Repeat("<", 4000) + `"}`)
	s.Command(id, "user.sequence", "console", "child-request", args, 4)
	s.LinkCommand(id, "parent-request", "root-request", "step-1", 3)
	s.Finish(id, "succeeded", nil, false)
	closeStore(t, s)
	b := Open(dir)
	defer closeStore(t, b)
	rows := b.Snapshot()
	if b.Status() != "" || len(rows) != 1 || rows[0].Command == nil {
		t.Fatal("relation metadata or JSON escaping invalidated persisted history", b.Status(), rows)
	}
	c := rows[0].Command
	if c.ParentRequestID != "parent-request" || c.RootRequestID != "root-request" || c.StepID != "step-1" || c.DefinitionRevision != 3 || string(c.Arguments) != string(args) {
		t.Fatal("command relation or raw inputs changed", c)
	}
}

func TestLegacyBlankUIActionKindsNormalizeWithoutReplayOrEagerRewrite(t *testing.T) {
	for _, command := range []string{"commands.output", "activity.panel", "unknown.command"} {
		t.Run(command, func(t *testing.T) {
			dir := t.TempDir()
			r := Record{Version: 1, ID: "legacy-1", Started: time.Now(), Status: "succeeded", Command: &CommandInfo{ID: command}}
			data, _ := json.Marshal(document{Version: 1, Records: []Record{r}})
			path := filepath.Join(dir, "history.json")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			s := Open(dir)
			if command == "unknown.command" {
				if s.Status() != "read-failed" || len(s.Snapshot()) != 0 {
					t.Fatal("unknown corruption accepted")
				}
			} else {
				rows := s.Snapshot()
				want := "layout"
				if command == "activity.panel" {
					want = "open-panel"
				}
				if s.Status() != "" || len(rows) != 1 || rows[0].Kind != want || rows[0].ID != r.ID || rows[0].Status != r.Status {
					t.Fatal("legacy metadata not normalized", s.Status(), rows)
				}
			}
			closeStore(t, s)
			after, _ := os.ReadFile(path)
			if string(data) != string(after) {
				t.Fatal("loading rewrote original history")
			}
			if command != "unknown.command" {
				s = Open(dir)
				id := s.Begin("close-panel", "commands", "", "", nil)
				s.Finish(id, "succeeded", nil, true)
				closeStore(t, s)
				s = Open(dir)
				if s.Status() != "" || len(s.Snapshot()) != 2 {
					t.Fatal("normalized history cannot persist", s.Status())
				}
				closeStore(t, s)
			}
		})
	}
}
