package app

type slotPhase uint8

const (
	slotIdle slotPhase = iota
	slotParked
	slotReading
	slotStopped
)

// contentSlot holds one independently read content of a page. The shown half
// pairs a state with the content read for it. The waiting half is the state
// that replaces it once its own read succeeds, so a read never changes what is
// on screen before it has a result. Restoring a saved page is the same thing
// with nothing shown yet. A slot is a value: it knows a read only by the
// generation of the job that runs it.
type contentSlot[S, C any] struct {
	state   S
	content C
	shown   bool
	next    S
	phase   slotPhase
	read    uint64
}

// park forgets the shown content and waits for next without reading it.
func (s *contentSlot[S, C]) park(next S) {
	*s = contentSlot[S, C]{state: next, next: next, phase: slotParked}
}

// begin replaces any waiting state. The shown half stays until show.
func (s *contentSlot[S, C]) begin(next S, read uint64) {
	s.next, s.phase, s.read = next, slotReading, read
}

func (s *contentSlot[S, C]) reading(read uint64) bool {
	return s.phase == slotReading && s.read == read
}

// waiting returns the state a read has yet to replace the shown one with.
func (s *contentSlot[S, C]) waiting() (S, bool) {
	return s.next, s.phase != slotIdle
}

func (s *contentSlot[S, C]) show(state S, content C) {
	*s = contentSlot[S, C]{state: state, content: content, shown: true}
}

// drop ends a failed or canceled read. Shown content stays as it was. A slot
// with nothing shown keeps its target, because that is all the page has to
// save or retry; it does not start again by itself.
func (s *contentSlot[S, C]) drop(read uint64) {
	if !s.reading(read) {
		return
	}
	if !s.shown {
		s.phase = slotStopped
		return
	}
	var none S
	s.next, s.phase, s.read = none, slotIdle, 0
}
