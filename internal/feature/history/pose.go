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

// ReadingFrame identifies the live page independently of the captured
// snapshot. Comparison rows have their own identity and do not own scroll.
type ReadingFrame struct {
	Projection                         string
	Instance, FindReveal, RevealSerial uint64
	Versions                           ReadingVersions
}

func (s State) AcceptFrame(frame historyview.Snapshot, current ReadingFrame, reading historyview.Reading, viewport float32, restoring func() bool) AcceptedReading {
	projection, comparing, model := frame.ReadingIdentity()
	if current.Projection != projection || reading.Rows != model.Rows || !comparing && reading.Rows != s.ReadingRowsToken(current.Instance) {
		return AcceptedReading{}
	}
	count := frame.Count()
	if count == 0 && restoring() {
		return AcceptedReading{}
	}
	return current.Versions.Accept(model, reading, count, comparing, viewport, current.FindReveal, current.RevealSerial)
}

func (s State) WithLivePose(reading historyview.Reading, accepted AcceptedReading) State {
	if accepted.List {
		s = s.WithPosition(reading.Position)
	}
	if accepted.Graph {
		s = s.WithGraphX(reading.GraphX)
	}
	if accepted.Conditions {
		s = s.WithConditionX(reading.ConditionX).WithConditionY(reading.ConditionY)
	}
	return s
}
