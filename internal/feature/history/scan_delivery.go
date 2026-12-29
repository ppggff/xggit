package history

import (
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/pagekind"
)

// ScanPage keeps availability rules separate from an actual timer or task.
// A live command temporarily owns the page. The host leaves its wake intact.
type ScanPage struct {
	Kind                                   pagekind.Kind
	Primary, Indexed, Comparing, Restoring bool
}

func (p ScanPage) Available() bool {
	return p.Kind.Traits().List == pagekind.Commits && !p.Primary && p.Indexed && !p.Comparing && !p.Restoring
}

func (q *LocateCriteria) NeedsScan(v Tracker, index *gitread.HistoryIndex) bool {
	return !v.Matches(index, q.key)
}
func (q *LocateCriteria) Scan(s State, index *gitread.HistoryIndex, tracker Tracker, background Enrichment) Scan {
	return s.Scan(index, q.terms, tracker.Candidates(s, background, index))
}
func (q *LocateCriteria) DropMove(moved func() bool) bool { return q.draftErr != nil || moved() }

// An explicit queued step wins over refreshing the preview for a restored hit.
type ScanFollowUp uint8

const (
	Stay ScanFollowUp = iota
	AdvanceHit
	PreviewHit
)

func (l LocateView) FollowUp(v Tracker, s State, step string, focused func() bool) ScanFollowUp {
	if l.CheckAction("step") != nil {
		return Stay
	}
	if step != "" && focused() {
		return AdvanceHit
	}
	if v.CheckCurrent(s) {
		return PreviewHit
	}
	return Stay
}

type TargetStep struct {
	Visible, Reveal, Preview bool
	Row                      int
}

func (v Tracker) TargetStep(s State, positions *graph.CommitIndex, index *gitread.HistoryIndex, e Enrichment, id string) TargetStep {
	row, ok := positions.Lookup(id)
	if !ok {
		return TargetStep{}
	}
	return TargetStep{Visible: true, Reveal: s.Find().Current != id, Preview: v.NeedsPreview(s, e, index, row), Row: row}
}

// Preview and jump callbacks have different validity conditions. Check the
// original task and search first, then focus, then any projection identity.
func (v Tracker) ReceivePreview(id, current string, focused func() bool, row gitread.Commit, err error) (Tracker, bool) {
	if !v.CanPreview(id, current) {
		return v, false
	}
	v.pending = ""
	if !focused() {
		return v, true
	}
	if err != nil {
		return v.Failed(err.Error()), false
	}
	return v.WithPreview(row), false
}

type JumpResult uint8

const (
	IgnoreJump JumpResult = iota
	ClearJumpError
	ApplyJump
)

func (v Tracker) ReceiveJump(id string, focused, current func() bool, err error) (Tracker, JumpResult) {
	if v.pending != id {
		return v, IgnoreJump
	}
	v.pending = ""
	if !focused() {
		return v, ClearJumpError
	}
	if !current() {
		return v.Failed(StaleProjection), IgnoreJump
	}
	if err != nil {
		return v.Failed(err.Error()), IgnoreJump
	}
	return v, ApplyJump
}
func (s State) AfterJump(positions *graph.CommitIndex, commit string) State {
	s = s.WithRow(-1)
	if row, ok := positions.Lookup(commit); ok {
		s = s.WithRow(row).WithHiddenCursor("")
	}
	return s
}

// JumpRow accepts only a row in the final projection. The cursor
// restored by AfterJump can name another commit.
func (v Tracker) JumpRow(positions *graph.CommitIndex, id string) (Tracker, int, bool) {
	row, found := positions.Lookup(id)
	if !found {
		return v.Failed(MissingHit), 0, false
	}
	return v, row, true
}
