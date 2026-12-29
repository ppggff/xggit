package history

import (
	"fmt"
	"math"
	"xggit/internal/historyview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewstate"
)

func RestorePosition(position stdwidgets.ListPosition) stdwidgets.ListPosition {
	if math.IsNaN(position.Offset) || math.IsInf(position.Offset, 0) {
		position.Offset = 0
	}
	position.Row = max(0, position.Row)
	position.Offset = max(0, position.Offset)
	return position
}
func (s State) ReadingRowsToken(instance uint64) string {
	return fmt.Sprintf("history-rows:%d:%s:%d", instance, s.RowsKey(), s.Visible())
}

func VisitCursor(cursor, commit string) string {
	if cursor == "" {
		return commit
	}
	return cursor
}
func (s State) VisitedRow() (int, bool) { return s.Row(), s.Row() >= 0 }

// A released scene can deliver a newer scroll or graph offset, never a
// different column layout, draft, commit or selection.
func (s State) WithFinalPose(native historyview.Reading, versions ReadingVersions) State {
	if native.Version == versions.List {
		s = s.WithPosition(native.Position)
	}
	if native.GraphVersion == versions.Graph {
		s = s.WithGraphX(native.GraphX)
	}
	if native.ConditionVersion == versions.Conditions {
		s = s.WithConditionX(native.ConditionX).WithConditionY(native.ConditionY)
	}
	return s
}

type AcceptedReading struct {
	List, Graph, Viewport, Conditions, Reveal bool
}

// A transient negative inset cannot replace the last laid out position.
// Primitive reading never rejects a semantic intent from a valid scene.
func (versions ReadingVersions) Accept(model, reading historyview.Reading, count int, comparing bool, viewport float32, findReveal, serial uint64) AcceptedReading {
	position := reading.Position
	v := AcceptedReading{Reveal: findReveal != 0 && reading.RevealSerial == findReveal && reading.RevealSerial == serial}
	if comparing {
		return v
	}
	v.List = reading.Version == model.Version && reading.Version == versions.List && position.Row >= 0 && position.Row < max(1, count) && viewstate.ValidCoordinate(position.Offset)
	if reading.GraphVersion == model.GraphVersion && reading.GraphVersion == versions.Graph {
		v.Graph = viewstate.ValidCoordinate(float64(reading.GraphX))
		v.Viewport = viewstate.ValidCoordinate(float64(viewport))
	}
	v.Conditions = reading.ConditionVersion == model.ConditionVersion && reading.ConditionVersion == versions.Conditions && viewstate.ValidCoordinate(float64(reading.ConditionX)) && viewstate.ValidCoordinate(float64(reading.ConditionY))
	return v
}
