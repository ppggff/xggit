package body

import (
	"math"

	"xggit/internal/filebodyview"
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
