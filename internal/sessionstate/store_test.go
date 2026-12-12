package sessionstate

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestCheckpointOrderingRestartAndSingleWriter(t *testing.T) {
	dir := t.TempDir()
	s, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = Open(dir); err == nil {
		t.Fatal("second writer accepted")
	}
	old, _ := s.next([]byte(`{"old":true}`))
	if err = s.Save([]byte(`{"latest":true}`)); err != nil {
		t.Fatal(err)
	}
	if err = s.write(old); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, data, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if string(data) != `{"latest":true}` {
		t.Fatal(string(data))
	}
	fi, _ := os.Stat(filepath.Join(dir, "session.json"))
	if fi.Mode().Perm() != 0600 {
		t.Fatal(fi.Mode())
	}
}
func TestCheckpointQueueOwnershipAndCoalescing(t *testing.T) {
	// Hold the worker back so queue ownership can be checked deterministically.
	s := &Store{queue: make(chan request, 1)}
	original := []byte("initial")
	if err := s.Submit(original, nil); err != nil {
		t.Fatal(err)
	}
	original[0] = '!'
	if got := <-s.queue; string(got.data) != "initial" {
		t.Fatal("Submit retained caller storage")
	}
	if err := s.Submit([]byte("superseded"), nil); err != nil {
		t.Fatal(err)
	}
	owned := []byte("final")
	start := &owned[0]
	if err := s.SubmitOwned(owned, nil); err != nil {
		t.Fatal(err)
	}
	if got := <-s.queue; got.seq != 3 || &got.data[0] != start || string(got.data) != "final" {
		t.Fatal("owned snapshot was copied or lost")
	}
}

func TestFailedCheckpointPreservesLastGood(t *testing.T) {
	dir := t.TempDir()
	s, _, _ := Open(dir)
	defer s.Close()
	if err := s.Save([]byte("good")); err != nil {
		t.Fatal(err)
	}
	s.path = filepath.Join(dir, "missing", "session.json")
	if err := s.Save([]byte("bad")); err == nil {
		t.Fatal("failure hidden")
	}
	data, _ := os.ReadFile(filepath.Join(dir, "session.json"))
	if string(data) != "good" {
		t.Fatal(string(data))
	}
	if s.Error() == nil {
		t.Fatal("error unavailable")
	}
}
func TestConcurrentCoalescingDoesNotLoseNewestSave(t *testing.T) {
	dir := t.TempDir()
	s, _, _ := Open(dir)
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = s.Submit([]byte("draft"), nil) }()
	}
	wg.Wait()
	if err := s.Save([]byte("final")); err != nil {
		t.Fatal(err)
	}
	s.Close()
	data, _ := os.ReadFile(filepath.Join(dir, "session.json"))
	if string(data) != "final" {
		t.Fatal(string(data))
	}
}

func TestAsyncCheckpointFailureNotifiesAndPreservesLastGood(t *testing.T) {
	dir := t.TempDir()
	s, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Save([]byte("good")); err != nil {
		t.Fatal(err)
	}
	s.path = filepath.Join(dir, "missing", "session.json")
	failed := make(chan error, 1)
	if err := s.Submit([]byte("bad"), func(err error) { failed <- err }); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-failed:
		if err == nil || s.Error() == nil {
			t.Fatal("async write failure not published")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("store did not deliver the write error")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "session.json")); err != nil || string(data) != "good" {
		t.Fatal("failed write replaced the previous snapshot", err)
	}
}
