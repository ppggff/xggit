package pages

import (
	"xggit/internal/pagekind"
	"xggit/internal/readwait"
)

// slot is the waiting half of a slot: the target that replaces what is
// shown once its own read succeeds. Restoring a saved page is the same thing
// with nothing shown yet.
type slot[S any] struct {
	next S
	wait readwait.Wait
}

// Park replaces any target without reading it.
func (w *slot[S]) park(next S) {
	w.next = next
	w.wait.Park()
}

// Replace changes the target, but content that waits for nothing does not start
// to wait.
func (w *slot[S]) replace(next S) {
	if w.wait.Pending() {
		w.park(next)
	} else {
		w.clear()
		w.next = next
	}
}

func (w *slot[S]) begin(next S, read uint64) {
	w.next = next
	w.wait.Begin(read)
}

func (w slot[S]) Phase() readwait.Phase    { return w.wait.Phase() }
func (w slot[S]) Reading(read uint64) bool { return w.wait.Reading(read) }
func (w slot[S]) Owns(read uint64) bool    { return w.wait.Owns(read) }

func (w *slot[S]) stop(read uint64) { w.wait.Stop(read) }

// Drop ends a read together with its target.
func (w *slot[S]) drop(read uint64) {
	if w.wait.Drop(read) {
		var none S
		w.next = none
	}
}

func (w *slot[S]) clear() { *w = slot[S]{} }

func (w slot[S]) Next() S       { return w.next }
func (w slot[S]) Pending() bool { return w.wait.Pending() }

// Primary is the list or repository reconstruction step. Keep a saved
// target after a failed read; ordinary targets are forgotten on failure.
type Primary[S any] struct{ slot[S] }

func (p Primary[S]) ResetForRestore(kind pagekind.Kind) (Primary[S], bool) {
	return p.Clear(), kind == pagekind.Blame
}
func (p Primary[S]) Start(next S, read uint64, busy, keep bool) (Primary[S], bool) {
	p = p.Begin(next, read)
	if !busy {
		p = p.Finish(read, keep)
	}
	return p, busy
}
func (p Primary[S]) Finish(read uint64, keep bool) Primary[S] {
	if keep {
		return p.Stop(read)
	}
	return p.Drop(read)
}

// The unverified primary record takes priority over a pending blame
// reading. Capture the live view only for the latter.
func PendingSnapshot[T any](unverified bool, saved *T, waiting func() bool, capture func() T) *T {
	if unverified {
		return saved
	}
	if waiting() {
		v := capture()
		return &v
	}
	return nil
}

func (p Primary[S]) Park(next S) Primary[S] { p.park(next); return p }

func (p Primary[S]) Begin(next S, read uint64) Primary[S] { p.begin(next, read); return p }

func (p Primary[S]) Replace(next S) Primary[S] { p.replace(next); return p }

func (p Primary[S]) Stop(read uint64) Primary[S] { p.stop(read); return p }

func (p Primary[S]) Drop(read uint64) Primary[S] { p.drop(read); return p }

func (p Primary[S]) Clear() Primary[S] { p.clear(); return p }

// PendingReading gives the unverified restore or pending blame precedence
// over a previously saved list. The owner keeps both snapshots.
func PendingReading[T any](restore, list *T) *T {
	if restore != nil {
		return restore
	}
	return list
}
