package app

import (
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/historyread"

	"github.com/egoist/mygo/ui"
)

// Cross-feature coordination. Only the active traversal, native delivery
// counters and derived caches live beside the immutable history value.
type historyPageState struct {
	timeline       history.State
	filterProgress *gitread.HistoryProgress
	filterRunning  bool

	enrich                                                    historyEnrichment
	scan                                                      historyScan
	locateConditions                                          *historyLocateConditions
	historyFindCache                                          historyFindCache
	historyFindReveal, historyFindRevision, historyFindIntent uint64
	historyMatchers                                           historyMatchers

	historyIndex      *gitread.HistoryIndex
	loadedFilter      *historyread.LoadedFilter
	historyProjection historyProjectionState

	graphViewport                                      float32
	historyReadingVersion, historyGraphReadingVersion  uint64
	historyConditionReadingVersion, historyFocusSerial uint64

	historyRevealSerial uint64
	historyRevealIndex  int
	historyRevealAlign  ui.Align
}

func (p *page) historyState() *historyPageState {
	if p == nil || !hasHistory(p) {
		return nil
	}
	return &p.historyPageState
}
