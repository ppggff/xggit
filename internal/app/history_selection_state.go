package app

// Cross-feature coordination. Combine the selected rows with the active detail and navigation
// state.

import (
	"xggit/internal/feature/history"
)

type UIHistorySelectionState = history.SelectionState
type UIReadingTarget = history.ReadingTarget

func populateHistoryReadingState(state *UIPageState, p *page) {
	state.SelectionState = p.timeline.SelectionState(historyProjectionToken(p), historySelectionToken(p))
	status := history.DetailStatus{Selection: p.detail.Next().Selected, Detail: p.detailJob.Busy, File: p.fileJob.Busy, DetailError: p.detailJob.Err, FileError: p.fileJob.Err}
	state.ReadingPending = status.Pending()
	if target := status.Selected(history.ReadingTarget{Commit: p.CommitID(), Comparison: p.Comparison(), File: p.CurrentPath()}, func() bool { return detailMatchesSnapshot(p) }); target != nil {
		state.SelectedTarget = target
	}
	display := renderedDetailPage(p)
	shown := history.ReadingTarget{Commit: display.CommitID(), Comparison: display.Comparison(), File: display.CurrentPath()}
	if target := shown.Displayed(detailTargetPending(p), display.loadingSnapshot, display.detail.shown != nil, display.info.Notice() != ""); target != nil {
		state.DisplayedTarget = target
	}
	if !state.ReadingPending {
		state.ReadingError = status.ErrorText()
	}
}
