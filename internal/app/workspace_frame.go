// Native mounting. Preserve the order of component handoff and checkpoint scheduling.
package app

import (
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *App) beginWorkspaceFrame() {
	a.collaborationInputRendered = false
	a.historyMount.rendered = false
	a.fileTreeMount.rendered = false
	a.markdownRendered = false
	a.fileBodyMount.rendered = false
	a.blameMount.rendered = false
	a.searchMount.rendered = false
	a.tagMount.rendered = false
	a.detailMount.rendered = false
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
	if !a.markdownRendered && a.visibleMarkdown != nil {
		a.visibleMarkdown.ReleaseDiagrams()
		a.visibleMarkdown = nil
	}
	if !a.collaborationInputRendered {
		a.collaborationUI.Clear()
		a.collaborationInputMount = collaborationMount{}
	}
	if a.detailUI != nil {
		a.detailMount.releaseHidden((*page).captureInfoComponentPose, a.detailUI.Release)
	}
	if a.pageUI != nil {
		a.tagMount.releaseHidden((*page).captureTagComponentPose, a.pageUI.ReleaseTags)
	}
	if a.fileBodyUI != nil && a.fileBodyMount.releaseHidden((*page).captureBodyComponentPose, a.fileBodyUI.ReleaseScenes) {
		a.inlineCommentMounts = nil
	}
	if a.searchUI != nil {
		a.searchMount.releaseHidden((*page).captureSearchComponentPose, a.searchUI.ReleaseScenes)
	}
	if a.blameUI != nil {
		a.blameMount.releaseHidden((*page).captureBlameComponentPose, a.blameUI.ReleaseScenes)
	}
	if a.fileTreeUI != nil && a.fileTreeMount.releaseHidden((*page).captureFilesComponentPose, a.fileTreeUI.ReleaseScenes) {
		a.fileTreeRows = fileTreeRowsProjection{}
	}
	if a.historyUI != nil {
		a.historyMount.releaseHidden((*page).captureHistoryComponentPose, a.historyUI.ReleaseScenes)
	}
	a.pruneHistoryRows()
	defer a.updateKeyboardFocus(c)
	w := a.resume
	if w == nil {
		return
	}
	a.installWorkspaceInputReading()
	a.scheduleWorkspaceCheckpoint()
}
