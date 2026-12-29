package pages

import (
	"xggit/internal/readwait"
)

// DetailTarget is a value captured by one read. Mode and Side are
// identity tokens as well as values: do not coalesce equal requests.
type DetailTarget[P any] struct {
	Selected   bool
	Mode, Side *int
	Path       string
	Reading    *P
}

// PendingDetail owns the waiting half. Only the window can own the
// actual displayed page and the corresponding background jobs.
type PendingDetail[P any] struct{ slot[DetailTarget[P]] }

func (d PendingDetail[P]) ReopenFile(path string) PendingDetail[P] {
	next := d.next
	next.Path = path
	d = d.Park(next)

	return d
}
func (d PendingDetail[P]) ReopenAt(path string, reading *P) PendingDetail[P] {
	d = d.ReopenFile(path)
	d.next.Reading = reading

	return d
}
func (d PendingDetail[P]) PlacePending() bool { return d.next.Reading != nil && d.Pending() }

// A file-only read need not be waiting for a replacement detail. A
// deferred large file keeps its saved viewport even after a notice.
func (d PendingDetail[P]) SettleFile() PendingDetail[P] {
	if d.Phase() != readwait.Reading && !d.next.Selected && d.next.Mode == nil {
		reading := d.next.Reading
		d = d.Clear()
		d.next.Reading = reading
	}

	return d
}
func (d PendingDetail[P]) Retarget(selected bool) PendingDetail[P] {
	next := DetailTarget[P]{Selected: selected, Path: d.next.Path, Reading: d.next.Reading}
	if selected {
		d = d.Park(next)
	} else {
		d = d.Replace(next)
	}

	return d
}
func (d PendingDetail[P]) DropMode() PendingDetail[P] {
	d = d.Park(DetailTarget[P]{Selected: d.next.Selected})
	return d
}
func (d PendingDetail[P]) DropReading() PendingDetail[P] {
	d.next.Reading = nil
	return d
}
func (d PendingDetail[P]) KeepReading(reading *P) PendingDetail[P] {
	d.next.Reading = reading
	return d
}
func (d PendingDetail[P]) KeepPath(path string) PendingDetail[P] {
	d.next.Path = path
	return d
}
func (d PendingDetail[P]) ClearSide() PendingDetail[P] {
	d.next.Side = nil
	return d
}
func (d PendingDetail[P]) ExpectSelection(selected bool) PendingDetail[P] {
	d.next.Selected = selected
	return d
}
func (d PendingDetail[P]) ChangeSelection() PendingDetail[P] {
	d.next.Selected, d.next.Mode = true, nil
	return d
}

func (d PendingDetail[P]) Park(next DetailTarget[P]) PendingDetail[P] { d.park(next); return d }

func (d PendingDetail[P]) Begin(next DetailTarget[P], read uint64) PendingDetail[P] {
	d.begin(next, read)
	return d
}

func (d PendingDetail[P]) Replace(next DetailTarget[P]) PendingDetail[P] { d.replace(next); return d }

func (d PendingDetail[P]) Stop(read uint64) PendingDetail[P] { d.stop(read); return d }

func (d PendingDetail[P]) Clear() PendingDetail[P] { d.clear(); return d }

// ModeFor is the requested mode used by an upcoming read. The installed
// mode stays unchanged until publication.
func (d DetailTarget[P]) ModeFor(applied int) int {
	if d.Mode != nil {
		return *d.Mode
	}
	return applied
}

// Transition preserves only the selected identity and the applicable path.
// The exact pointer is used to retire just the originating request.
func (d PendingDetail[P]) Transition(changeMode bool, path string, mode, side *int) PendingDetail[P] {
	v := DetailTarget[P]{Selected: d.next.Selected, Path: d.next.Path, Side: side}
	if changeMode {
		v.Path, v.Mode, v.Side = path, mode, nil
	}
	return d.Park(v)
}

// FailedRequest discards only the pointer owned by a failed transition.
// An ordinary replacement also withdraws the old selection.
func (d PendingDetail[P]) FailedRequest(side, mode bool) PendingDetail[P] {
	switch {
	case side:
		d = d.ClearSide()
	case mode:
		d = d.Clear()
	default:
		d = d.Retarget(false)
	}
	return d.ExpectSelection(false)
}

// ReceivedDetail keeps the viewport needed by the next file installation.
// A shallow boundary has no file yet and must also remember its path.
func (d PendingDetail[P]) ReceivedDetail(primary, shallow, hasFile bool) PendingDetail[P] {
	waiting := d.next
	if primary {
		d = d.Clear()
		if shallow || hasFile {
			d = d.KeepReading(waiting.Reading)
		}
	}
	if shallow {
		d = d.KeepPath(waiting.Path)
	}
	return d
}
