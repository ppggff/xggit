// Package blamestate owns what one page shows of a file's line origins: the
// annotated lines, the selected one, the viewport, and the state a read has yet
// to replace them with. It holds values only: it reads no repository, starts no
// tasks and does not know the commands or components that use it.
package blamestate

import (
	"math"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/blameview"
	"xggit/internal/gitread"
	"xggit/internal/readwait"
	"xggit/internal/stdwidgets"
)

// Target is what a page shows or waits to show. Line and Row name the
// selection; Row is live while shown, and Line finds it again in content that
// has been read anew. Reveal scrolls to it. Unverified marks a saved location
// whose repository has not been opened yet.
type Target struct {
	Location, Revision, Path string
	Line, Row                int
	Reveal, Unverified       bool
}

type Content struct {
	Lines  []gitread.BlameLine
	Tokens [][]editor.Token
}

func (c Content) rowOf(v Target) int {
	if v.Line > 0 {
		for i, line := range c.Lines {
			if line.Line == v.Line {
				return i
			}
		}
		return -1
	}
	if v.Row >= 0 && v.Row < len(c.Lines) {
		return v.Row
	}
	return -1
}

// State pairs the shown target with the content read for it. A read never
// changes that pair before it has a result. The component reports the viewport,
// which is kept apart so that scrolling replaces nothing else.
type State struct {
	target  Target
	content Content
	shown   bool

	next Target
	wait readwait.Wait

	document blameview.Document
	position stdwidgets.ListPosition
	version  uint64
	delivery blameview.Delivery
}

func New() State { return State{target: Target{Row: -1}} }

// Park waits for a target and forgets the shown content.
func (s *State) Park(next Target) {
	s.target, s.content, s.shown = next, Content{}, false
	s.document = blameview.Document{}
	s.next = next
	s.wait.Park()
}

// Begin follows a read. The shown content stays until it has a result.
func (s *State) Begin(next Target, read uint64) {
	s.next = next
	s.wait.Begin(read)
}

func (s *State) Reading(read uint64) bool { return s.wait.Reading(read) }

// Drop ends a failed or canceled read. A page with nothing shown keeps its
// target, because that is all it has to save or retry.
func (s *State) Drop(read uint64) {
	if !s.shown {
		s.wait.Stop(read)
	} else if s.wait.Drop(read) {
		s.next = Target{}
	}
}

// Restoring returns a saved target whose repository is not confirmed yet.
func (s *State) Restoring() (Target, bool) {
	return s.next, s.wait.Pending() && s.next.Unverified
}

func (s *State) Phase() readwait.Phase { return s.wait.Phase() }

// Show installs content. The viewport belongs to the page, not to the read:
// whatever was scrolled meanwhile stays unless the target asks to be revealed.
func (s *State) Show(next Target, content Content) {
	next.Row = content.rowOf(next)
	position := s.position
	if next.Reveal && next.Row >= 0 {
		position = stdwidgets.ListPosition{Row: next.Row}
	}
	next.Line, next.Reveal, next.Unverified = 0, false, false
	s.target, s.content, s.shown = next, content, true
	s.next = Target{}
	s.wait.Clear()
	s.document = blameview.Document{}
	s.MoveTo(position)
}

func (s *State) Shown() bool { return s.shown }

// Lines returns the shown lines, which callers must not change.
func (s *State) Lines() []gitread.BlameLine { return s.content.Lines }

func (s *State) Row() int       { return s.target.Row }
func (s *State) Select(row int) { s.target.Row = row }

func (s *State) Selected() (gitread.BlameLine, bool) {
	if row := s.target.Row; row >= 0 && row < len(s.content.Lines) {
		return s.content.Lines[row], true
	}
	return gitread.BlameLine{}, false
}

func (s *State) SelectedLine() int {
	line, _ := s.Selected()
	return line.Line
}

// RowOf finds a line by its number in the file.
func (s *State) RowOf(line int) (int, bool) {
	for i, v := range s.content.Lines {
		if v.Line == line {
			return i, true
		}
	}
	return -1, false
}

// GroupRow returns the first row of the neighbouring group of lines that come
// from another commit, or the selected row when there is none.
func (s *State) GroupRow(delta int) int {
	lines, row := s.content.Lines, s.target.Row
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

func (s *State) Position() stdwidgets.ListPosition { return s.position }

// Scrolled records the viewport the component reports.
func (s *State) Scrolled(position stdwidgets.ListPosition) { s.position = position }

// MoveTo asks the component to take over a viewport.
func (s *State) MoveTo(position stdwidgets.ListPosition) {
	position.Row = max(0, position.Row)
	if !(position.Offset >= 0) || math.IsInf(position.Offset, 0) {
		position.Offset = 0
	}
	s.position = position
	s.version++
	s.delivery = blameview.Delivery{}
}

// Reveal asks the component to scroll just far enough to show a row.
func (s *State) Reveal(row int) {
	s.version++
	s.delivery = blameview.Delivery{Version: s.version, Row: row}
}

func (s *State) Version() uint64              { return s.version }
func (s *State) Delivery() blameview.Delivery { return s.delivery }

func (s *State) Delivered(version uint64) {
	if s.delivery.Version == version {
		s.delivery = blameview.Delivery{}
	}
}

// Document projects the shown lines once for each identity. The caller names the
// file, which a page knows before anything is shown.
func (s *State) Document(values blameview.DocumentValues) blameview.Document {
	if s.document.Values().ID == values.ID {
		return s.document
	}
	rows := make([]blameview.Row, len(s.content.Lines))
	for i, line := range s.content.Lines {
		rows[i] = blameview.Row{Line: line.Line, OID: line.OID, Author: line.Author, Email: line.Email, Committer: line.Committer, CommitterEmail: line.CommitterEmail, Text: line.Text, Navigable: Navigable(line.OID), AuthorMenu: PersonKey(line.OID, "author"), CommitterMenu: PersonKey(line.OID, "committer")}
		if i < len(s.content.Tokens) {
			rows[i].Tokens = s.content.Tokens[i]
		}
	}
	s.document = blameview.NewDocument(values, rows)
	return s.document
}

// PersonKey names the menu of a line's author or committer.
func PersonKey(oid, role string) string { return oid + ":" + role }

// Navigable reports a commit that can be opened, unlike uncommitted lines.
func Navigable(oid string) bool {
	if len(oid) != 40 && len(oid) != 64 {
		return false
	}
	nonzero := false
	for _, r := range oid {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
		nonzero = nonzero || r != '0'
	}
	return nonzero
}
