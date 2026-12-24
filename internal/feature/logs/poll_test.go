package logs

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
	"xggit/internal/diagnostic"
)

func TestLiveRebaseRecoversEvictedSpansAndIdleDoesNotReadArchive(t *testing.T) {
	s := diagnostic.New()
	s.StartDisk(t.TempDir())
	defer func() {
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
	h := &fakeHost{store: s, env: Environment{Window: true}}
	l := &h.engine
	l.State.console.Open = true
	life := l.own(h, s)
	defer l.release()
	now := time.Now()
	l.Adopt(NewSnapshot(s.Run(), archive, s.Snapshot()))
	l.content.policy, l.content.read = s.Config(), now.Add(-time.Minute)
	// Idle polls do not queue a disk archive read or change its baseline.
	l.pulse(h, life, now)
	h.next(t)()
	if l.content.read != now.Add(-time.Minute) || first(l.content.archive) != first(archive) {
		t.Fatal("idle poll reread stable archive")
	}
	add(diagnostic.Capacity + 50)
	l.pulse(h, life, now.Add(2*time.Second))
	h.next(t)()
	full, err := s.Archive(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := diagnostic.MergeEntries(full, s.Snapshot(), s.Run())
	if len(l.content.entries) != diagnostic.Capacity+55 || !reflect.DeepEqual(l.content.entries, want) || l.content.read != now.Add(2*time.Second) {
		t.Fatal("rebase lost records evicted from memory", len(l.content.entries), len(want))
	}
	if l.content.live.base == nil || l.content.failure != "" {
		t.Fatal("rebase did not publish a complete indexed baseline")
	}
	// A late poll cannot overwrite explicit refresh/cleanup publication.
	l.content.read = now.Add(-time.Minute)
	add(1)
	l.pulse(h, life, now.Add(4*time.Second))
	late := h.next(t)
	l.follow.Stop()
	l.content.entries, l.content.archive, l.content.live = nil, nil, liveCache{}
	late()
	if len(l.content.entries) != 0 || l.content.live.base != nil {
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

func TestRebaseDirtySurvivesBurstIdleFailureBarrierAndPolicyChange(t *testing.T) {
	start := time.Unix(2000, 0)
	s := &pollFixture{config: diagnostic.Defaults()}
	archive := manyEntries(5)
	cache := merge(liveCache{}, archive, nil, nil, s.Run())
	s.archive = manyEntries(605)
	s.memory = append([]diagnostic.Entry(nil), s.archive[105:]...)
	poll := pollSource(context.Background(), s, cache, archive, cache.entries, start, false, s.config, start.Add(20*time.Second))
	if !poll.dirty || poll.rebased || s.reads != 0 {
		t.Fatal("early burst did not leave pending archive work")
	}
	poll = pollSource(context.Background(), s, poll.cache, poll.archive, poll.cache.entries, start, poll.dirty, poll.policy, start.Add(31*time.Second))
	if poll.dirty || !poll.rebased || len(poll.cache.entries) != 605 || s.reads != 1 {
		t.Fatal("idle poll failed to recover spans lost from ring")
	}
	// A failed rebase must remain dirty even when the producer becomes idle.
	s.memory[0].Result = "error"
	s.fail = true
	failed := pollSource(context.Background(), s, poll.cache, poll.archive, poll.cache.entries, start, false, poll.policy, start.Add(62*time.Second))
	if failed.err == nil || !failed.dirty || first(failed.archive) != first(poll.archive) {
		t.Fatal("failed rebase discarded baseline or retry intent")
	}
	s.fail = false
	retry := pollSource(context.Background(), s, failed.cache, failed.archive, failed.cache.entries, start.Add(62*time.Second), failed.dirty, failed.policy, start.Add(93*time.Second))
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
	during := pollSource(context.Background(), s, retry.cache, retry.archive, retry.cache.entries, start.Add(93*time.Second), true, retry.policy, start.Add(124*time.Second))
	if !during.dirty || !during.rebased {
		t.Fatal("activity beyond archive barrier was treated as fully durable")
	}
	caught := pollSource(context.Background(), s, during.cache, during.archive, during.cache.entries, start.Add(124*time.Second), during.dirty, during.policy, start.Add(155*time.Second))
	if caught.dirty || !caught.rebased || len(caught.archive) != 606 {
		t.Fatal("idle follow-up did not catch archive barrier tail")
	}
	// No record mutation is needed to apply a changed retention policy.
	s.config.Days = 0
	policy := pollSource(context.Background(), s, caught.cache, caught.archive, caught.cache.entries, start.Add(155*time.Second), false, caught.policy, start.Add(186*time.Second))
	if !policy.rebased || policy.policy.Days != 0 {
		t.Fatal("policy change did not invalidate archive baseline")
	}
	s.config.Save = false
	off := pollSource(context.Background(), s, policy.cache, policy.archive, policy.cache.entries, start, false, policy.policy, start.Add(217*time.Second))
	if off.rebased || !off.dirty {
		t.Fatal("disabled saving read archive or discarded policy dirty flag")
	}
	s.config.Save = true
	on := pollSource(context.Background(), s, off.cache, off.archive, off.cache.entries, start, off.dirty, off.policy, start.Add(248*time.Second))
	if !on.rebased || on.dirty {
		t.Fatal("reenabled saving did not converge on idle archive")
	}
	s.during = func() { s.config.Files = 2 }
	changed := pollSource(context.Background(), s, on.cache, on.archive, on.cache.entries, start, true, on.policy, start.Add(279*time.Second))
	if !changed.rebased || !changed.dirty || changed.policy.Files == s.config.Files {
		t.Fatal("policy change during archive read lost pending reconciliation")
	}
	settled := pollSource(context.Background(), s, changed.cache, changed.archive, changed.cache.entries, start.Add(279*time.Second), changed.dirty, changed.policy, start.Add(310*time.Second))
	if !settled.rebased || settled.dirty || settled.policy != s.config {
		t.Fatal("idle follow-up failed to reconcile changed archive policy")
	}
}
