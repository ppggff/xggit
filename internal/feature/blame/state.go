package blame

import (
	"iter"
	"math"
	"slices"

	"xggit/internal/blameview"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/readwait"
	"xggit/internal/rowset"
	"xggit/internal/stdwidgets"
)

// Target is what a page waits to show. Line and Row name the selected
// line: Line, if it is not 0, finds it in content that has been read anew. Reveal
// scrolls to it. Unverified marks a saved location whose repository has not been
// opened yet.
type Target struct {
	Location, Revision, Path string
	Line, Row                int
	Reveal, Unverified       bool
}

// State is what a page shows and what it waits to show instead. A read changes
// the first only once it has a result. The methods that change something return
// a changed copy.
type State struct {
	row     int // of the selected line
	content Content
	shown   bool

	next Target
	wait readwait.Wait

	position stdwidgets.ListPosition
	version  uint64
	delivery blameview.Delivery
}

func New() State { return State{row: -1} }

// Awaiting forgets what is shown and waits for a target to be read.
func (s State) Awaiting(next Target) State {
	s.row, s.content, s.shown = next.Row, Content{}, false
	s.next = next
	s.wait.Park()
	return s
}

// WithRead follows a read of the target. What is shown stays until it has a
// result.
func (s State) WithRead(next Target, read uint64) State {
	s.next = next
	s.wait.Begin(read)
	return s
}

// WithoutRead ends a read that failed or was canceled. A page with nothing shown
// keeps its target, because that is all it has to save or to try again.
func (s State) WithoutRead(read uint64) State {
	if !s.shown {
		s.wait.Stop(read)
	} else if s.wait.Drop(read) {
		s.next = Target{}
	}
	return s
}

// WithContent shows what was read. The page keeps its scroll position, however
// far it has been scrolled meanwhile, unless the target asks to be revealed.
func (s State) WithContent(next Target, content Content) State {
	s.row, s.content, s.shown = content.rowOf(next), content, true
	position := s.position
	if next.Reveal && s.row >= 0 {
		position = stdwidgets.ListPosition{Row: s.row}
	}
	s.next = Target{}
	s.wait.Clear()
	return s.MovedTo(position)
}

func (s State) Reading(read uint64) bool { return s.wait.Reading(read) }

// Restoring returns a saved target whose repository is not confirmed yet.
func (s State) Restoring() (Target, bool) {
	return s.next, s.wait.Pending() && s.next.Unverified
}

func (s State) Phase() readwait.Phase { return s.wait.Phase() }

func (s State) Shown() bool { return s.shown }

func (s State) Count() int       { return s.content.Len() }
func (s State) HasContent() bool { return s.content.lines != nil }
func (s State) Identity() rowset.Identity[gitread.BlameLine] {
	return rowset.IdentityOf(s.content.lines)
}
func (s State) All() iter.Seq[gitread.BlameLine] { return slices.Values(s.content.lines) }
func (s State) Lines() []gitread.BlameLine       { return s.content.Lines() }

// Row is the index of the selected line, or one that no line has.
func (s State) Row() int { return s.row }

func (s State) WithRow(row int) State {
	s.row = row
	return s
}

func (s State) Selected() (gitread.BlameLine, bool) {
	if row := s.row; row >= 0 && row < len(s.content.lines) {
		return s.content.lines[row], true
	}
	return gitread.BlameLine{}, false
}

func (s State) SelectedLine() int {
	line, _ := s.Selected()
	return line.Line
}

// RowOf finds a line by its number in the file.
func (s State) RowOf(line int) (int, bool) {
	for i, v := range s.content.lines {
		if v.Line == line {
			return i, true
		}
	}
	return -1, false
}

// GroupRow returns the first row of the neighbouring group of lines that come
// from another commit, or the selected row when there is none.
func (s State) GroupRow(delta int) int {
	lines, row := s.content.lines, s.row
	if len(lines) == 0 {
		return -1
	}
	if row < 0 || row >= len(lines) {
		return 0
	}
	for i := row + delta; i >= 0 && i < len(lines); i += delta {
		if lines[i].OID != lines[row].OID {
			for delta < 0 && i > 0 && lines[i-1].OID == lines[i].OID {
				i--
			}
			return i
		}
	}
	return row
}

func (s State) Position() stdwidgets.ListPosition { return s.position }

// WithPosition records where the list has been scrolled to.
func (s State) WithPosition(position stdwidgets.ListPosition) State {
	s.position = position
	return s
}

// MovedTo asks the list to take a position.
func (s State) MovedTo(position stdwidgets.ListPosition) State {
	position.Row = max(0, position.Row)
	if !(position.Offset >= 0) || math.IsInf(position.Offset, 0) {
		position.Offset = 0
	}
	s.position = position
	s.version++
	s.delivery = blameview.Delivery{}
	return s
}

// RevealedTo asks the list to scroll just far enough to show a row.
func (s State) RevealedTo(row int) State {
	s.version++
	s.delivery = blameview.Delivery{Version: s.version, Row: row}
	return s
}

// Version counts what the list has been asked for. A position it reports for an
// earlier count is out of date.
func (s State) Version() uint64 { return s.version }

// Delivery is the row that the list has yet to scroll to.
func (s State) Delivery() blameview.Delivery { return s.delivery }

func (s State) WithDelivered(version uint64) State {
	if s.delivery.Version == version {
		s.delivery = blameview.Delivery{}
	}
	return s
}

// Document is what is shown, under the names of the page.
func (s State) Document(values blameview.DocumentValues) blameview.Document {
	return s.content.document.WithValues(values)
}

// Saved is where the list is scrolled to in the workspace file.
type Saved struct{ Blame stdwidgets.ListPosition }

func Restore(v Saved) State { return New().MovedTo(v.Blame) }

func (s State) Save() Saved { return Saved{Blame: s.position} }

// Selection is the selected line in the workspace file. The number finds the
// line again if there is one, and otherwise the row does.
type Selection struct{ line, row int }

type SavedSelection struct{ BlameLine, BlameRow int }

func RestoreSelection(v SavedSelection) Selection { return Selection{v.BlameLine, v.BlameRow} }

func (v Selection) Save() SavedSelection { return SavedSelection{v.line, v.row} }

// Selection of a page that still waits for a saved target is the saved one.
func (s State) Selection() Selection {
	if next, waiting := s.Restoring(); waiting {
		return Selection{next.Line, next.Row}
	}
	return Selection{s.SelectedLine(), s.row}
}

func (s State) WithSelection(v Selection) State { return s.WithRow(v.row) }

// Of returns the target with that line selected.
func (v Selection) Of(target Target) Target {
	target.Line, target.Row = v.line, v.row
	return target
}

var (
	savedPosition  = feature.NewPart("AppPageReading", Restore)
	savedSelection = feature.NewPart("AppSavedPage", RestoreSelection)
)
