package logs

import (
	"context"
	"time"

	"xggit/internal/diagnostic"
)

// watch follows one store for as long as one session of the console is open.
type watch struct {
	store  *diagnostic.Store
	epoch  uint64
	ctx    context.Context
	cancel context.CancelFunc
	timer  *time.Timer
}

func (l *Engine) watching(h Host, w *watch) bool {
	return w != nil && l.watch == w && !h.Closing() && l.State.Open() && l.State.Session() == w.epoch && w.store != nil && h.Store() == w.store && w.ctx.Err() == nil
}

// release ends the watch and what it is reading.
func (l *Engine) release() {
	w := l.watch
	l.watch = nil
	if w == nil {
		return
	}
	w.cancel()
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	w.store = nil
}

// Release ends the watch of a console that Close has hidden.
func (l *Engine) Release() { l.release() }

// own watches the store for the session that is open now.
func (l *Engine) own(h Host, store *diagnostic.Store) *watch {
	if w := l.watch; l.watching(h, w) && w.store == store {
		return w
	}
	l.release()
	ctx, cancel := context.WithCancel(context.Background())
	w := &watch{store: store, epoch: l.State.Session(), ctx: ctx, cancel: cancel}
	l.watch = w
	l.schedule(h, w)
	return w
}

func (l *Engine) schedule(h Host, w *watch) {
	if !h.Environment().Clock || !l.watching(h, w) {
		return
	}
	ctx := w.ctx
	w.timer = time.AfterFunc(time.Second, func() {
		if ctx.Err() != nil {
			return
		}
		h.Post(func() {
			if !l.watching(h, w) {
				if l.watch == w {
					l.release()
				}
				return
			}
			l.pulse(h, w, time.Now())
			l.schedule(h, w)
		})
	})
}

// Pulse reads what is new, as the clock of a native window does every second.
func (l *Engine) Pulse(h Host, now time.Time) { l.pulse(h, l.watch, now) }

func (l *Engine) pulse(h Host, w *watch, now time.Time) {
	if !l.watching(h, w) || h.Environment().Busy || l.task.Busy || l.follow.Busy || !l.polled.IsZero() && now.Sub(l.polled) < time.Second {
		return
	}
	l.polled = now
	store, configuration := w.store, w.store.Config()
	c := l.content
	h.Background("", &l.follow, w.work(func(ctx context.Context) (func(), error) {
		found := pollSource(ctx, store, c.live, c.archive, c.entries, c.read, c.dirty, c.policy, now)
		return func() {
			if l.watching(h, w) && store.Config() == configuration {
				l.installPoll(store.Run(), found, now)
			}
		}, nil
	}))
}

// work also ends when the watch does.
func (w *watch) work(do func(context.Context) (func(), error)) func(context.Context) (func(), error) {
	life := w.ctx
	return func(ctx context.Context) (func(), error) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer context.AfterFunc(life, cancel)()
		return do(ctx)
	}
}

func (l *Engine) installPoll(run string, found poll, now time.Time) {
	c := l.content
	changed := first(c.entries) != first(found.cache.entries) || len(c.entries) != len(found.cache.entries) || c.run != run
	c.dirty = found.dirty
	if found.rebased {
		c.read = now
		if found.err == nil {
			c.archive, c.policy = found.archive, found.policy
			l.archived = archiveFilter{}
			if c.failure == "archive-read-failed" {
				c.failure = ""
			}
			changed = changed || !c.complete
			c.complete = true
		} else {
			c.failure = "archive-read-failed"
			changed = changed || c.complete
			c.complete = false
		}
	}
	c.live, c.entries, c.captured, c.run = found.cache, found.cache.entries, now, run
	if changed {
		c.version++
	}
	l.content = c
	l.open()
}

// Resume reads the store for a console that has been restored open. It runs no
// command.
func (l *Engine) Resume(h Host) {
	now, store := h.Environment(), h.Store()
	if h.Closing() || !l.State.Open() || now.Busy || !now.Window || store == nil {
		return
	}
	w := l.own(h, store)
	configuration := store.Config()
	l.follow.Stop()
	h.Background("", &l.task, w.work(func(ctx context.Context) (func(), error) {
		found, err := read(ctx, store)
		return func() {
			if l.watching(h, w) && store.Config() == configuration {
				l.Adopt(found)
			}
		}, err
	}))
}
