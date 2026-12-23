package app

type slotPhase uint8

const (
	slotIdle slotPhase = iota
	slotParked
	slotReading
	slotStopped
)

// slotWait is the waiting half of a slot: the state that replaces what is shown
// once its own read succeeds. Restoring a saved page is the same thing with
// nothing shown yet. It knows a read only by the generation of the job that
// runs it.
type slotWait[S any] struct {
	next  S
	phase slotPhase
	read  uint64
}

// park replaces any waiting state without reading it. A read that is still
// running for the old one no longer owns the slot.
func (w *slotWait[S]) park(next S) { *w = slotWait[S]{next: next, phase: slotParked} }

func (w *slotWait[S]) begin(next S, read uint64) {
	*w = slotWait[S]{next: next, phase: slotReading, read: read}
}

func (w *slotWait[S]) reading(read uint64) bool { return w.phase == slotReading && w.read == read }

// owns also accepts a read that has just failed, whose receipt is still due.
func (w *slotWait[S]) owns(read uint64) bool { return read != 0 && w.read == read }

// waiting returns the state a read has yet to replace the shown one with.
func (w *slotWait[S]) waiting() (S, bool) { return w.next, w.phase != slotIdle }

// stop ends a read but keeps its target to be saved or retried. It does not
// start again by itself.
func (w *slotWait[S]) stop(read uint64) {
	if w.reading(read) {
		w.phase = slotStopped
	}
}

// drop ends a read together with its target.
func (w *slotWait[S]) drop(read uint64) {
	if w.reading(read) {
		*w = slotWait[S]{read: read}
	}
}

func (w *slotWait[S]) clear() { *w = slotWait[S]{} }

// contentSlot holds one independently read content of a page. The shown half
// pairs a state with the content read for it, and a read never changes it
// before it has a result.
type contentSlot[S, C any] struct {
	slotWait[S]
	state   S
	content C
	shown   bool
}

// park also forgets the shown content.
func (s *contentSlot[S, C]) park(next S) {
	*s = contentSlot[S, C]{state: next}
	s.slotWait.park(next)
}

func (s *contentSlot[S, C]) show(state S, content C) {
	*s = contentSlot[S, C]{state: state, content: content, shown: true}
}

// drop ends a failed or canceled read. Shown content stays as it was. A slot
// with nothing shown keeps its target, because that is all the page has to
// save or retry.
func (s *contentSlot[S, C]) drop(read uint64) {
	if s.shown {
		s.slotWait.drop(read)
	} else {
		s.slotWait.stop(read)
	}
}
