// Package readwait decides which read may replace the content a page shows. It
// knows a read only by the generation of the job that runs it, and leaves the
// awaited target to its user.
package readwait

type Phase uint8

const (
	Idle Phase = iota
	Parked
	Reading
	Stopped
)

type Wait struct {
	phase Phase
	read  uint64
}

func (w Wait) Phase() Phase { return w.phase }

// Pending reports a target that has yet to replace the shown content.
func (w Wait) Pending() bool { return w.phase != Idle }

func (w Wait) Reading(read uint64) bool { return w.phase == Reading && w.read == read }

// Owns also accepts a read that has just failed, whose receipt is still due.
func (w Wait) Owns(read uint64) bool { return read != 0 && w.read == read }

// Park waits for a target without reading it. A read that is still running for
// an earlier target no longer owns the wait.
func (w *Wait) Park() { *w = Wait{phase: Parked} }

func (w *Wait) Begin(read uint64) { *w = Wait{phase: Reading, read: read} }

// Stop ends a read whose target is kept to be saved or retried. It does not
// start again by itself.
func (w *Wait) Stop(read uint64) {
	if w.Reading(read) {
		w.phase = Stopped
	}
}

// Drop ends a read and reports whether its target goes with it.
func (w *Wait) Drop(read uint64) bool {
	if !w.Reading(read) {
		return false
	}
	w.phase = Idle
	return true
}

func (w *Wait) Clear() { *w = Wait{} }
