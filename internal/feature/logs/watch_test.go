package logs

import (
	"context"
	"errors"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
)

func TestWatchEndsWithItsConsole(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	h.env.Clock = true
	w := l.own(h, h.store)
	if w.timer == nil || l.own(h, h.store) != w {
		t.Fatal("one console is watched twice")
	}
	h.replace()
	next := l.own(h, h.store)
	if next == w || w.ctx.Err() == nil || w.store != nil || w.timer != nil {
		t.Fatal("the watch of another console goes on")
	}
	l.Release()
	if next.ctx.Err() == nil || next.store != nil || next.timer != nil || l.watch != nil {
		t.Fatal("the watch goes on")
	}
	// Nothing left of a watch may read again.
	if l.pulse(h, next, time.Now()); len(h.work) != 0 {
		t.Fatal("read after its end")
	}
}

func TestPulseWaitsForItsTurn(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	l.own(h, h.store)
	now := time.Now()
	for name, set := range map[string]func(){
		"a command runs": func() { h.env.Busy = true }, "the store is read": func() { l.task.Busy = true },
		"the last pulse runs": func() { l.follow.Busy = true }, "a second has not passed": func() { l.polled = now.Add(-time.Second / 2) },
	} {
		set()
		if l.Pulse(h, now); len(h.work) != 0 {
			t.Fatal("read although", name)
		}
		h.env.Busy, l.task, l.follow, l.polled = false, cmdexec.Slot{}, cmdexec.Slot{}, time.Time{}
	}
	if l.Pulse(h, now); len(h.work) != 1 {
		t.Fatal("did not read")
	}
}

func TestIdlePulseKeepsAFailedArchive(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	partial := NewSnapshot(h.store.Run(), nil, nil)
	partial.complete, partial.policy = false, h.store.Config()
	l.Adopt(partial)
	l.own(h, h.store)
	l.Pulse(h, partial.captured)
	h.next(t)()
	if l.content.complete || l.content.failure != "archive-read-failed" {
		t.Fatal("reading memory claimed to have read the archive")
	}
}

func TestLatePulseIsDropped(t *testing.T) {
	for name, change := range map[string]func(h *fakeHost){
		"console": (*fakeHost).replace,
		"closed":  func(h *fakeHost) { h.engine.State = h.engine.State.Closed() },
		"store":   func(h *fakeHost) { h.store = diagnostic.New() },
		"policy": func(h *fakeHost) {
			c := h.store.Config()
			c.Days++
			h.store.Configure(c)
		},
		"released": func(h *fakeHost) { h.engine.Release() },
		"closing":  func(h *fakeHost) { h.closing = true },
	} {
		h := fixture(t)
		_, finish := h.store.Begin(t.Context(), "", "git", "log")
		finish("ok", 0)
		h.engine.own(h, h.store)
		h.engine.Pulse(h, time.Now())
		late, before := h.next(t), h.engine.content.version
		change(h)
		if late(); h.engine.content.version != before {
			t.Fatal("installed after a change of", name)
		}
	}
}

func TestWorkEndsWithItsWatch(t *testing.T) {
	h := fixture(t)
	w := h.engine.own(h, h.store)
	if _, err := w.work(func(ctx context.Context) (func(), error) {
		h.engine.Release()
		select {
		case <-ctx.Done():
			return nil, nil
		case <-time.After(5 * time.Second):
			return nil, errors.New("still reading")
		}
	})(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestPollChangesTheVersionOnlyWithTheContent(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	run, now := h.store.Run(), time.Now()
	same := poll{cache: l.content.live}
	before := l.content.version
	if l.installPoll(run, same, now); l.content.version != before {
		t.Fatal("an unchanged list was drawn again")
	}
	failed := same
	failed.rebased, failed.err = true, errors.New("no archive")
	if l.installPoll(run, failed, now); l.content.version != before+1 || l.content.complete || l.content.failure != "archive-read-failed" {
		t.Fatal("hid that the archive could not be read", l.content.failure)
	}
	if l.installPoll(run, failed, now); l.content.version != before+1 {
		t.Fatal("reported the same failure again")
	}
	read := same
	read.rebased = true
	if l.installPoll(run, read, now); l.content.version != before+2 || !l.content.complete || l.content.failure != "" {
		t.Fatal("still reports a failure that is over", l.content.failure)
	}
}
