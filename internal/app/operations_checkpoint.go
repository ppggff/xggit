package app

// Cross-feature coordination. Record panel state independently of the persisted operation
// history.

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureOperationsWindow(a *App, v *savedPanels) {
	v.SavedHistory = a.operations.Save(a.operationsHost())
}

func installOperationsWindow(a *App, v *savedPanels) {
	a.operations.Restore(a.operationsHost(), v.SavedHistory)
}

func encodeOperationsWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.Operations = v.Operations
	out.ActionsList = workspacecodec.EncodeListPosition(v.ActionsList)
	out.ActionResult = v.ActionResult
	out.ActionFilter = v.ActionFilter
	out.ActionExpanded = v.ActionExpanded
	out.ActionRepoOnly = v.ActionRepoOnly
}

func decodeOperationsWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.Operations = v.Operations
	out.ActionsList = workspacecodec.DecodeListPosition(v.ActionsList)
	out.ActionResult = v.ActionResult
	out.ActionFilter = v.ActionFilter
	out.ActionExpanded = v.ActionExpanded
	out.ActionRepoOnly = v.ActionRepoOnly
}
