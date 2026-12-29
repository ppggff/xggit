package app

// Cross-feature coordination. Only the active traversal, native delivery counters and derived
// caches live beside the immutable history value.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/historyread"

	"github.com/egoist/mygo/ui"
)

type historyPageState struct {
	timeline       history.State
	filterProgress *gitread.HistoryProgress
	filterRunning  bool

	enrich                                                    historyEnrichment
	scan                                                      historyScan
	locateConditions                                          *historyLocateConditions
	historyFindCache                                          historyFindCache
	historyFindReveal, historyFindRevision, historyFindIntent uint64
	historyMatchers                                           history.MatchCache

	historyIndex      *gitread.HistoryIndex
	loadedFilter      *historyread.LoadedFilter
	historyProjection history.RowProjection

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

func (p *page) installTimeline(next history.State) { p.timeline = next }

func (p *page) reportReferenceReadError(message string) { p.referenceJob.ReportError(message) }
func (p *page) stopReferenceRead()                      { p.referenceJob.Stop() }
func (p *page) referenceReadSlot() *cmdexec.Slot        { return &p.referenceJob }
func (s *session) reportLocateReadError(message string) { s.locateJob.ReportError(message) }
func (s *session) stopLocateRead()                      { s.locateJob.Stop() }
func (s *session) locateReadSlot() *cmdexec.Slot        { return &s.locateJob }

func (p *page) installHistoryIndex(index *gitread.HistoryIndex) { p.historyIndex = index }
