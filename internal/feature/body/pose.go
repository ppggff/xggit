package body

import (
	"math"
	"slices"

	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
	"xggit/internal/viewstate"
)

func validTextPose(reading stdreader.ReadingState, length int) bool {
	if length < 0 || reading.AnchorLine < 0 ||
		!viewstate.ValidCoordinate(float64(reading.X)) || !viewstate.ValidCoordinate(reading.Y) ||
		math.IsNaN(reading.AnchorOffset) || math.IsInf(reading.AnchorOffset, 0) {
		return false
	}
	for _, selection := range reading.Selections {
		if selection.Anchor < 0 || selection.Head < 0 || selection.Anchor > length || selection.Head > length {
			return false
		}
	}
	return true
}
func (s State) textLength(target string) int {
	if s.model == nil {
		return -1
	}
	n, err := s.model.Length(target)
	if err != nil {
		return -1
	}
	return n
}

// AcceptsPose checks every loaded side. A report for a hidden side must
// not be allowed to install coordinates for a different document.
func (s State) AcceptsPose(reading filebodyview.Reading, imageX, imageY float32) bool {
	if s.model.HasSource() && !validTextPose(reading.Code, s.textLength("source")) {
		return false
	}
	if s.model.HasPatch() && (!validTextPose(reading.Diff.Sides[0], s.textLength("old")) ||
		!validTextPose(reading.Diff.Sides[1], s.textLength("new")) ||
		!viewstate.ValidCoordinate(reading.Diff.Y)) {
		return false
	}
	return viewstate.ValidCoordinate(float64(imageX)) && viewstate.ValidCoordinate(float64(imageY))
}

// ReadingAt takes placement from the native report. Search, folds and
// expanded regions still belong to the last accepted command.
func (s State) ReadingAt(kind string, reading filebodyview.Reading) filebodyview.Reading {
	value := s.Reading()
	if kind == "source" && s.model.HasSource() {
		value.Code = readingcontrol.Placed(value.Code, reading.Code)
	}
	if kind == "diff" && s.model.HasPatch() {
		for i := range value.Diff.Sides {
			value.Diff.Sides[i] = readingcontrol.Placed(value.Diff.Sides[i], reading.Diff.Sides[i])
		}
		value.Diff.Y, value.Diff.OldActive = reading.Diff.Y, reading.Diff.OldActive
		value.Diff.Selected, value.Diff.HasSelection = reading.Diff.Selected, reading.Diff.HasSelection
	}
	return value
}

// WithPose stores a detached reading. ReadingAt already owns the copy.
func (s State) WithPose(kind string, reading filebodyview.Reading, imageX, imageY float32) State {
	s = s.At(imageX, imageY)
	if s.model != nil {
		v := s.ReadingAt(kind, reading)
		s.pose = &v
	}
	return s
}

// AtViewport takes only the accepted placement from the departing reader.
// The visit retains its own drafts, folds and revealed ranges.
func (d Documents) AtViewport(s State) (Documents, bool) {
	if s.pose == nil {
		return d, false
	}
	return d.placed(documentPositions(s, s.pose))
}

// Revisit is the reverse operation for an already loaded document. It never
// replays a reveal or resets the live reader's editing controls.
func (d Documents) Revisit(s State) filereading.Position {
	live := s.Reading()
	next, moved := documentPositions(s, &live).placed(d)
	if !moved {
		return filereading.Position{}
	}
	if next.Code != nil {
		live.Code = *next.Code
	}
	if next.Diff != nil {
		live.Diff = *next.Diff
	}
	return filereading.Position{Reposition: true, Reading: live}
}

func documentPositions(s State, reading *filebodyview.Reading) Documents {
	var d Documents
	if s.model != nil {
		d.SourceDigest, d.DiffDigest = s.model.Document().ReadingDigests()
		if s.model.HasSource() {
			d.Code = &reading.Code
		}
		if s.model.HasPatch() {
			d.Diff = &reading.Diff
		}
	}
	return d
}

func (d Documents) placed(seen Documents) (Documents, bool) {
	moved := false
	if d.Code != nil && seen.Code != nil && d.SourceDigest == seen.SourceDigest && !samePlacement(*d.Code, *seen.Code) {
		code := readingcontrol.Placed(*d.Code, *seen.Code)
		d.Code = &code
		moved = true
	}
	if v, b := d.Diff, seen.Diff; v != nil && b != nil && d.DiffDigest == seen.DiffDigest && !sameDiffPlacement(*v, *b) {
		diff := *v
		for i := range diff.Sides {
			diff.Sides[i] = readingcontrol.Placed(diff.Sides[i], b.Sides[i])
		}
		diff.Y, diff.OldActive = b.Y, b.OldActive
		diff.Selected, diff.HasSelection = b.Selected, b.HasSelection
		d.Diff = &diff
		moved = true
	}
	return d, moved
}

func samePlacement(a, b stdreader.ReadingState) bool {
	return a.X == b.X && a.Y == b.Y && a.AnchorLine == b.AnchorLine && a.AnchorOffset == b.AnchorOffset && slices.Equal(a.Selections, b.Selections)
}

func sameDiffPlacement(a, b stdreader.DiffReadingState) bool {
	return a.Y == b.Y && a.OldActive == b.OldActive && a.Selected == b.Selected && a.HasSelection == b.HasSelection &&
		samePlacement(a.Sides[0], b.Sides[0]) && samePlacement(a.Sides[1], b.Sides[1])
}
