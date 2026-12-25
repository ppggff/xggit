package app

import (
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
	"xggit/internal/rowset"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui"
)

// Search text also serves code search and tag lookup. The applied query and
// draft stay separate so restoring or refreshing a page never submits a draft.
type pageQueryState struct {
	query  gitread.Query
	draft  historyread.Draft
	follow bool
}

// Kept by value: navigation prepares detached page values and detail snapshots
// may replace the selection while the live page is still serving input.
type historyPageState struct {
	termSelection       termSelection
	filterProgress      *gitread.HistoryProgress
	filterRunning       bool
	enrich              historyEnrichment
	scan                historyScan
	historyFind         workspacesnapshot.AppListFind
	comparisonFind      workspacesnapshot.AppListFind
	locateConditions    *historyLocateConditions
	historyFindCache    historyFindCache
	historyFindReveal   uint64
	historyFindRevision uint64
	historyFindIntent   uint64
	historyMatchers     historyMatchers
	appliedFilter       *filterState
	included, hidden    map[string]bool
	referenceMode       string
	filtersOpen         bool
	conditionsHidden    bool
	conditionFocus      string

	commits           []gitread.Commit
	historyIndex      *gitread.HistoryIndex
	loadedFilter      *historyread.LoadedFilter
	historyStart      int
	more              bool
	graph             graph.Layout
	folds, canFold    map[string]bool
	historyProjection historyProjectionState
	selected          rowset.Set[string]
	row               int
	hiddenGraphCursor string

	historyPosition                                                                                       stdwidgets.ListPosition
	graphX, graphViewport, historyConditionX, historyConditionY                                           float32
	historyReadingVersion, historyGraphReadingVersion, historyConditionReadingVersion, historyFocusSerial uint64
	historyRevealSerial                                                                                   uint64
	historyRevealIndex                                                                                    int
	historyRevealAlign                                                                                    ui.Align
}

func (p *page) historyState() *historyPageState {
	if p == nil || !hasHistory(p) {
		return nil
	}
	return &p.historyPageState
}
