package updatecheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"xggit/internal/buildinfo"
)

func configured(t *testing.T) string {
	t.Helper()
	feed, key := buildinfo.Feed, buildinfo.PublicKey
	buildinfo.Feed, buildinfo.PublicKey = "https://updates.invalid/feed", "key"
	t.Cleanup(func() { buildinfo.Feed, buildinfo.PublicKey = feed, key })
	return t.TempDir()
}

// The update manager creates this directory before the schedule loads.
func makeStore(t *testing.T, dir string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(dir, "updates"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestRecordSurvivesReloadAndAnnouncesOnce(t *testing.T) {
	dir, now := configured(t), time.Now()
	makeStore(t, dir)
	var s Schedule
	s.Load(dir)
	if s.RecordSuccess(now, "9.1.0", "", false) != "" || s.RecordSuccess(now, "9.1.0", "", true) != "9.1.0" || s.RecordSuccess(now, "9.1.0", "", true) != "" {
		t.Fatal("a version must be announced once, and only when notices are allowed")
	}
	s.RecordFailure(now.Add(time.Hour))
	var restored Schedule
	restored.Load(dir)
	if restored.AvailableVersion() != "9.1.0" || restored.Latest().Outcome != Failed || !restored.LastSuccess().Equal(now) {
		t.Fatal("failure replaced the last success", restored.saved)
	}
	if restored.RecordSuccess(now, "9.1.0", "", true) != "" {
		t.Fatal("restart repeated the announcement")
	}
	if restored.RecordSuccess(now, "9.1.0", "7", true) != "9.1.0 (7)" || restored.AvailableVersion() != "" || restored.Latest().Version != "9.1.0" {
		t.Fatal("a local build must be announced separately and never restore as available", restored.saved)
	}
}

func TestFailedWriteKeepsAnnouncementForLater(t *testing.T) {
	dir := configured(t)
	var s Schedule
	s.Load(dir)
	if s.RecordSuccess(time.Now(), "9.1.0", "", true) != "" || s.AvailableVersion() != "9.1.0" {
		t.Fatal("an unsaved announcement was shown or the result was lost")
	}
	makeStore(t, dir)
	if s.RecordSuccess(time.Now(), "9.1.0", "", true) != "9.1.0" {
		t.Fatal("the announcement was not retried")
	}
}

func TestLegacyAndForeignRecords(t *testing.T) {
	var legacy Record
	if err := json.Unmarshal([]byte(`{"lastSuccess":"2026-12-01T09:30:00Z","runningVersion":"0.0.1","availableVersion":"9.1.0"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	var s Schedule
	s.Restore(legacy)
	if got := s.Latest(); got.Outcome != Available || got.Version != "9.1.0" || !got.At.Equal(legacy.LastSuccess) {
		t.Fatal(got)
	}
	if s.AvailableVersion() != "" || s.Delay(time.Now(), 24) != 0 {
		t.Fatal("a record from another running version stayed in effect")
	}
}

func TestDelayUsesTheLongestWait(t *testing.T) {
	now := time.Now()
	var s Schedule
	s.Start(now)
	if s.Delay(now, 1) != StartupWait || s.Delay(now.Add(StartupWait), 1) != 0 {
		t.Fatal("startup wait")
	}
	s.Defer(now, RetryWait)
	if s.Delay(now, 1) != RetryWait {
		t.Fatal("retry wait")
	}
	s.Restore(Record{LastSuccess: now, RunningVersion: buildinfo.Version})
	if s.Delay(now, 6) != 6*time.Hour || s.Delay(now, 5) != DefaultHours*time.Hour {
		t.Fatal("interval")
	}
	s.Restore(Record{LastSuccess: now.Add(time.Hour), RunningVersion: buildinfo.Version})
	if s.Delay(now, 6) != RetryWait {
		t.Fatal("a success from the future must not delay the next check")
	}
}

func TestTimerRejectsReplacedAndDisabledCallbacks(t *testing.T) {
	posted := make(chan func(), 4)
	post := func(f func()) { posted <- f }
	next := func() func() {
		t.Helper()
		select {
		case f := <-posted:
			return f
		case <-time.After(10 * time.Second):
			t.Fatal("timer did not post")
			return nil
		}
	}
	enabled, fired := true, 0
	var s Schedule
	arm := func(hours int) { s.Arm(hours, post, func() bool { return enabled }, func() { fired++ }) }

	arm(1)
	stale := next()
	first := s.timer
	arm(1)
	if s.timer != first {
		t.Fatal("the same interval replaced the timer")
	}
	arm(6)
	stale()
	if fired != 0 {
		t.Fatal("a replaced timer fired")
	}
	current := next()
	enabled = false
	current()
	if fired != 0 {
		t.Fatal("a disabled schedule fired")
	}
	enabled = true
	current()
	if _, armed := s.Armed(); fired != 1 || armed {
		t.Fatal("the current timer did not fire once", fired, armed)
	}
	arm(6)
	stopped := next()
	s.Stop()
	stopped()
	if fired != 1 {
		t.Fatal("a stopped timer fired")
	}
}

func TestInboxChangeWaitsForAcceptance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	var s Schedule
	if _, changed := s.InboxChange(path); changed {
		t.Fatal("a missing manifest is not a change")
	}
	if err := os.WriteFile(path, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, changed := s.InboxChange(path)
	if _, again := s.InboxChange(path); !changed || !again {
		t.Fatal("an unaccepted manifest must be reported again")
	}
	s.AcceptInbox(info)
	if _, changed = s.InboxChange(path); changed {
		t.Fatal("an accepted manifest was reported again")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if info, changed = s.InboxChange(path); !changed || info != nil {
		t.Fatal("removal was not reported")
	}
}
