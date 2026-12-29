package history

import (
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/stdwidgets"
)

// WindowUpdate coordinates a completed traversal with the selection and
// viewport that were present at delivery, never the original input draft.
type WindowUpdate struct {
	More, Replace, External, Expansion, Advance, Continuing, Live, Saved, Record bool
}

func (v WindowUpdate) StopDetail() bool { return !v.Continuing && !v.Live && !v.External }
func (v WindowUpdate) Start(q gitread.Query, window Window, received int) (gitread.Query, int, bool) {
	if v.More && !v.Replace {
		return q, 0, false
	}
	if v.External {
		q.Skip = received
		return q, received, true
	}
	return q, window.Start, true
}
func (v WindowUpdate) ReplaceFilter(received *historyread.LoadedFilter) bool {
	return !v.More || v.Replace || received != nil
}

type WindowStep uint8

const (
	ResumeLive WindowStep = iota
	FinishExpansion
	ResetRows
	KeepRows
)

func (v WindowUpdate) Step(count int) WindowStep {
	switch {
	case v.More && v.Expansion:
		return FinishExpansion
	case v.More:
		return KeepRows
	case !v.Advance && !v.Saved && count > 0:
		return ResumeLive
	default:
		return ResetRows
	}
}
func (s State) ResetWindow() State {
	return s.WithGraphX(0).Clearing().WithRow(-1).WithHiddenCursor("")
}

func (s State) VisibleRow(id string) (int, bool) {
	for i, oid := range s.VisibleIDs() {
		if oid == id {
			return i, true
		}
	}
	return -1, false
}
func (s State) ExternalRow(id string) State {
	i, _ := s.VisibleRow(id)
	return s.WithRow(i)
}
func (s State) ReplaceSummary(current string, summary bool) bool {
	return s.Row() >= 0 && (!s.VisibleSummary(s.Row()) || summary || current != s.VisibleID(s.Row()))
}
func (s State) ParentNowAvailable(previouslyShallow, shallow bool, parents int, old string) bool {
	return previouslyShallow && !shallow && s.Selected().Len() == 1 && parents > 0 && old == ""
}
func (s State) ExpandDetail(current, original string, revision uint64, busy bool, matched func() bool) bool {
	return current != "" && current == original && s.Selected().Revision() == revision && !busy && !matched()
}
func (s State) RestoredSelection(ids []string, commit string) State {
	s = s.Selecting(ids)
	if commit != "" && len(ids) == 0 {
		s = s.Adding(commit)
	}
	return s
}
func (s State) InitialCommit(id string) gitread.Commit {
	for i := range s.commits {
		if s.commits[i].OID == id {
			return s.Commit(i)
		}
	}
	return s.Commit(0)
}
func NeedDetail(staged, summary bool) bool { return !staged || summary }

type ReadingContext struct {
	Refresh, ExplicitPair, SameParents, Shallow, Summary bool
	Commit                                               string
	SnapshotReady, Busy, Preservable                     bool
}
type ReadingChange struct{ KeepSelection, KeepDetail, Remember, ReplaceCommit, ClearPair bool }

func (s State) ReadingChange(v ReadingContext, chosen gitread.Commit, inWindow int) ReadingChange {
	same := chosen.OID == v.Commit && chosen.Shallow == v.Shallow && v.SameParents
	pair := v.Refresh && chosen.OID == v.Commit && s.Selected().Len() == 2 && v.ExplicitPair
	keep := (same || pair) && s.Selected().Has(chosen.OID) && s.Selected().Len() <= 2 && inWindow == s.Selected().Len()
	detail := keep && !v.Refresh && (v.SnapshotReady || v.Busy)
	return ReadingChange{
		KeepSelection: keep, KeepDetail: detail, Remember: !detail && v.Preservable,
		ReplaceCommit: v.Refresh || !chosen.SummaryOnly || v.Summary, ClearPair: pair && !detail,
	}
}
func (s State) ResumeCursor(cursor, fallback string) State {
	next := s.Remapped(cursor)
	if next.Cursor() == "" {
		next = next.Remapped(fallback)
	}
	return next
}

type Anchor struct {
	Position        stdwidgets.ListPosition
	Restore, Reveal bool
}

func (s State) ReadingAnchor(top string, at stdwidgets.ListPosition) Anchor {
	if i, ok := s.VisibleRow(top); ok {
		changed := i != at.Row
		at.Row = i
		return Anchor{Position: at, Restore: changed}
	}
	return Anchor{Reveal: s.Row() >= 0}
}

// Apply the native offset even when the anchor has not moved: an expanded
// window and a replacement traversal have different restore contracts.
func (s State) PagedPosition(top string, position stdwidgets.ListPosition) (stdwidgets.ListPosition, bool) {
	i, ok := s.VisibleRow(top)
	if ok {
		position.Row = i
	}
	return position, ok
}

// DisplayedDetail records which prior reading a traversal may retain.
// File history following renames must also match the previous tips. Compare
// the immutable queries without copying either tip list.
type DisplayedDetail struct {
	Kind                                     pagekind.Kind
	Matches, Pending, Partial, SameSelection bool
}

// DetailSource is an opaque view of the installed immutable query.
// Its zero value denotes a missing snapshot. No writable page or slice is exposed.
type DetailSource struct {
	present, follow bool
	tips            []string
}

func (s State) DetailSource() DetailSource {
	return DetailSource{present: true, follow: s.Follow(), tips: s.query.Tips}
}
func (v DisplayedDetail) WithReading(context ReadingContext, current, prior DetailSource) ReadingContext {
	context.SnapshotReady = prior.present && v.Matches && !v.Pending && !v.Partial && (v.Kind != pagekind.File || !current.follow || slices.Equal(current.tips, prior.tips))
	context.Preservable = prior.present && v.SameSelection && !v.Pending
	return context
}

// RowCheckpoint describes the pending reading at delivery. A replacement
// traversal can have superseded the reading that originally started the job.
type RowCheckpoint struct {
	Selected    []string
	Commit, Top string
}

type RowAction uint8

const (
	KeepDetails RowAction = iota
	ClearDetails
	RestoreDetails
	ChooseCommit
)

// RowArrival keeps the selected row distinct from the saved viewport.
// A missing commit may still have a visible top anchor. A negative index
// leaves that part of the native viewport alone.
type RowArrival struct {
	Restore     bool
	Action      RowAction
	Center, Top int
	Initial     gitread.Commit
}

func (s State) ReceiveRows(advance bool, received int, selected, current string, saved *RowCheckpoint) (State, RowArrival) {
	change := RowArrival{Center: -1, Top: -1}
	if advance {
		if i, ok := s.VisibleRow(selected); ok {
			s = s.WithRow(i)
		}
		return s, change
	}
	if saved != nil {
		change.Restore = true
		s = s.RestoredSelection(saved.Selected, saved.Commit)
		if saved.Commit != "" {
			change.Action = RestoreDetails
			if i, ok := s.VisibleRow(saved.Commit); ok {
				s = s.WithRow(i)
				change.Center = i
			}
			if saved.Top != "" {
				change.Top, _ = s.VisibleRow(saved.Top)
			}
			return s, change
		}
	}
	if current != "" {
		return s, change
	}
	if received == 0 {
		change.Action = ClearDetails
		return s, change
	}
	change.Action = ChooseCommit
	change.Initial = s.InitialCommit(selected)
	s = s.Adding(change.Initial.OID)
	if i, ok := s.VisibleRow(change.Initial.OID); ok {
		s = s.WithRow(i)
		change.Center = i
	}
	return s, change
}
