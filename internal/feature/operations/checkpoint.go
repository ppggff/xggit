package operations

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeOperationsWindow(v *SavedHistory, out *workspacesnapshot.AppSavedPanels) {
	out.Operations = v.Operations
	out.ActionsList = workspacecodec.EncodeListPosition(v.ActionsList)
	out.ActionResult = v.ActionResult
	out.ActionFilter = v.ActionFilter
	out.ActionExpanded = v.ActionExpanded
	out.ActionRepoOnly = v.ActionRepoOnly
}

func DecodeOperationsWindow(v *workspacesnapshot.AppSavedPanels, out *SavedHistory) {
	out.Operations = v.Operations
	out.ActionsList = workspacecodec.DecodeListPosition(v.ActionsList)
	out.ActionResult = v.ActionResult
	out.ActionFilter = v.ActionFilter
	out.ActionExpanded = v.ActionExpanded
	out.ActionRepoOnly = v.ActionRepoOnly
}
