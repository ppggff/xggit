package history

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/listfind"
)

// Steps chooses the order to navigate. A Git-backed list waits for its
// authoritative matches. Only a list with no index can use a literal preview.
type Steps struct {
	matches       *Matches
	local         FindResult
	wait, indexed bool
}

func FindSteps(result *Matches, wait bool, index *gitread.HistoryIndex) Steps {
	return Steps{matches: result, wait: wait, indexed: index != nil}
}
func (v Steps) NeedsLocal() bool { return !v.wait && !v.indexed && v.matches == nil }
func (v Steps) WithLocal(hits FindResult) Steps {
	if v.NeedsLocal() {
		v.local = hits
	}
	return v
}
func (v Steps) Count() int {
	if v.matches != nil {
		return v.matches.Len()
	}
	if v.NeedsLocal() {
		return v.local.Count()
	}
	return 0
}
func CanStep(enabled, waiting bool, count int) bool { return enabled && (waiting || count > 0) }

// Move is prepared against the current projection. A folded or unloaded hit
// needs an extension; a visible summary may only need its message.
type Move struct {
	direction      string
	hit            listfind.Hit
	fromScan, read bool
}

func (v Steps) Plan(current, direction string) Move {
	if v.wait {
		return Move{direction: direction}
	}
	m := Move{hit: listfind.Hit{Row: -1}, fromScan: v.matches != nil}
	if v.matches != nil {
		index, count := v.matches.Position(current)
		if offset := listfind.Offset(index, count, direction); offset >= 0 {
			m.hit.ID = v.matches.ID(offset)
		}
	} else if v.NeedsLocal() {
		m.hit = v.local.Step(current, direction)
	}
	return m
}
func (m Move) Hit() listfind.Hit { return m.hit }
func (m Move) Direction() string { return m.direction }
func (m Move) NeedsRead() bool   { return m.read }
func (m Move) At(s State, positions *graph.CommitIndex, index *gitread.HistoryIndex, scan Tracker, enrichment Enrichment) Move {
	if m.hit.ID == "" {
		return m
	}
	row, ok := positions.Lookup(m.hit.ID)
	if !ok {
		row = -1
	}
	m.hit.Row = row
	m.read = m.fromScan && (row < 0 || scan.NeedsPreview(s, enrichment, index, row))
	return m
}
func (m Move) After(s State, summary feature.PresentationSummary) feature.PresentationSummary {
	if m.direction != "" || m.hit.ID != "" {
		summary.Serial++
	}
	if m.hit.ID != "" && m.hit.Row >= 0 {
		next := s.Find()
		next.Current = m.hit.ID
		summary.Revision, summary.Value = next.Current, cmdkernel.Key(next)
	}
	return summary
}

// A completed scan can restore an existing hit after its editor was
// reopened. It may request a missing body, never a new selection.
func (v Tracker) CheckCurrent(s State) bool {
	return v.result != nil && v.pending == "" && s.Find().Current != ""
}
func (v Tracker) PreviewCurrent(s State, positions *graph.CommitIndex, index *gitread.HistoryIndex, enrichment Enrichment) Tracker {
	if !v.CheckCurrent(s) {
		return v
	}
	id := s.Find().Current
	if row, visible := positions.Lookup(id); visible && v.NeedsPreview(s, enrichment, index, row) {
		if pos, _ := v.result.Position(id); pos > 0 {
			v.pending = id
		}
	}
	return v
}

func (v Steps) ResolveMove(s State, direction string, index *gitread.HistoryIndex, tracker Tracker, enrichment Enrichment, positions func() *graph.CommitIndex) Move {
	move := v.Plan(s.Find().Current, direction)
	if move.Hit().ID != "" {
		move = move.At(s, positions(), index, tracker, enrichment)
	}
	return move
}

type MoveDelivery struct {
	Queue, Replace, Read, Reveal bool
	Direction, ID                string
	Row                          int
}

func (m Move) Delivery() MoveDelivery {
	if d := m.Direction(); d != "" {
		return MoveDelivery{Queue: true, Direction: d}
	}
	if hit := m.Hit(); hit.ID != "" {
		return MoveDelivery{Replace: true, Read: m.NeedsRead(), Reveal: hit.Row >= 0, ID: hit.ID, Row: hit.Row}
	}
	return MoveDelivery{}
}

// Pending keeps the direction while an index scan is outstanding, or
// the exact target when the hit still requires a separate commit read.
// An immediate hit has no pending work to inherit the window focus.
func (d MoveDelivery) Pending(v Tracker) (Tracker, bool) {
	if d.Queue {
		return v.WithStep(d.Direction), true
	}
	if d.Read {
		return v.WithTarget(d.ID), true
	}
	return v, false
}
func (s State) WithFindHit(id string) State {
	next := s.Find()
	next.Current = id
	return s.WithFind(next)
}
