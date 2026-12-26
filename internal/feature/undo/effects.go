package undo

import (
	"xggit/internal/cmdkernel"
)

// Scalar association and actual stack transition only; the inverse remains in
// savedUndo and is never reconstructed from this public target.
type Transition struct {
	EntryID    string     `json:"entryId"`
	Kind       string     `json:"kind"`
	Repository string     `json:"repository"`
	Position   string     `json:"position"`
	Past       int        `json:"pastCount"`
	Future     int        `json:"futureCount"`
	PayloadKey string     `json:"payloadKey"`
	StateKey   string     `json:"stateKey"`
	Origin     *Reference `json:"origin,omitempty"`
}

var UndoFact = cmdkernel.NewFactWith(200, "undo", Transition.clone, Transition.equal)

func (v Transition) clone() Transition {
	v.Origin = CloneReference(v.Origin)
	return v
}

func (v Transition) equal(other Transition) bool { return cmdkernel.Key(v) == cmdkernel.Key(other) }

func Applied(redo bool) string {
	if redo {
		return "redo.applied"
	}
	return "undo.applied"
}

func Target[T Record[T]](repository string, c T) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{UndoFact.Of(&Transition{Kind: c.Metadata().Kind, Repository: repository, PayloadKey: Key(c)})}}
}

// Effect reports the actual states on either side of the pending swap.
func (s State[T]) Effect(next State[T], redo bool, c T, before, after cmdkernel.Target) cmdkernel.Effect {
	before = before.Clone()
	a, b := UndoFact.In(before), UndoFact.In(after)
	m := c.Metadata()
	a.EntryID, b.EntryID = m.ID, m.ID
	a.Origin, b.Origin = CloneReference(m.Origin), CloneReference(m.Origin)
	a.Past, a.Future = s.Len(false), s.Len(true)
	b.Past, b.Future = next.Len(false), next.Len(true)
	a.Position, b.Position = "past", "future"
	if redo {
		a.Position, b.Position = b.Position, a.Position
	}
	return cmdkernel.Effect{Kind: Applied(redo), Before: before, After: after}
}
