// Package keyboard moves the focus between the regions of the window, and says
// which shortcuts work everywhere in it.
package keyboard

// Request asks for the focus to move to a region. Identity tells what the
// region showed when it was asked for.
type Request struct{ Target, Key, Identity string }

// State is the last request for the focus. It waits until the window is drawn,
// which moves the focus. The other methods return a changed copy.
type State struct {
	serial  uint64
	waiting Request
	failure string
}

// Serial counts the requests.
func (s State) Serial() uint64 { return s.serial }

// Waiting is the request that the window has not carried out yet, if any.
func (s State) Waiting() Request { return s.waiting }

func (s State) asked(v Request) State { return State{serial: s.serial + 1, waiting: v} }

// GivenUp gives the request up, because the user has gone elsewhere.
func (s State) GivenUp() State {
	s.waiting = Request{}
	return s
}

// Checked drops the request when its region is gone, covered, or shows
// something else than when it was asked for.
func (s State) Checked(place Place, identity func(target, key string) string) State {
	v := s.waiting
	if v.Key == "" || place.holds(v.Key) && !place.Covered && !place.Palette && v.Identity != "" && identity(v.Target, v.Key) == v.Identity {
		return s
	}
	return s.GivenUp()
}

// Done ends the request that the window carried out, with the reason if the
// focus could not move.
func (s State) Done(serial uint64, identity, failure string) State {
	if s.waiting.Key == "" || serial != s.serial || identity != s.waiting.Identity {
		return s
	}
	s.waiting = Request{}
	if failure != "" {
		s.failure = failure
	}
	return s
}
