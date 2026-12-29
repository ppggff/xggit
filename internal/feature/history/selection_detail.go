package history

import (
	"xggit/internal/gitread"
)

// ComparisonFor is also used for reuse checks. A shallow boundary has no
// available parent even if the raw commit names one.
func ComparisonFor(c gitread.Commit, emptyTree string) gitread.Comparison {
	old := emptyTree
	if len(c.Parents) > 0 {
		old = c.Parents[0]
	}
	if c.Shallow {
		old = ""
	}
	return gitread.Comparison{Old: old, New: c.OID}
}

const EmptySelection = "请选择一个或两个提交"

type SelectionAction uint8

const (
	ClearDetail SelectionAction = iota
	RevealDetail
	SelectCommit
	CompareCommits
)

type SelectedDetail struct {
	Action                            SelectionAction
	StopPrevious, Reuse, Read, Reveal bool
	Row                               int
}

func DetailReady(matches, busy bool, detailResult, fileResult string) bool {
	return matches && !busy && detailResult != "input_blocked" && fileResult != "input_blocked"
}

func (c *Choice) Detail(ready, reuse, reveal bool) SelectedDetail {
	d := SelectedDetail{StopPrevious: !reuse && !ready, Reuse: reuse, Read: len(c.chosen) > 0 && !ready, Row: c.row, Reveal: reveal && c.row >= 0}
	switch len(c.chosen) {
	case 1:
		if ready || reuse {
			d.Action = RevealDetail
		} else {
			d.Action = SelectCommit
		}
	case 2:
		d.Action = CompareCommits
	}
	return d
}

// The caller owns a detached pair in traversal order.
func ComparisonPair(newer, older gitread.Commit) (gitread.Comparison, [2]gitread.Commit) {
	return gitread.Comparison{Old: older.OID, New: newer.OID}, [2]gitread.Commit{older, newer}
}

type SelectionState struct {
	ProjectionToken string `json:"projectionToken"`
	SelectionToken  string `json:"selectionToken"`
	Count           int    `json:"count"`
	Cursor          string `json:"cursor,omitempty"`
	CursorVisible   bool   `json:"cursorVisible"`
}

type ReadingTarget struct {
	Commit     string             `json:"commit,omitempty"`
	Comparison gitread.Comparison `json:"comparison"`
	File       string             `json:"file,omitempty"`
}

func (s State) SelectionState(projection, selection string) *SelectionState {
	return &SelectionState{ProjectionToken: projection, SelectionToken: selection, Count: s.Selected().Len(), Cursor: s.Cursor(), CursorVisible: s.Row() >= 0 && s.Row() < s.Visible()}
}

type DetailStatus struct {
	Selection, Detail, File bool
	DetailError, FileError  string
}

func (d DetailStatus) Pending() bool { return d.Selection || d.Detail || d.File }
func (d DetailStatus) ErrorText() string {
	if d.Pending() {
		return ""
	}
	if d.DetailError != "" {
		return d.DetailError
	}
	return d.FileError
}
func (d DetailStatus) Selected(v ReadingTarget, matches func() bool) *ReadingTarget {
	if v.Commit == "" {
		return nil
	}
	if d.Pending() || !matches() {
		v.File = ""
	}
	return &v
}
func (v ReadingTarget) Displayed(pending, loading, shown, notice bool) *ReadingTarget {
	if (pending && !loading) || v.Commit == "" || (!shown && !loading && v.File == "" && !notice) {
		return nil
	}
	return &v
}
