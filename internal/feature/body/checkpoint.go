package body

import (
	"xggit/internal/stdreader"
)

// Preserve editable reader controls while dropping coordinates that referred to
// a different text, including the saved search range and the goto return point.
func withoutTextPosition(r stdreader.ReadingState, liveViewport bool) stdreader.ReadingState {
	r.Selections, r.FindScope, r.Folds, r.GoToOrigin = nil, nil, nil, nil
	if !liveViewport {
		r.X, r.Y, r.AnchorLine, r.AnchorOffset = 0, 0, 0, 0
	}
	r.InSelection = false
	return r
}

// SavedDocument is considered only after the app has matched the file
// identity. The source and diff have independent content digests.
type SavedDocument struct {
	Code                                 *stdreader.ReadingState
	Diff                                 *stdreader.DiffReadingState
	StaleSource, StaleDiff, LiveViewport bool
}

func (s State) WithSavedDocument(v SavedDocument) State {
	if s.Model() == nil {
		return s
	}
	reading := s.Reading()
	if v.Code != nil {
		reading.Code = *v.Code
		if v.StaleSource {
			reading.Code = withoutTextPosition(reading.Code, v.LiveViewport)
		}
	}
	if v.Diff != nil {
		reading.Diff = *v.Diff
		if v.StaleDiff {
			reading.Diff = stdreader.DiffReadingState{OldActive: v.Diff.OldActive, ExpandUnchanged: v.Diff.ExpandUnchanged}
			if v.LiveViewport {
				reading.Diff.Y = v.Diff.Y
			}
			for i, side := range v.Diff.Sides {
				reading.Diff.Sides[i] = withoutTextPosition(side, v.LiveViewport)
			}
		}
	}
	return s.WithReading(reading)
}
