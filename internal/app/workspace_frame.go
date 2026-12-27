package app

// Native mount. Preserve the order of component handoff and checkpoint scheduling.

import (
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *App) beginWorkspaceFrame() {
	a.beginDiscussionMount()
	a.beginHistoryMount()
	a.beginFileTreeMount()
	a.beginMarkdownMount()
	a.beginFileBodyMount()
	a.beginBlameMount()
	a.beginSearchMount()
	a.beginTagMount()
	a.beginDetailMount()
	a.beginKeyboardInputs()
	a.restorePanels()
	a.maintainCommandPanelResult(time.Now())
	a.releaseAbsentNavigationComponents()
	a.maintainSidebarReferenceReads()
	a.maintainDirectoryReads()
	a.maintainComparisonHistoryRead()
	a.maintainPageRestores()
	if a.win != nil {
		a.maintainExternalReads()
	}
	a.releaseClosedCommandComponents()
}
func (a *App) endWorkspaceFrame(c *ui.Context) {
	a.releaseHiddenMarkdown()
	a.releaseHiddenDiscussion()
	a.releaseHiddenDetail()
	a.releaseHiddenTag()
	a.releaseHiddenFileBody()
	a.releaseHiddenSearch()
	a.releaseHiddenBlame()
	a.releaseHiddenFileTree()
	a.releaseHiddenHistory()
	a.pruneHistoryRows()
	defer a.updateKeyboardFocus(c)
	w := a.resume
	if w == nil {
		return
	}
	a.installWorkspaceInputReading()
	a.scheduleWorkspaceCheckpoint()
}
