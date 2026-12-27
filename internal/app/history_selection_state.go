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
	state.ReadingPending = p.detail.next.selected || p.detailJob.Busy || p.fileJob.Busy
	if p.commit.OID != "" {
		state.SelectedTarget = &UIReadingTarget{Commit: p.commit.OID, Comparison: p.Comparison}
		if !state.ReadingPending && detailMatchesSnapshot(p) {
			state.SelectedTarget.File = p.currentPath
		}
	}
	display := renderedDetailPage(p)
	if (!detailTargetPending(p) || display.loadingSnapshot) && display.commit.OID != "" && (display.detail.shown != nil || display.loadingSnapshot || display.currentPath != "" || display.info.Notice() != "") {
		state.DisplayedTarget = &UIReadingTarget{Commit: display.commit.OID, Comparison: display.Comparison, File: display.currentPath}
	}
	if !state.ReadingPending {
		state.ReadingError = p.detailJob.Err
		if state.ReadingError == "" {
			state.ReadingError = p.fileJob.Err
		}
	}
}
