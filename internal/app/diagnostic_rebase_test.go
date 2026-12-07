package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"xggit/internal/diagnostic"
)

func TestDiagnosticLiveRebaseRecoversEvictedSpansAndIdleDoesNotReadArchive(t *testing.T) {
	s := diagnostic.New()
	s.StartDisk(t.TempDir())
	prior := diagnostic.Default
	diagnostic.Default = s
	defer func() {
		diagnostic.Default = prior
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		s.Close(ctx)
	}()
	add := func(n int) {
		for range n {
			_, done := s.Begin(context.Background(), "/fixture", "git", "log")
			done("ok", 0)
		}
	}
	add(5)
	archive, err := s.Archive(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 4)
	a := &App{prefs: defaults(), uiPost: func(fn func()) { queue <- fn }}
	d := &a.diagnostic
	d.open = true
	life := a.ownDiagnosticLifetime(s, d.consoleEpoch)
	defer a.releaseDiagnosticLifetime()
	d.archived = archive
	d.archivePolicy = s.Config()
	d.liveCache = mergeLiveDiagnostics(diagnosticLiveCache{}, archive, s.Snapshot(), nil, s.Run())
	d.entries = d.liveCache.entries
	now := time.Now()
	d.lastArchivePoll = now.Add(-time.Minute)
	apply := func() {
		t.Helper()
		select {
		case fn := <-queue:
			fn()
		case <-time.After(5 * time.Second):
			t.Fatal("poll did not complete")
		}
	}
	// Idle polls do not queue a disk archive read or change its baseline.
	a.pulseDiagnosticLifetime(life, now)
	apply()
	if d.lastArchivePoll != now.Add(-time.Minute) || diagnosticSliceIdentity(d.archived) != diagnosticSliceIdentity(archive) {
		t.Fatal("idle poll reread stable archive")
	}
	add(diagnostic.Capacity + 50)
	a.pulseDiagnosticLifetime(life, now.Add(2*time.Second))
	apply()
	full, err := s.Archive(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := diagnostic.MergeEntries(full, s.Snapshot(), s.Run())
	if len(d.entries) != diagnostic.Capacity+55 || !reflect.DeepEqual(d.entries, want) || d.lastArchivePoll != now.Add(2*time.Second) {
		t.Fatal("rebase lost records evicted from memory", len(d.entries), len(want))
	}
	if d.liveCache.base == nil || d.failure != "" {
		t.Fatal("rebase did not publish a complete indexed baseline")
	}
	// A late poll cannot overwrite explicit refresh/cleanup publication.
	d.lastArchivePoll = now.Add(-time.Minute)
	add(1)
	a.pulseDiagnosticLifetime(life, now.Add(4*time.Second))
	var late func()
	select {
	case late = <-queue:
	case <-time.After(5 * time.Second):
		t.Fatal("late poll did not finish")
	}
	d.liveJob.stop()
	d.entries = nil
	d.archived = nil
	d.liveCache = diagnosticLiveCache{}
	late()
	if len(d.entries) != 0 || d.liveCache.base != nil {
		t.Fatal("canceled rebase resurrected an old archive")
	}
}

type pollFixture struct {
	memory, archive []diagnostic.Entry
	config          diagnostic.Config
	reads           int
	fail            bool
	during          func()
}

func (s *pollFixture) Snapshot() []diagnostic.Entry {
	return append([]diagnostic.Entry(nil), s.memory...)
}
func (s *pollFixture) Archive(context.Context) ([]diagnostic.Entry, error) {
	s.reads++
	if s.fail {
		return nil, errors.New("fixture read failure")
	}
	out := append([]diagnostic.Entry(nil), s.archive...)
	if s.during != nil {
		fn := s.during
		s.during = nil
		fn()
	}
	return out, nil
}
func (s *pollFixture) Config() diagnostic.Config { return s.config }
func (s *pollFixture) Status() diagnostic.DiskStatus {
	return diagnostic.DiskStatus{Saving: s.config.Save}
}
func (s *pollFixture) Run() string { return "fixture" }

func TestDiagnosticRebaseDirtySurvivesBurstIdleFailureBarrierAndPolicyChange(t *testing.T) {
	start := time.Unix(2000, 0)
	s := &pollFixture{config: diagnostic.Defaults()}
	archive := performanceLogEntries(5)
	cache := mergeLiveDiagnostics(diagnosticLiveCache{}, archive, nil, nil, s.Run())
	s.archive = performanceLogEntries(605)
	s.memory = append([]diagnostic.Entry(nil), s.archive[105:]...)
	poll := pollDiagnosticSnapshot(context.Background(), s, cache, archive, cache.entries, start, false, s.config, start.Add(20*time.Second))
	if !poll.dirty || poll.rebased || s.reads != 0 {
		t.Fatal("early burst did not leave pending archive work")
	}
	poll = pollDiagnosticSnapshot(context.Background(), s, poll.cache, poll.archive, poll.cache.entries, start, poll.dirty, poll.policy, start.Add(31*time.Second))
	if poll.dirty || !poll.rebased || len(poll.cache.entries) != 605 || s.reads != 1 {
		t.Fatal("idle poll failed to recover spans lost from ring")
	}
	// A failed rebase must remain dirty even when the producer becomes idle.
	s.memory[0].Result = "error"
	s.fail = true
	failed := pollDiagnosticSnapshot(context.Background(), s, poll.cache, poll.archive, poll.cache.entries, start, false, poll.policy, start.Add(62*time.Second))
	if failed.err == nil || !failed.dirty || diagnosticSliceIdentity(failed.archive) != diagnosticSliceIdentity(poll.archive) {
		t.Fatal("failed rebase discarded baseline or retry intent")
	}
	s.fail = false
	retry := pollDiagnosticSnapshot(context.Background(), s, failed.cache, failed.archive, failed.cache.entries, start.Add(62*time.Second), failed.dirty, failed.policy, start.Add(93*time.Second))
	if !retry.rebased || retry.err != nil || retry.dirty {
		t.Fatal("idle retry was suppressed")
	}
	// A completion/new entry after the archive barrier needs another read,
	// even though the just-published memory snapshot already contains it.
	s.during = func() {
		e := diagnostic.Entry{Run: s.Run(), ID: 606, Started: time.Unix(606, 0), Result: "ok"}
		s.memory = append(s.memory, e)
		s.archive = append(s.archive, e)
	}
	during := pollDiagnosticSnapshot(context.Background(), s, retry.cache, retry.archive, retry.cache.entries, start.Add(93*time.Second), true, retry.policy, start.Add(124*time.Second))
	if !during.dirty || !during.rebased {
		t.Fatal("activity beyond archive barrier was treated as fully durable")
	}
	caught := pollDiagnosticSnapshot(context.Background(), s, during.cache, during.archive, during.cache.entries, start.Add(124*time.Second), during.dirty, during.policy, start.Add(155*time.Second))
	if caught.dirty || !caught.rebased || len(caught.archive) != 606 {
		t.Fatal("idle follow-up did not catch archive barrier tail")
	}
	// No record mutation is needed to apply a changed retention policy.
	s.config.Days = 0
	policy := pollDiagnosticSnapshot(context.Background(), s, caught.cache, caught.archive, caught.cache.entries, start.Add(155*time.Second), false, caught.policy, start.Add(186*time.Second))
	if !policy.rebased || policy.policy.Days != 0 {
		t.Fatal("policy change did not invalidate archive baseline")
	}
	s.config.Save = false
	off := pollDiagnosticSnapshot(context.Background(), s, policy.cache, policy.archive, policy.cache.entries, start, false, policy.policy, start.Add(217*time.Second))
	if off.rebased || !off.dirty {
		t.Fatal("disabled saving read archive or discarded policy dirty flag")
	}
	s.config.Save = true
	on := pollDiagnosticSnapshot(context.Background(), s, off.cache, off.archive, off.cache.entries, start, off.dirty, off.policy, start.Add(248*time.Second))
	if !on.rebased || on.dirty {
		t.Fatal("reenabled saving did not converge on idle archive")
	}
	s.during = func() { s.config.Files = 2 }
	changed := pollDiagnosticSnapshot(context.Background(), s, on.cache, on.archive, on.cache.entries, start, true, on.policy, start.Add(279*time.Second))
	if !changed.rebased || !changed.dirty || changed.policy.Files == s.config.Files {
		t.Fatal("policy change during archive read lost pending reconciliation")
	}
	settled := pollDiagnosticSnapshot(context.Background(), s, changed.cache, changed.archive, changed.cache.entries, start.Add(279*time.Second), changed.dirty, changed.policy, start.Add(310*time.Second))
	if !settled.rebased || settled.dirty || settled.policy != s.config {
		t.Fatal("idle follow-up failed to reconcile changed archive policy")
	}
}
