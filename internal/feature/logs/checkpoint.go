package logs

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeLogWindow(v *Saved, out *workspacesnapshot.AppSavedPanels) {
	out.Logs = encodeLogView(v.Logs)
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

func DecodeLogWindow(v *workspacesnapshot.AppSavedPanels, out *Saved) {
	out.Logs = decodeLogView(v.Logs)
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

func encodeLogView(v SavedConsole) workspacesnapshot.AppSavedLogView {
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

func decodeLogView(v workspacesnapshot.AppSavedLogView) SavedConsole {
	var out SavedConsole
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
