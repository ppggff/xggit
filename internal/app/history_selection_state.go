package app

// Cross-feature coordination. Combine the selected rows with the active detail and navigation
// state.

import "xggit/internal/gitread"

type UIHistorySelectionState struct {
	ProjectionToken string `json:"projectionToken"`
	SelectionToken  string `json:"selectionToken"`
	Count           int    `json:"count"`
	Cursor          string `json:"cursor,omitempty"`
	CursorVisible   bool   `json:"cursorVisible"`
}

type UIReadingTarget struct {
	Commit     string             `json:"commit,omitempty"`
	Comparison gitread.Comparison `json:"comparison"`
	File       string             `json:"file,omitempty"`
}

func populateHistoryReadingState(state *UIPageState, p *page) {
	s := &UIHistorySelectionState{ProjectionToken: historyProjectionToken(p), SelectionToken: historySelectionToken(p), Count: p.timeline.Selected().Len()}
	s.Cursor, s.CursorVisible = historyGraphCursor(p), p.timeline.Row() >= 0 && p.timeline.Row() < p.timeline.Visible()
	state.SelectionState = s
	state.ReadingPending = p.detail.Next().Selected || p.detailJob.Busy || p.fileJob.Busy
	if p.CommitID() != "" {
		state.SelectedTarget = &UIReadingTarget{Commit: p.CommitID(), Comparison: p.Comparison()}
		if !state.ReadingPending && detailMatchesSnapshot(p) {
			state.SelectedTarget.File = p.CurrentPath()
		}
	}
	display := renderedDetailPage(p)
	if (!detailTargetPending(p) || display.loadingSnapshot) && display.CommitID() != "" && (display.detail.shown != nil || display.loadingSnapshot || display.CurrentPath() != "" || display.info.Notice() != "") {
		state.DisplayedTarget = &UIReadingTarget{Commit: display.CommitID(), Comparison: display.Comparison(), File: display.CurrentPath()}
	}
	if !state.ReadingPending {
		state.ReadingError = p.detailJob.Err
		if state.ReadingError == "" {
			state.ReadingError = p.fileJob.Err
		}
	}
}
