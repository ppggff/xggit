package undo

import (
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/operation"
)

// Queue belongs to one execution. It remembers only receipt sequences.
// The staged payloads and their live owners stay in the host projection.
type Queue struct {
	through, move uint64
	pending       []uint64
}

func (q Queue) Staged(next uint64) Queue {
	q.pending = append(slices.Clip(q.pending), next)
	return q
}
func (q Queue) Moving(next uint64) Queue { q.move = next; return q }

type Delivery struct {
	sequence uint64
	pending  []uint64
}

// Publication holds the observed facts for this one synchronous delivery.
type Publication struct {
	Action, Command string
	Receipt         cmdkernel.Receipt
}

func (q Queue) Advance(expected string, r cmdkernel.Receipt) (Queue, Delivery, bool) {
	if r.ExecutionID != expected || r.Sequence == 0 || r.Sequence <= q.through {
		return q, Delivery{}, false
	}
	q.through = r.Sequence
	d := Delivery{sequence: r.Sequence, pending: q.pending}
	q.pending = nil
	for _, sequence := range d.pending {
		if sequence > r.Sequence {
			q.pending = append(q.pending, sequence)
		}
	}
	return q, d, true
}

// Release partitions the original host slots in staging order. An
// expired slot must never be relinked to a later effect.
func Release[T any](d Delivery, slots []T) (pending, due []T) {
	if len(d.pending) != len(slots) {
		panic("undo receipt slots out of sync")
	}
	if len(slots) == 1 && d.pending[0] == d.sequence {
		return nil, slots
	}
	for i, n := range d.pending {
		if n > d.sequence {
			pending = append(pending, slots[i])
		}
		if n == d.sequence {
			due = append(due, slots[i])
		}
	}
	return pending, due
}
func (p Publication) Reference(effect, key string) Reference {
	r := p.Receipt
	return Reference{Version: 1, OperationID: p.Action, ExecutionID: r.ExecutionID, CommandID: p.Command, Sequence: r.Sequence, Effect: effect, Token: r.CommittedToken, PayloadKey: key}
}

func Origin[T Record[T]](p Publication, c T, rule feature.Inverse) (T, bool) {
	for _, effect := range p.Receipt.Effects {
		if !rule.Matches(effect) {
			continue
		}
		m := c.Metadata()
		if m.ID == "" {
			m.ID = operation.Token()
			c = c.WithMetadata(m)
		}
		link := p.Reference(effect.Kind, Key(c))
		m.Origin = &link
		return c.WithMetadata(m), true
	}
	return c, false
}

type Link struct {
	Future      bool
	Entry, Kind string
	Reference   Reference
}

func (q Queue) Link(p Publication, f cmdkernel.Effect, repository func() string) (Link, bool) {
	if q.move != p.Receipt.Sequence || (f.Kind != "undo.applied" && f.Kind != "redo.applied") {
		return Link{}, false
	}
	v := UndoFact.In(f.After)
	if v == nil || repository() != v.Repository {
		return Link{}, false
	}
	return Link{Future: v.Position == "future", Entry: v.EntryID, Kind: v.Kind, Reference: p.Reference(f.Kind, v.PayloadKey)}, true
}
