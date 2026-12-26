// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/feature/logs"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureLogWindow(a *App, v *savedPanels) {
	v.Saved = a.logs.Save()
}

func installLogWindow(a *App, v *savedPanels) {
	a.logs.Restore(v.Saved)
	if v.Diagnostics {
		a.logs.Resume(a.logsHost())
	}
}

func encodeLogWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.Logs = encodeAppSavedLogView(v.Logs)
	out.Diagnostics = v.Diagnostics
	out.DiagnosticX = v.DiagnosticX
	out.DiagnosticY = v.DiagnosticY
	out.DiagnosticFilter = v.DiagnosticFilter
	out.DiagnosticSource = v.DiagnosticSource
	out.DiagnosticRepository = v.DiagnosticRepository
	out.DiagnosticKind = v.DiagnosticKind
	out.DiagnosticOperation = v.DiagnosticOperation
	out.DiagnosticAction = v.DiagnosticAction
}

func decodeLogWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.Logs = decodeAppSavedLogView(v.Logs)
	out.Diagnostics = v.Diagnostics
	out.DiagnosticX = v.DiagnosticX
	out.DiagnosticY = v.DiagnosticY
	out.DiagnosticFilter = v.DiagnosticFilter
	out.DiagnosticSource = v.DiagnosticSource
	out.DiagnosticRepository = v.DiagnosticRepository
	out.DiagnosticKind = v.DiagnosticKind
	out.DiagnosticOperation = v.DiagnosticOperation
	out.DiagnosticAction = v.DiagnosticAction
}

func encodeAppSavedLogView(v logs.SavedConsole) workspacesnapshot.AppSavedLogView {
	var out workspacesnapshot.AppSavedLogView
	out.Present = v.Present
	out.Query = v.Query
	out.TaskRun = v.TaskRun
	out.Level = v.Level
	out.TaskID = v.TaskID
	out.FromOperations = v.FromOperations
	out.Position = workspacecodec.EncodeListPosition(v.Position)
	out.Anchor = v.Anchor
	out.Follow = v.Follow
	out.DetailOpen = v.DetailOpen
	out.DetailRun = v.DetailRun
	out.DetailID = v.DetailID
	out.Section = v.Section
	out.Wrap = v.Wrap
	out.Reading = workspacecodec.Map(v.Reading, workspacecodec.EncodeReadingState)
	return out
}

func decodeAppSavedLogView(v workspacesnapshot.AppSavedLogView) logs.SavedConsole {
	var out logs.SavedConsole
	out.Present = v.Present
	out.Query = v.Query
	out.TaskRun = v.TaskRun
	out.Level = v.Level
	out.TaskID = v.TaskID
	out.FromOperations = v.FromOperations
	out.Position = workspacecodec.DecodeListPosition(v.Position)
	out.Anchor = v.Anchor
	out.Follow = v.Follow
	out.DetailOpen = v.DetailOpen
	out.DetailRun = v.DetailRun
	out.DetailID = v.DetailID
	out.Section = v.Section
	out.Wrap = v.Wrap
	out.Reading = workspacecodec.Map(v.Reading, workspacecodec.DecodeReadingState)
	return out
}
