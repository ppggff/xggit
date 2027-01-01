package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// controllerRule says who may do what with something a feature owns. Functions
// are named below internal/. Methods named in neither list are refused.
type controllerRule struct {
	free   []string            // methods that anybody may call
	steps  map[string][]string // methods that act, with the functions that may use them
	keeper string              // the function that hands it to its feature; without one it may be passed on
	host   bool                // only the application is judged; the features have rules of their own
	owners []string            // functions and types that may name the type, if limited
	port   bool                // the application declares it for a feature, and does not use it itself
}

const undoStateType = "xggit/internal/feature/undo.State"

var undoWriters = []string{
	"app/undo_checkpoint.go:installSessionUndo",
	"app/undo.go:*session.pushUndo",
	"app/undo_commands.go:*App.prepareUndoMove",
	"app/undo_receipts.go:*App.consumeUndoReceipt",
	"app/undo.go:*session.sealUndoGroup",
}

var controllerRules = map[string]controllerRule{
	"xggit/internal/cmdexec.TaskBindings": {steps: map[string][]string{"Resolve": {"app/app.go:*App.gitTaskResources"}}},
	"xggit/internal/cmdexec.BoundSource":  {steps: map[string][]string{"Acquire": {"app/execution_binding.go:*App.dispatchSequenceStep"}}},
	"xggit/internal/cmdexec.Executions": {
		free:  []string{"Admission", "Execution", "All", "Count", "Len", "RequestID", "LatestID", "RequestIDs"},
		steps: map[string][]string{"Remember": {"app/ui_command_execution.go:*App.rememberCommandExecution"}},
	},
	executionPackage + ".Slot": slotController,
	featurePackage + "/panels.Management": {host: true, free: []string{"Section", "Problem", "Destination"}, steps: map[string][]string{
		"Show":        {"app/panel_open_commands.go:*App.applyPanelOpen", "app/management_host.go:*App.showCatalogSection"},
		"AfterReport": {"app/management_host.go:*App.managementView"},
		"Failed":      {"app/management_host.go:*App.managementRestoreFailed"},
	}},
	featurePackage + "/panels.State": {host: true, free: []string{"Count", "At", "Token", "Revision", "Unread", "Summary", "WorkspaceError", "ApplicationError", "Active", "Save", "NoticeSummary"}, steps: map[string][]string{
		"Status":             {"app/shell_host.go:*App.projectShellStatus"},
		"Observe":            {"app/shell_notices.go:*App.observeShellNotices"},
		"WithWorkspaceError": {"app/shell_notices.go:*App.setWorkspaceError"},
		"Feedback":           {"app/shell_notices.go:*App.feedback"},
		"WithExport":         {"app/shell_notices.go:*App.exported"},
		"Read":               {"app/shell_notices.go:*App.readNotice"},
		"Dismiss":            {"app/shell_notices.go:*App.dismissNotice"},
		"Restore":            {"app/notification_checkpoint.go:installNotificationHistory"},
	}},
	featurePackage + "/panels.HistoryChange": {host: true, free: []string{"Effect", "Check"}, steps: map[string][]string{
		"Apply": {"app/shell_notices.go:panelsHost.Mark"},
	}},
	featurePackage + "/palette.State": {host: true, free: []string{"Summary", "Save", "Fact", "Open", "ID", "Value", "Values", "Session", "Revision", "InputSession", "ReadingVersion", "FocusSerial", "Reveal", "PageTarget", "MatchesPage", "Expanded", "Limited", "OutputKey", "JSON", "Reading", "Scroll", "OutputDisabled", "Arguments", "Document", "OutputToken"}, steps: map[string][]string{
		"WithReading":      {"app/command_component_reading.go:*App.installCommandComponentReading"},
		"WithResult":       {},
		"WithOutput":       {"app/command_output.go:*App.setCommandPanelResult"},
		"CaptureScroll":    {"app/command_component_reading.go:*App.captureCommandLayout"},
		"WithScroll":       {"app/command_host.go:*App.consumeCommandReport"},
		"WithReaderAction": {"app/command_component_reading.go:*App.installCommandReading"},
		"WithPageTarget":   {"app/ui_command_panel.go:*App.bindPanelPage"},
		"WithVisibility":   {"app/palette_host.go:*App.showCommandPanel", "app/palette_host.go:*App.dismissCommandWindow"},
		"Closed":           {"app/palette_host.go:*App.yieldCommandWindow"},
		"Select":           {"app/ui_command_panel.go:*App.selectPanelCommand"},
		"WithForm":         {"app/ui_command_panel.go:*App.selectPanelCommand"},
		"Restore":          {"app/ui_command_persistence.go:*App.restoreCommandPanel"},
		"RestoreReading":   {"app/ui_command_persistence.go:*App.restoreCommandPanel"},
	}},
	featurePackage + "/palette.Book": {host: true, free: []string{"Ready", "Entry", "Entries", "EntryCount", "Editing", "Draft", "HasDraft", "DraftCount", "Status", "Revision", "Key", "HasEntry", "UsedBy", "SameDraft", "Check", "Dirty", "Save", "Drafts"}, steps: map[string][]string{
		"Problem":               {"app/command_sequence_model.go:*App.sequenceAdmission"},
		"Operands":              {"app/command_targets.go:*App.operationTargets"},
		"LegacyDefinitionFocus": {"app/palette_checkpoint.go:installLegacyDefinitionFocus"},
		"Load":                  {"app/command_definition_drafts.go:*App.loadCommandDefinitions"},
		"Unavailable":           {"app/command_definition_drafts.go:*App.loadCommandDefinitions"},
		"Restore":               {"app/command_definition_drafts.go:*definitionRuntime.restoreDrafts"},
		"WithReading":           {"app/command_component_reading.go:*App.installCommandComponentReading"},
		"WithReaderAction":      {"app/command_component_reading.go:*App.installCommandReading"},
		"WithRejectedEdit":      {"app/command_host.go:*App.acceptCommandSource"},
		"WithEntries":           {}, "WithDrafts": {},
		"WithCatalog": {},
	}},
	featurePackage + "/palette.Library": {host: true, free: []string{"Save", "Fact", "Selected", "Open", "Query", "Kind", "Source", "Session", "List", "Details", "ListVersion", "DetailsVersion", "RevealSerial", "Revision"}, steps: map[string][]string{
		"CaptureScroll": {"app/command_component_reading.go:*App.captureCommandLayout"},
		"WithList":      {"app/command_host.go:*App.consumeCommandReport"},
		"WithDetails":   {"app/command_host.go:*App.consumeCommandReport"},
		"Restore":       {"app/palette_checkpoint.go:installLibraryWindow"},
		"Closed":        {"app/palette_host.go:*App.yieldCommandWindow"},
		"Close":         {"app/palette_host.go:*App.dismissCommandWindow"},
	}},
	featurePackage + "/palette.Change": {host: true, free: []string{"Effect", "Opening", "Guarded", "Check", "Writes"}, steps: map[string][]string{
		"Persist": {"app/palette_host.go:*App.paletteIntent"},
		"Native":  {"app/palette_host.go:*App.paletteIntent"},
		"Apply":   {"app/palette_host.go:*App.paletteIntent"},
	}},
	// The live bridge is passed to the driver but no application helper
	// may drive its task and publication callbacks directly.
	appsource.Path + ".sequenceBridge": {host: true, port: true},
	featurePackage + "/sequence.Coordinator": {port: true, steps: map[string][]string{
		"Closing":     {"feature/sequence/advance.go:*Driver.Drive"},
		"OpenFrame":   {"feature/sequence/driver.go:*Driver.newFrame"},
		"Observe":     {"feature/sequence/advance.go:*Driver.advance"},
		"Invoke":      {"feature/sequence/advance.go:*Driver.advance"},
		"Await":       {"feature/sequence/advance.go:*Driver.advance"},
		"Result":      {"feature/sequence/advance.go:*Driver.resume"},
		"CancelChild": {"feature/sequence/finish.go:*Driver.Stop"},
		"Committed":   {"feature/sequence/advance.go:*Driver.resume", "feature/sequence/driver.go:*Driver.Capture"},
		"CloseFrame":  {"feature/sequence/finish.go:*Driver.finishFrame"},
		"Post":        {"feature/sequence/advance.go:*Driver.Schedule"},
		"Complete":    {"feature/sequence/finish.go:*Driver.finish"},
	}},
	featurePackage + "/sequence.Driver": {host: true, free: []string{"Snapshot"}, steps: map[string][]string{
		"Stopped":  {"app/command_record.go:*App.retainCommandPublication"},
		"Schedule": {"app/command_sequence_execution.go:sequenceBridge.Await"},
		"Capture":  {"app/command_sequence_context.go:*App.captureSequenceContext"},
		"Start":    {"app/command_sequence_execution.go:*App.startSequencePlan"},
		"Drive":    {"app/command_sequence_execution.go:*App.startSequencePlan"},
		"Stop":     {"app/command_sequence_execution.go:*App.stopSequence"},
	}},
	featurePackage + "/sequence.State": {host: true, free: []string{"Result"}, steps: map[string][]string{
		"WithCompleted": {},
		"WithFinished":  {"app/command_sequence_execution.go:*App.finishSequenceRun"},
	}},

	cliPackage + ".ReferenceBook": {host: true, steps: map[string][]string{
		"Sources":         {"app/cli_source.go:*App.cliSources"},
		"SelectedTargets": {"app/cli_ui_state.go:*App.cliUISelection"},
		"Remember":        {},
		"FinishGit":       {"app/object_git.go:*App.finishObjectGit"},
		"Reference":       {},
		"MarkTarget":      {"app/cli_marks.go:*App.cliMarkTarget"},
	}},
	cliPackage + ".ObjectLog": {host: true, steps: map[string][]string{
		"Record": {"app/object_ui.go:*App.submitObject"},
		"Result": {"app/object_ui.go:*App.objectResult"},
	}},
	cliPackage + ".Interaction": {host: true, free: []string{"FindRevision", "Steering"}, steps: map[string][]string{
		"Reset":         {"app/automation.go:*App.reconcileAutomation"},
		"Steer":         {"app/cli_ui_show.go:*App.applyCLIShow"},
		"BeginMark":     {"app/cli_marks.go:*App.submitCLIMark"},
		"MarkAdmission": {"app/cli_commands.go:cliHost.Inputs"},
		"BeginShow":     {"app/cli_ui_show.go:cliViewPort.cliShow"},
		"ShowAdmission": {"app/cli_commands.go:cliHost.show"},
		"RecordShow":    {"app/cli_ui_show.go:cliViewPort.cliShow"},
		"Operations":    {"app/cli_ui_show.go:cliViewPort.cliShowResult", "app/object_ui.go:*App.objectResult"},
		"AcceptFind":    {"app/cli_ui_find.go:cliViewPort.cliUIFind"},
		"Search":        {"app/cli_ui_find.go:cliViewPort.cliUIFindResult"},
	}},
	cliPackage + ".ShowLog": {host: true, steps: map[string][]string{
		"Record":   {"feature/cli/interaction.go:*Interaction.RecordShow"},
		"Result":   {"app/cli_ui_show.go:cliViewPort.cliShowResult"},
		"Contains": {},
	}},
	cliPackage + ".ShowTicket": {host: true, steps: map[string][]string{
		"Arguments":      {"app/cli_ui_show.go:cliViewPort.cliShow"},
		"Executor":       {"app/cli_ui_show.go:*App.prepareShowIntent"},
		"Current":        {"app/cli_ui_show.go:*App.cliShowCurrent"},
		"Begin":          {"app/cli_ui_show.go:*App.applyCLIShow"},
		"ArrivedAtEntry": {"app/cli_ui_show.go:*App.applyCLIShow"},
		"Rejected":       {"app/cli_ui_show.go:*App.applyCLIShow"},
		"WithView":       {"app/cli_ui_show.go:*App.applyCLIShow"},
		"Arrived":        {"app/cli_ui_show.go:*App.revealCLILine", "app/reading_target.go:*App.openPreparedReading"},
	}},
	cliPackage + ".ShowRead": {host: true, steps: map[string][]string{
		"Location": {"app/cli_ui_show.go:*App.applyCLIShow"},
		"ReadShow": {"app/cli_ui_show.go:readCLIShow"},
	}},
	cliPackage + ".SourceRead": {host: true, steps: map[string][]string{
		"Prepare": {"app/cli_source.go:cliService.queryCLISource"},
		"Read":    {"app/cli_source.go:cliService.queryCLISource"},
		"Respond": {"app/cli_source.go:cliService.queryCLISource"},
	}},
	cliPackage + ".Excerpts": {host: true, steps: map[string][]string{
		"Prepare": {"app/cli_composite.go:cliService.queryCLICompositeExcerpt"},
		"Read":    {"app/cli_composite.go:cliService.queryCLICompositeExcerpt"},
		"Publish": {"app/cli_composite.go:cliService.queryCLICompositeExcerpt"},
	}},
	cliPackage + ".Todos": {host: true, steps: map[string][]string{
		"Execute": {"app/cli_todo.go:*App.executeCLITodo"},
	}},
	cliPackage + ".State": {host: true, free: []string{"ReportVisible", "Groups", "Mark"}, steps: map[string][]string{
		"WithReport":     {"app/automation.go:*App.syncCLIUsage"},
		"WithoutContent": {"app/automation.go:*App.reconcileAutomation"},
	}},
	cliPackage + ".Revision": {host: true, steps: map[string][]string{
		"Observe": {"app/ui_command_types.go:*App.observeRevision"},
	}},
	cliPackage + ".Change": {host: true, free: []string{"Action", "ClearReport", "Effect", "Location", "ReportCurrent", "Settings", "ValidateMark", "CheckShow"}, steps: map[string][]string{
		"Apply":       {"app/cli_commands.go:cliHost.Coordinate"},
		"Auxiliary":   {"app/cli_commands.go:cliHost.Coordinate"},
		"ShowCommand": {"app/cli_commands.go:cliHost.show"},
	}},

	checkpointPackage + ".InputState": {host: true, free: []string{"Focus", "Restoring", "Positions", "Pending"}, steps: map[string][]string{
		"Reported":      {"app/workspace_recovery.go:*workspaceRuntime.acceptInputReport"},
		"PendingPoses":  {"app/keyboard_host.go:*App.installWorkspaceInputReading"},
		"Accepted":      {"app/workspace_recovery.go:*workspaceRuntime.acceptFocus"},
		"Discard":       {"app/workspace_recovery.go:*workspaceRuntime.discardPendingPose"},
		"WithRestoring": {"app/workspace_recovery.go:*workspaceRuntime.restoreDefinitionFocus"},
	}},
	"xggit/internal/feature/pages.Load": {host: true, steps: map[string][]string{
		"ReopenedTitle":     {"app/navigator_recent_typed.go:*App.reopenComparison"},
		"EmptyChangeNotice": {"app/navigator_recent_typed.go:*App.reopenComparison"},
		"SelectSide":        {"app/cli_ui_show.go:readCLIShow"},
		"Prepare":           {"app/cli_ui_show.go:readCLIShow", "app/navigator_recent_typed.go:*App.reopenComparison", "app/result_navigation.go:*App.openMatchedFile"},
	}},
	"xggit/internal/feature/pages.slot": {host: true, free: []string{"Phase", "Reading", "Owns", "Next", "Pending"}, steps: map[string][]string{}},
	"xggit/internal/feature/pages.Primary": {host: true, free: []string{}, steps: map[string][]string{
		"Park":            {"app/page_slots.go:*page.awaitRestore", "app/page_slots.go:*page.awaitList"},
		"Clear":           {"app/page_slots.go:*page.clearPrimaryTarget"},
		"Start":           {"app/page_slots.go:*page.beginPrimary"},
		"ResetForRestore": {"app/page_slots.go:*page.awaitRestore"},
		"Finish":          {"app/page_slots.go:*page.endPrimary"},
	}},
	"xggit/internal/feature/pages.PendingDetail": {host: true, free: []string{"PlacePending", "DisplaySnapshot", "TargetPending", "ReadingPending"}, steps: map[string][]string{
		"ReceivedDetail":  {"app/detail_read_result.go:*App.installDetailResult"},
		"FailedRequest":   {"app/detail_read_result.go:*App.installDetailResult"},
		"Transition":      {"app/reading_transition.go:*detailHost.BeginTransition"},
		"Park":            {"app/comparison_pages.go:*page.showDetails", "app/comparison_pages.go:comparisonHost.ShowConfigured", "app/page_slots.go:*page.awaitRestore"},
		"Clear":           {"app/body_checkpoint.go:resumePageContent"},
		"Begin":           {"app/detail_read_result.go:*App.beginDetailRead"},
		"Stop":            {"app/detail_read_result.go:*App.beginDetailRead"},
		"Retarget":        {"app/app.go:*page.clearCommitDetailsState", "app/history_read_result.go:*App.installHistoryReading", "app/history_read_result.go:stopHistoryDetailReads", "app/history_selection_execution.go:*App.applyHistorySelection", "app/history_selection_execution.go:*App.applySelectedCommitState", "app/page_visits.go:*App.applyVisit"},
		"SettleFile":      {"app/filebody_result.go:*App.installFileBodyResult"},
		"DropMode":        {"app/reading_transition.go:*readingTransitionIntent.clearPending", "app/task_cancel_commands.go:cancelPageRead"},
		"DropReading":     {"app/body_checkpoint.go:restoreReadingPreview", "app/detail_read_result.go:*App.installDetailResult", "app/detail_read_result.go:*App.installSnapshotDetailResult", "app/file_reading_options.go:*App.applyFileReadingOptions", "app/file_selection_execution.go:bodyHost.BeginFile", "app/history_location_execution.go:*App.publishHistoryLocation", "app/history_read_result.go:*App.installHistoryResult"},
		"ReopenFile":      {"app/external_pages.go:*App.readExternalPage", "app/file_reading_options.go:*App.applyFileReadingOptions", "app/locate.go:*page.installLocatedReading", "app/pages.go:*App.refreshDetailPage", "app/working_comment_locations.go:*App.openWorkingCommentLocation"},
		"ReopenAt":        {"app/detail_slot.go:*page.reopenAt"},
		"ExpectSelection": {"app/catalog_source_execution.go:*App.installCatalogSource", "app/comparison_pages.go:comparisonHost.ShowConfigured", "app/detail_requests.go:rememberDetail"},
		"KeepReading":     {"app/detail_read_result.go:*App.installDetailResult"},
		"ClearSide":       {"app/detail_read_result.go:*App.installDetailResult", "app/reading_transition.go:*readingTransitionIntent.clearPending"},
		"ChangeSelection": {"app/history_selection_execution.go:*App.applyHistorySelection"},
	}},
	checkpointPackage + ".State": {host: true, free: []string{"Active", "PendingCount", "Pending", "Sessions", "Paths", "First", "ForPath", "Remaining", "Navigated"}, steps: map[string][]string{
		"CheckpointRepository": {"app/workspace_checkpoint.go:capturePendingRepository"},
		"Queue":                {"app/workspace_startup.go:*App.queueWorkspaceStartup"},
		"Next":                 {"app/session.go:*App.nextOpen"},
		"AfterOpen":            {"app/session.go:*App.nextOpen"},
		"Captured":             {"app/session.go:*App.captureSessionState"},
		"Done":                 {"app/workspace_startup.go:*App.finishStartupPaths"},
		"Remember":             {"app/workspace_startup.go:*App.upsertCatalogRestore"},
		"Steered":              {"app/workspace_startup.go:*App.steerStartup"},
	}},
	checkpointPackage + ".Offline": {host: true, free: []string{"Present", "Source", "Snapshot", "Reason", "SameRecord", "ShowUnavailable"}, steps: map[string][]string{
		"WithReason": {"app/unavailable.go:*App.addUnavailable"},
	}},
	checkpointPackage + ".Deferred": {host: true, free: []string{"Current"}, steps: map[string][]string{
		"Take":              {"app/workspace_recovery.go:*workspaceRuntime.takeNavigator"},
		"TakeForRepository": {"app/workspace_recovery.go:*workspaceRuntime.takePicker"},
		"Discard":           {"app/workspace_recovery.go:*workspaceRuntime.replacedPicker"},
	}},
	"xggit/internal/feature/undo.Queue": {host: true, steps: map[string][]string{
		"Staged":  {"app/undo_receipts.go:stageUndo"},
		"Advance": {"app/undo_receipts.go:*App.consumeUndoReceipt"},
		"Link":    {"app/undo_receipts.go:*App.consumeUndoReceipt"},
		"Moving":  {"app/undo_commands.go:*App.prepareUndoMove"},
	}},
	"xggit/internal/feature/undo.Progress": {host: true, free: []string{"Busy", "Generation", "Notice"}, steps: map[string][]string{
		"Begin":         {"app/undo_commands.go:*App.applyUndoReplay"},
		"Moved":         {"app/undo_commands.go:*App.prepareUndoMove"},
		"Finished":      {"app/undo_commands.go:*undoReplayIntent.release"},
		"Pushed":        {"app/undo.go:*session.pushUndo"},
		"ForCheckpoint": {"app/undo_checkpoint.go:*session.capturePendingUndo"},
	}},
	undoStateType: {free: []string{"Save", "Len", "Entries", "At", "Top", "Next", "Summary", "Matches", "GroupRemaining", "GroupEntries"}, steps: map[string][]string{
		// The raw transitions are internal to undo. No application owner may
		// publish only half of the pair.
		"Move": nil, "Effect": nil,
		"PrepareMove":   {"app/undo_commands.go:*App.prepareUndoMove"},
		"ReplayCurrent": {"app/undo_commands.go:*App.undoReplayGuard"},
		"Push":          {"app/undo.go:*session.pushUndo"},
		"Seal":          {"app/undo.go:*session.sealUndoGroup"},
		"Linked":        {"app/undo_receipts.go:*App.consumeUndoReceipt"},
		"Normalized":    {"app/undo_checkpoint.go:installSessionUndo"},
	}},
	"xggit/internal/feature/history.Inverse": {host: true, free: []string{"Blocked", "CheckReplay", "Kind", "Matches", "Origin", "Query", "Replay", "Requested", "ScopeOnly"}, steps: map[string][]string{"BindFilter": {"app/history_inverse.go:historyInverse.describe"}, "Install": {"app/history_inverse.go:installUndoHistoryState"}}},

	"xggit/internal/feature/navigator.Model": {free: []string{"Candidate", "Context", "Count", "Dirty", "EffectiveSelection", "Err", "Focus", "FocusSerial", "HasSourceHead", "InputSession", "Match", "Matches", "Position", "ReadingVersion", "RevealIndex", "RevealSerial", "Revision", "Row", "Source", "SourceIncludesCommits", "Summary", "Total", "WindowFact"}, steps: map[string][]string{
		"PanelView":     {"app/navigation_projection.go:*App.navigatorProjection"},
		"ResolveSubmit": {"app/navigation_host.go:*App.consumeNavigatorReport"},
		"Token":         {"app/navigation_input_commands.go:*App.navigatorToken"},
		"WithDirty":     {"app/navigator_actions.go:*App.invalidateNavigator"},
		"Failed":        {"app/navigator_actions.go:*App.executeNavigator"},
		"Closed":        {"app/navigator_actions.go:*App.closeNavigatorPanel"},
		"Restored":      {"app/navigator_checkpoint.go:installNavigatorWindow"},
		"Rebound":       {"app/navigator_checkpoint.go:*App.restoreNavigatorContext"},
		"Prepare":       {"app/navigation_input_commands.go:navigatorHost.Panel"},
		"Presented":     {"app/navigation_host.go:*App.consumeNavigatorReport"},
		"Presentation":  {"app/navigation_host.go:*App.prepareNavigatorPresentation"},
	}},
	"xggit/internal/feature/navigator.Trail": {free: []string{"Index", "IndexAt", "Len", "Can", "At", "All"}, steps: map[string][]string{
		"Describe":    {"app/ui_summary_repository.go:navState"},
		"Replaced":    {"app/navigation.go:replaceVisit", "app/page_visits.go:*App.applyVisit"},
		"AtIndex":     {"app/page_visits.go:*App.applyVisit"},
		"WithoutPage": {"app/page_visits.go:*session.removeVisitedPage"},
	}},
	"xggit/internal/feature/navigator.Receipts": {steps: map[string][]string{
		"Accept":           {"app/navigation_receipts.go:*App.consumeNavigationReceipt"},
		"FirstDestination": {"app/navigation_receipts.go:*App.projectTrail"},
		"FirstVisit":       {"app/navigation_receipts.go:*App.projectRecent"},
		"FirstRepository":  {"app/navigation_receipts.go:*App.projectRecentRepo"},
	}},
	"xggit/internal/feature/navigator.Recents": {free: []string{"Save", "Len", "At", "All", "MarshalJSON", "SameEntries"}, steps: map[string][]string{
		"PageStates":   {"app/navigator_recent.go:*App.recentPageStates"},
		"SavedCommits": {"app/navigator_sources.go:*App.savedNavigatorCommits"},
		"PageVisit":    {"app/navigator_recent.go:*App.recentPageVisit"},
		"Remember":     {"app/application_preferences.go:*App.installNavigatorVisit"},
		"Places":       {"app/activity_recents.go:*App.activityRecents"},
	}},
	"xggit/internal/feature/navigator.Pending": {free: []string{"Current"}, steps: map[string][]string{
		"Consume": {"app/navigator_actions.go:*App.navigatorArrived"},
	}},
	"xggit/internal/feature/sidebar.Request": {steps: map[string][]string{
		"Plan": {"app/sidebar_commands.go:*App.resolveSidebarInteraction"},
	}},
	"xggit/internal/feature/sidebar.FrameRows": {free: []string{"Key"}, steps: map[string][]string{
		"Model": {"app/sidebar_projection.go:*App.sidebarProjection"},
	}},
	"xggit/internal/feature/sidebar.RowList": {free: []string{"At", "Len", "CursorIndex", "All", "Exact"}, steps: map[string][]string{
		"Select": {"app/sidebar_location.go:*App.applyPageSidebarCursor"},
	}},
	"xggit/internal/feature/sidebar.Projection": {free: []string{"Key", "Closed", "LabelFocus", "AllCollapsed", "Directories", "Collapsed", "Describe", "Page", "Token"}, steps: map[string][]string{
		"List":     {"app/sidebar_projection.go:*App.sidebarProjection", "app/sidebar_location.go:*App.installSidebarCursor", "app/sidebar_location.go:*App.applyPageSidebarCursor", "app/tag_pages.go:tagHost.selectRow"},
		"Snapshot": {"app/sidebar_commands.go:*App.sidebarRowsSnapshot"},
	}},
	"xggit/internal/feature/sidebar.ReferenceCache": {
		free: []string{"Token", "Describe", "Page", "SuggestGroups"},
		steps: map[string][]string{
			"Refresh": {"app/session_references.go:*session.referenceLookup"},
			"Order":   {"app/sidebar_order.go:*App.sortedRefs"},
		}},
	"xggit/internal/feature/sidebar.State": {free: []string{"BaseOrder", "Checkpoint", "Closed", "Collapsed", "Cursor", "Filter", "FilterCollapsed", "FoldersFirst", "Group", "MarshalJSON", "Mode", "ModeID", "Order", "Orders", "Recorded", "Save", "Scope", "Sort", "WantsReferences"}, steps: map[string][]string{
		"RestoreControls": {"app/sidebar_checkpoint.go:installSidebarControls"},
		"RestoreMain":     {"app/sidebar_checkpoint.go:installMainSidebar"},
		"WithMode":        {"app/page_sidebar_state.go:*page.useSelectedReferences"},
		"WithSort":        {"app/page_sidebar_state.go:*page.initialSidebar"},
		"WithOrder":       {}, "ArrangedFavorites": {"app/page_sidebar_state.go:*page.installFavoriteOrder", "app/favorites_host.go:favoritesHost.Listed"},
		"WithCursor":          {"app/sidebar_location.go:*page.bindSidebarRows"},
		"SelectCursor":        {},
		"WithCollapsed":       {},
		"WithFilterCollapsed": {},
		"OpeningAll":          {"app/sidebar_commands.go:*App.sidebarContainerRows"},
		"Prepare":             {},
	}},
	"xggit/internal/feature/sidebar.Reading": {free: []string{"Position", "Version", "Serial", "Index", "Cursor"}, steps: map[string][]string{
		"Restored": {"app/sidebar_checkpoint.go:installMainSidebar"},
		"At":       {"app/sidebar_list.go:*App.captureSidebarComponentReading", "app/sidebar_list.go:*App.consumeSidebarReport"},
		"Showing":  {"app/sidebar_list.go:*App.prepareSidebarPresentation", "app/sidebar_location.go:*page.installSidebarSelection"},
	}},
	"xggit/internal/feature/sidebar.Membership": {free: []string{"Key", "Visible", "Allows", "Reading"}, steps: map[string][]string{
		"Plan":        {"app/sidebar_reference_read.go:*App.maintainSidebarReferenceReads"},
		"Leave":       {"app/sidebar_reference_read.go:*App.maintainSidebarReferenceReads"},
		"Invalidated": {"app/page_sidebar_state.go:*page.invalidateMembership", "app/sidebar_reference_read.go:*App.installSidebarReferenceRead", "app/sidebar_reference_read.go:*App.maintainSidebarReferenceReads"},
		"Delivered":   {"app/sidebar_reference_read.go:*App.installSidebarReferenceRead"},
	}},
	"xggit/internal/feature/sidebar.Interaction": {free: []string{}, steps: map[string][]string{
		"Targets": {"app/sidebar_commands.go:*App.resolveSidebarInteraction"},
		"Effects": {"app/sidebar_commands.go:*App.applySidebarInteraction"},
		"Install": {"app/sidebar_commands.go:*App.applySidebarInteraction"},
	}},
	"xggit/internal/feature/sidebar.ReferenceRead": {free: []string{}, steps: map[string][]string{
		"Read": {"app/sidebar_reference_read.go:*App.maintainSidebarReferenceReads"},
	}},
	"xggit/internal/feature/sidebar.Checkpoint": {free: []string{}, steps: map[string][]string{
		"Install": {"app/page_sidebar_state.go:restorePageSidebar"},
	}},

	"xggit/internal/feature/discussion.State": {
		free: []string{"Checkpoint", "Collapsed", "Comment", "Editing", "Expanded", "FindRevision", "HasList", "HistoryConfirm", "HistoryConfirmRevision", "HistoryOpen", "HistoryThread", "Line", "List", "Mount", "Open", "Panel", "Position", "Reading", "ReplacesMount", "Thread", "TodoHasDetails", "View", "VisibleCollapsed"},
		steps: map[string][]string{
			"AtReading":   {"app/collaboration_index.go:installReadingComment"},
			"AtWorking":   {"app/working_comment_locations.go:*App.openWorkingCommentLocation"},
			"OpenedTodo":  {"app/page_collaboration_state.go:*page.installTodoTarget"},
			"AtCommit":    {"app/collaboration_index.go:*App.openCollaborationLocation"},
			"WithView":    {"app/page_collaboration_state.go:*page.installCollaborationView"},
			"Finished":    {"app/page_collaboration_state.go:*page.finishEditor"},
			"Restored":    {"app/page_collaboration_state.go:*page.restoreCollaborationView"},
			"WithLine":    {"app/file_content.go:*App.installFileContent"},
			"WithComment": {"app/file_content.go:*App.installFileContent"},
		}},
	"xggit/internal/feature/discussion.Local": {
		free: []string{"Pending", "Count", "Drafts", "Client", "Draft"},
		steps: map[string][]string{
			"DisplayedSecret": {"app/management_collaboration.go:*App.projectManagementCollaboration"},
		}},
	"xggit/internal/feature/discussion.Management": {
		free: []string{"Client", "Opening", "RepoFilter", "Space", "VisibleClient"},
		steps: map[string][]string{
			"Waiting": {"app/management_collaboration.go:*App.beginManagementDraftRestore"},
			"Settle":  {"app/management_collaboration.go:*App.settleManagementDraftRestore"},
			"Cleared": {"app/management_collaboration.go:*App.clearDraftRestore"},
		}},
	"xggit/internal/feature/discussion.Change": {
		free: []string{"CanRead", "Target", "SameStore", "CheckView", "Data", "Verification"},
		steps: map[string][]string{
			"Release":            {"app/collaboration_commands.go:*App.beginCollaboration"},
			"Accept":             {"app/collaboration_commands.go:*App.applyCollaboration"},
			"Commit":             {"app/collaboration_commands.go:*App.applyCollaboration", "app/collaboration_management.go:*App.applyPagelessCollaboration"},
			"PendingDraft":       {"app/collaboration_commands.go:*App.applyCollaboration"},
			"Applied":            {"app/collaboration_commands.go:*App.applyCollaboration"},
			"AppliedWithoutPage": {"app/collaboration_management.go:*App.applyPagelessCollaboration"},
		}},
	updatesFeature + ".WindowRead": {steps: map[string][]string{
		"ReadTransaction": {"app/panel_open_commands.go:*App.applyPanelOpen"},
	}},
	updatesFeature + ".Engine": {
		free: []string{"Manager", "Task", "RevealTask", "InstallRunning", "Token", "TaskToken", "AvailableVersion", "Offers", "LatestCheck", "Line", "Confirming", "Panel", "Summary", "Unavailable"},
		steps: map[string][]string{
			"Opening":       {"app/panel_open_commands.go:panelsHost.Open"},
			"OpeningKey":    {"app/panel_open_commands.go:*App.panelOpenKey"},
			"Start":         {"app/updates_pages.go:*App.initUpdates"},
			"Load":          {"app/updates_pages.go:*App.initUpdates"},
			"StartChecking": {"app/app.go:Run"},
			"Reschedule":    {"app/reading.go:*App.syncReadingSettings"},
			"WatchInbox":    {"app/external_host.go:*App.startExternalMonitor"},
			"Confirm":       {"app/updates_pages.go:*App.confirmUpdate"},
			"Confirmed":     {"app/updates_pages.go:*App.confirmUpdate"},
			"Stop":          {"app/app.go:Run"},
		},
		keeper: "app/updates_pages.go:updatesHost.Updates",
	},
	restartFeature + ".Controller": {
		free: []string{"Pending", "Token", "Status", "Unavailable"},
		steps: map[string][]string{
			"Allow":      {"app/native_process_host.go:*App.initRestart"},
			"Refuse":     {"app/native_process_host.go:*App.initRestart"},
			"Closable":   {"app/restart_pages.go:*App.prepareApplicationClose"},
			"Saved":      {"app/restart_pages.go:*App.prepareApplicationClose"},
			"Shutdown":   {"app/app.go:Run"},
			"HandedOver": {"app/app.go:Run"},
			"Survives":   {"app/ui_command_execution.go:*App.cancelUICommands"},
		},
		keeper: "app/restart_pages.go:restartHost.Restarts",
	},
	// The application opens and closes the manager. What it installs and
	// restores is up to the two features.
	"xggit/internal/selfupdate.Manager": {free: []string{"Close", "Load", "Metadata"}, host: true},
	logsFeature + ".Engine": {
		free: []string{"Slots", "Text", "HasText", "DrawnText", "PanelSummary", "Summary", "FormValues", "Suggestions", "Unavailable", "Token", "CancelToken", "Save", "SoakTargets", "LatestID", "Differences"},
		steps: map[string][]string{
			"Mount":       {"app/logs_host.go:*App.mountLogs"},
			"Panel":       {"app/logs_host.go:*App.logsPanel"},
			"Drawn":       {"app/logs_host.go:*App.logsView"},
			"Check":       {"app/logs_host.go:*App.consumeLogs"},
			"Install":     {"app/logs_host.go:*App.consumeLogs"},
			"Resolve":     {"app/logs_host.go:*App.consumeLogs"},
			"Next":        {"app/logs_host.go:*App.consumeLogs"},
			"CaptureText": {"app/reader_pages.go:*bodyHost.Reader"},
			"Restore":     {"app/logs_checkpoint.go:installLogWindow"},
			"Resume":      {"app/logs_checkpoint.go:installLogWindow"},
			"Close":       {"app/panel_open_commands.go:*App.applyPanelOpen"},
			"StopReading": {"app/panel_open_commands.go:*App.applyPanelOpen"},
			"Stop":        {"app/app.go:Run"},
			"Release":     {"app/ui_command_execution.go:*App.cancelUICommands"},
		},
		keeper: "app/logs_pages.go:logsHost.Logs",
	},
	connectionsFeature + ".Engine": {
		free: []string{"Slots", "SettingsProbe", "VerifiesProgram", "VerifiesSettings", "Program"},
		steps: map[string][]string{
			"Window":        {"app/connection_host.go:*App.sshFrame"},
			"Profiles":      {"app/catalog_host.go:*App.catalogFrame"},
			"Restore":       {"app/connections_checkpoint.go:installConnectionWindow"},
			"VerifyStartup": {"app/app.go:Run"},
			"Stop":          {"app/app.go:Run"},
			"StopSettings":  {"app/auxiliary_commands.go:*App.resolvePanelClose"},
			"StopWindow":    {"app/connections_pages.go:*App.stopSSHWindow"},
			"ForgetProgram": {"app/settings_pages.go:settingsGit.Forget"},
			"Retire":        {"app/panel_coordination.go:*App.coordinateCommittedPanels"},
		},
		keeper: "app/connections_pages.go:connectionsHost.Connections",
	},
	// The application shows the SSH window and types into it with commands that
	// all windows share.
	connectionsFeature + ".State": {
		free: []string{"Form", "Open", "Session", "Opening", "Prepared", "Executor", "Check", "Tested", "Save", "ClosedForm", "ClosedKey", "WindowFact"},
		steps: map[string][]string{
			"WithWindow":  {"app/connections_pages.go:*App.setSSHWindow"},
			"WithForm":    {"app/connections_pages.go:*App.setSSHForm"},
			"WithOpening": {"app/connections_pages.go:*App.noteSSHOpening"},
		},
		host: true,
	},
	// The catalog knows how a source is saved. The application reads the
	// repository for it and changes the open pages, so it uses the slot.
	catalogFeature + ".SourceOwners": {free: []string{"Prior", "Validate", "Replace", "Transition"}, steps: map[string][]string{
		"Release": {"app/read_lifecycle.go:*App.beginReadLifecycle"},
	}},
	catalogFeature + ".Readings": {
		free: []string{"Keys", "Find"},
		steps: map[string][]string{
			"Install":  {"app/catalog_checkpoint.go:installSourceReadings", "app/catalog_closing_snapshot.go:*App.installCatalogClosingSnapshot", "app/catalog_source_execution.go:*App.installCatalogSource"},
			"Capture":  {"app/catalog_checkpoint.go:captureSourceReadings"},
			"Remember": {"app/catalog_actions.go:*App.rememberCatalogSession"},
			"Forget":   {"app/catalog_restore.go:*App.forgetClosedCatalogReading"},
			"Restore":  {"app/catalog_persistence.go:*App.catalogPrepareRestore"},
		}},
	catalogFeature + ".Engine": {
		free: []string{"Store", "Broken", "Available", "Snapshot", "Home", "OpenChoices", "Draft", "Fresh", "Profile", "FreshProfile", "Token", "RowsToken", "DraftToken", "Current", "Reading", "Saved", "EditingKey", "ShowsProfile", "Stoppable", "Showing", "Untouched", "RouteTo"},
		steps: map[string][]string{
			"Independent": {"app/execution_binding.go:*App.configuredExecutionForLocation"},
			"ForTask":     {"app/execution_binding.go:*App.executionForLocation"},
			"Use":         {"app/repository_catalog.go:*App.loadCatalog"},
			"MarkBroken":  {"app/repository_catalog.go:*App.loadCatalog"},
			"Legacy":      {"app/repository_catalog.go:*App.syncCatalogWithBackup"},
			"Migrated":    {"app/repository_catalog.go:*App.syncCatalogWithBackup"},
			"Failed":      {"app/catalog_pages.go:*App.catalogFailure"},
			"Recovered":   {"app/catalog_pages.go:*App.catalogRecovered"},
			"SyncGit":     {"app/catalog_profiles.go:sharedProfiles.SyncGit"},
			"Slot": {
				"app/app.go:Run", "app/catalog_host.go:*App.catalogFrame", "app/catalog_profiles.go:sharedProfiles.Slot", "app/catalog_source_commands.go:*App.resolveCatalogSource",
				"app/catalog_source_execution.go:*App.catalogSourceTaskGuard", "app/catalog_source_execution.go:*App.applyCatalogSource", "app/catalog_source_execution.go:*App.publishCatalogSourceBinding", "app/catalog_source_execution.go:*App.installCatalogSource",
				"app/catalog_write_commands.go:*App.resolveCatalogWrite", "app/catalog_write_commands.go:*App.catalogWriteTaskGuard", "app/catalog_write_commands.go:*App.applyCatalogWrite",
				"app/panel_open_commands.go:*App.applyPanelOpen", "app/task_cancel_commands.go:*App.scanCommandJobs",
			},
			"Verifying":   {"app/catalog_profiles.go:sharedProfiles.Verifying", "app/catalog_source_execution.go:*App.applyCatalogSource", "app/catalog_write_commands.go:*App.applyCatalogWrite"},
			"Settle":      {"app/catalog_profiles.go:sharedProfiles.Settle"},
			"Describe":    {"app/catalog_host.go:*App.catalogFrame"},
			"WindowGuard": {"app/catalog_host.go:*App.catalogFrame"},
			"Editor":      {"app/catalog_host.go:*App.catalogFrame"},
			"Order":       {"app/catalog_host.go:*App.catalogFrame"},
			"Welcome":     {"app/catalog_host.go:*App.welcomeFrame"},
			"KeepReading": {"app/catalog_host.go:*App.catalogFrame"},
			"Drawn":       {"app/management_host.go:*App.managementView"},
			"Restore":     {"app/catalog_checkpoint.go:installCatalogWindow"},
		},
		keeper: "app/catalog_pages.go:catalogHost.Catalog",
	},
	catalogFeature + ".State": {
		free: []string{"Shown", "Path", "Session", "Summary", "Lifetime", "Problem"},
		steps: map[string][]string{
			"WithPath":   {"app/catalog_pages.go:*App.setCatalogPath"},
			"WithResult": {"app/catalog_host.go:*App.noteCatalogResult"},
		},
		host: true,
	},
	// What a command of the application does to the window is part of its commit.
	catalogFeature + ".Settled": {
		steps: map[string][]string{
			"Effects": {"app/catalog_source_execution.go:*App.installCatalogSource"},
			"Install": {"app/catalog_source_execution.go:*App.installCatalogSource"},
			"Save":    {},
		},
		host: true,
	},
	catalogFeature + ".proposal": {
		free: []string{"Before", "Location", "Expected", "Executor", "FromWindow", "Saved"},
		host: true,
	},
	catalogFeature + ".Route": {free: []string{"Reference", "Holds"}, host: true},
	catalogFeature + ".Saving": {
		free: []string{"Reference", "Verifies", "Valid", "Guard", "Target"},
		steps: map[string][]string{
			"WriteStages": {"app/catalog_write_commands.go:*App.publishCatalogWrite"},
			"Command":     {"app/catalog_write_commands.go:*App.resolveCatalogWrite"},
			"Reach":       {},
			"Plan":        {"app/catalog_write_commands.go:*App.resolveCatalogWrite"},
			"AfterWrite":  {"app/catalog_write_commands.go:*App.continueCatalogWrite"},
			"Observed":    {"app/catalog_write_commands.go:*App.applyCatalogWrite"},
			"Save":        {"app/catalog_write_commands.go:*App.publishCatalogWrite"},
		},
		host: true,
	},
	catalogFeature + ".Rebinding": {
		free: []string{"Reference", "Base", "Archived", "Valid", "Guard", "Target"},
		steps: map[string][]string{
			"WriteStages": {"app/catalog_source_execution.go:*App.acceptCatalogSource"},
			"Command":     {"app/catalog_source_commands.go:*App.resolveCatalogSource", "app/catalog_source_execution.go:catalogHost.RebindCatalogSource"},
			"Reopen":      {"app/catalog_source_commands.go:*App.resolveCatalogSource"},
			"Reach":       {"app/catalog_source_commands.go:*App.resolveCatalogSource"},
			"Observed":    {"app/catalog_source_execution.go:*App.acceptCatalogSource"},
			"Save":        {"app/catalog_source_execution.go:*App.publishCatalogSourceBinding"},
			"Settled":     {},
			"StagePanel":  {"app/catalog_source_execution.go:*App.prepareCatalogSourcePanel"},
		},
		host: true,
	},
	catalogFeature + ".ReloadProgress": {free: []string{"Prepared", "Watching", "WaitingForTasks", "Owns"}, steps: map[string][]string{
		"Expect":  {"app/catalog_reload_commands.go:*App.startCatalogReload"},
		"Install": {"app/catalog_reload_commands.go:*App.installCatalogReload", "app/catalog_source_execution.go:*App.installCatalogSource"},
		"Track":   {"app/catalog_reload_commands.go:*App.trackCatalogReloadTask"},
		"Observe": {"app/catalog_reload_commands.go:*App.coordinateCatalogReload"},
		"Settle":  {"app/catalog_reload_commands.go:*App.settleCatalogReloads"},
		"Release": {"app/read_lifecycle.go:*App.beginReadLifecycle"},
	}},
	catalogFeature + ".Archiving": {
		free: []string{"Command", "Reference", "Archived", "Closes", "Targets", "Valid"},
		steps: map[string][]string{
			"WriteStages": {"app/catalog_closure_commands.go:*App.applyCatalogClosure"},
			"Result":      {"app/catalog_closure_commands.go:*App.applyCatalogClosure"},
			"Closed":      {"feature/catalog/closure.go:LiveSessions.ClosingEffects"},
			"Activated":   {"feature/catalog/closure.go:LiveSessions.ClosingEffects"},
			"Save":        {"app/catalog_closure_commands.go:*App.applyCatalogClosure"},
		},
		host: true,
	},
	catalogFeature + ".Opening": {
		free: []string{"Location", "Expected"},
		steps: map[string][]string{
			"WriteStages": {"app/catalog_activation_commands.go:*App.installCatalogActivation"},
			"Reopen":      {"app/catalog_activation_commands.go:*App.prepareCatalogActivation"},
			"Observed":    {"app/catalog_activation_commands.go:*App.installCatalogActivation"},
		},
		host: true,
	},
	catalogFeature + ".Written": {
		steps: map[string][]string{
			"Install": {
				"app/catalog_write_commands.go:*App.publishCatalogWrite", "app/catalog_source_execution.go:*App.publishCatalogSourceBinding",
				"app/catalog_closure_commands.go:*App.applyCatalogClosure", "app/catalog_activation_commands.go:*App.installCatalogActivation",
			},
		},
		host: true,
	},
	catalogFeature + ".Change": {
		steps: map[string][]string{
			"Valid":   {"app/panel_open_commands.go:*App.applyPanelOpen"},
			"Stops":   {"app/panel_open_commands.go:*App.applyPanelOpen"},
			"Result":  {"app/panel_open_commands.go:*App.applyPanelOpen"},
			"Install": {"app/panel_open_commands.go:*App.applyPanelOpen"},
			"Settle":  {"app/panel_open_commands.go:*App.applyPanelOpen"},
		},
		host: true,
	},
	catalogFeature + ".Edit": {
		steps: map[string][]string{
			"Effects": {"app/catalog_folders.go:catalogFolders.Fill"},
			"Target":  {"app/catalog_folders.go:catalogFolders.Fill"},
			"Install": {"app/catalog_folders.go:catalogFolders.Fill"},
		},
		host: true,
	},
	browseFeature + ".Engine": {
		free: []string{"Report", "Opening", "Validate"},
		steps: map[string][]string{
			"Open":     {"app/app.go:*App.choose"},
			"HandOver": {"app/browse_pages.go:*App.closeBrowser"},
			"Window":   {"app/browse_host.go:*App.browseFrame"},
			"Order":    {"app/browse_host.go:*App.consumeBrowseReport"},
		},
		keeper: "app/browse_pages.go:browseHost.Browser",
	},
	browseFeature + ".State": {free: []string{"Open", "Session"}, host: true},
	settingsFeature + ".Engine": {
		free: []string{"Report", "Token"},
		steps: map[string][]string{
			"Ready":    {"app/settings_apply.go:connectionSettings.Pending"},
			"Window":   {"app/settings_host.go:*App.settingsFrame"},
			"Check":    {"app/settings_host.go:*App.consumeSettingsReport"},
			"Scrolled": {"app/settings_host.go:*App.consumeSettingsReport"},
			"Read":     {"app/settings_host.go:*App.consumeSettingsReport"},
			"Fits":     {"app/settings_host.go:*App.consumeSettingsReport"},
			"Order":    {"app/settings_host.go:*App.consumeSettingsReport"},
			"Saved":    {"app/settings_checkpoint.go:captureSettingsWindow"},
			"Restore":  {"app/settings_checkpoint.go:installSettingsWindow"},
		},
		keeper: "app/settings_pages.go:settingsHost.Settings",
	},
	// Opening the window, the theme editor and the line spacing also concern
	// other windows. What is typed changes only by the feature's own command.
	settingsFeature + ".State": {
		free: []string{"Open", "Session", "Form", "LimitText", "Category", "Shows", "Lifetime", "Numbers", "Key", "WindowFact"},
		steps: map[string][]string{
			"Filled":     {"app/panel_open_commands.go:*App.finishPanelOpen", "app/settings_pages.go:*App.showSettingsWindow"},
			"WithWindow": {"app/settings_apply.go:connectionSettings.Pending", "app/settings_pages.go:*App.installThemeChoice", "app/settings_pages.go:*App.showSettingsWindow", "app/settings_pages.go:*App.dismissSettingsWindow"},
			"WithTheme":  {"app/theme_pages.go:themeSettings.FormKey", "app/settings_pages.go:*App.installThemeChoice"},
			"Rebased":    {"app/settings_pages.go:*App.rebaseSettingsSpacing"},
		},
		host: true,
	},
	// The two entries are what the feature sees of the Git program, and what the
	// application hands it.
	settingsFeature + ".Git":         {free: []string{"Verifying"}, steps: map[string][]string{"Forget": {}}, host: true},
	"xggit/internal/app.settingsGit": {free: []string{"Verifying"}, steps: map[string][]string{"Forget": {}}, host: true, port: true},
	"xggit/internal/preferencefile.File": {
		free: []string{"Values", "Encode", "WithoutLegacySessions"},
		steps: map[string][]string{
			"WithValues": {"app/settings_pages.go:settingsStore.Save", "app/settings_apply.go:connectionSettings.Pending", "app/toolbar_use.go:*App.coordinateToolbarUse", "app/editor_display.go:*App.editorPlan"},
		},
		host: true,
	},
	"xggit/internal/preferences.ReadingValues": {free: []string{"Avatars", "NoListHover"}},
	"xggit/internal/preferences.ControlValues": {free: []string{"Titlebar"}},
	"xggit/internal/preferences.Values": {
		free: []string{"Known", "Form"},
		steps: map[string][]string{
			"With":         {"feature/connections/submission.go:SubmittedSettings"},
			"WithTitlebar": {"feature/settings/titlebar.go:*bar.Apply"},
		},
	},
	themeFeature + ".Engine": {
		free: []string{"Report", "Draft"},
		steps: map[string][]string{
			"Window":   {"app/theme_host.go:*App.themeFrame"},
			"Belongs":  {"app/theme_host.go:*App.consumeThemeReport"},
			"Scrolled": {"app/theme_host.go:*App.consumeThemeReport"},
			"Order":    {"app/theme_host.go:*App.consumeThemeReport"},
			"Refused":  {"app/theme_host.go:*App.consumeThemeReport"},
			"Focus":    {"app/theme_host.go:*App.consumeThemeReport"},
			"Saved":    {"app/theme_checkpoint.go:captureThemeWindow"},
			"Restore":  {"app/theme_checkpoint.go:installThemeWindow"},
		},
		keeper: "app/theme_pages.go:themeHost.Themes",
	},
	themeFeature + ".State": {
		free:  []string{"Open", "Previewing", "Returns", "Edited", "Field"},
		steps: map[string][]string{"Palette": {"app/theme_pages.go:*App.refreshTheme"}},
		host:  true,
	},
	// The window carries out a request for the focus once, and only for what it
	// was made for.
	keyboardFeature + ".State": {
		free: []string{"Serial", "Waiting", "Summary"},
		steps: map[string][]string{
			"GivenUp": {"app/keyboard_pages.go:*App.cancelKeyboardTransfer"},
			"Checked": {"app/keyboard_host.go:*App.updateKeyboardFocus"},
			"Done":    {"app/keyboard_host.go:*App.updateKeyboardFocus"},
		},
		host: true,
	},
	// The application reads the lines for the page and mounts it. What a command
	// makes of the state it installs itself.
	blameFeature + ".State": {
		free: []string{"All", "Count", "HasContent", "Identity", "Restoring", "Reading", "Phase", "Shown", "Lines", "Row", "Selected", "SelectedLine", "Position", "Version", "Delivery", "Document", "Selection", "Save", "FormValues"},
		steps: map[string][]string{
			"PageNavigation": {"app/blame_pages.go:*App.blameNavigationState"},
			"Awaiting":       {"app/blame_pages.go:*page.awaitBlame"},
			"WithRead":       {"app/blame_read_result.go:*App.beginBlameRead"},
			"WithoutRead":    {"app/blame_read_result.go:*App.beginBlameRead", "app/blame_read_result.go:*App.publishBlameResult"},
			"WithContent":    {"app/blame_pages.go:*page.showBlame"},
			"WithPosition":   {"app/blame_pages.go:*page.captureBlameComponentPose", "app/blame_pages.go:blameHost.Page", "app/blame_checkpoint.go:captureBlameReading"},
			"MovedTo":        {"app/page_list_reading.go:blameTop", "app/blame_checkpoint.go:installBlameReading"},
			"WithDelivered":  {"app/blame_host.go:*App.consumeBlameReport"},
			"WithSelection":  {"app/blame_checkpoint.go:installBlameSelection"},
		},
		host: true,
	},
	// The same holds for a page of results, and for the file around a match.
	searchFeature + ".State": {
		free: []string{"HasSubset", "ListKey", "Identity", "Count", "Match", "Pending", "Subset", "Owns", "Waiting", "Again", "Shown", "Query", "Matches", "Files", "Row", "Selected", "Marked", "MarkedMatches", "Position", "Version", "Delivery", "Document", "Title", "Unread", "Asks", "File", "Ready", "Displayed", "Save", "Applied", "Named", "Summary", "FormValues"},
		steps: map[string][]string{
			"NeedsContext":    {"app/search_context_result.go:*App.searchContext"},
			"Freeze":          {"app/search_read_result.go:*App.newSearchRead"},
			"StartQuery":      {"app/search_read_result.go:*App.searchText"},
			"SelectedResults": {"app/search_pages.go:*App.selectedSearchTab"},
			"NavigationState": {"app/result_navigation.go:resultNavigationState"},
			"ReadingQuery":    {"app/navigator_page_identity.go:searchTarget"},
			"AppliedQuery":    {"app/query_failure.go:appliedCodeQueryState"},
			"PageReady":       {"app/page_kinds.go:searchReady"},
			"Within":          {"app/search_checkpoint.go:installPageSearch", "app/search_pages.go:*page.fillResults"},
			"Awaiting":        {"app/search_read_result.go:*App.readRestoredSearch"},
			"NotWaiting":      {"app/page_slots.go:*page.awaitRestore"},
			"WithRead":        {"app/search_read_result.go:*App.beginSearchRead"},
			"WithResults":     {"app/search_pages.go:*page.showResults"},
			"Asking":          {"app/search_context_result.go:*App.readNearby"},
			"WithNearby":      {"app/search_context_result.go:*App.publishNearby"},
			"WithPosition":    {"app/search_pages.go:*page.shownSearch"},
			"WithScroll":      {"app/search_pages.go:*page.shownSearch"},
			"MovedTo":         {"app/page_list_reading.go:searchTop"},
			"ScrolledTo":      {"app/search_checkpoint.go:installMatchReading"},
			"WithDelivered":   {"app/search_host.go:*App.consumeSearchReport"},
			"WithSelection":   {},
			"RevealedTo":      {},
		},
		host: true,
	},
	// A file list is installed only by the feature command, a guarded
	// page read, a change of comparison, or restoration of the reading pose.
	"xggit/internal/feature/history.Enrichment": {
		free: []string{"AcceptsBatch", "Blocks", "Current", "Full", "Generation", "Hidden", "Input", "Progress", "Snapshot", "CheckWindow"},
		steps: map[string][]string{
			"Deliver":        {"app/history_background.go:*App.advanceHistoryWorkers"},
			"PrepareControl": {"app/history_background.go:*page.backgroundPlan"},
			"Schedule":       {"app/history_background.go:*App.advanceHistoryWorkers"},
			"Starting":       {"app/history_background.go:*App.advanceHistoryWorkers"},
			"Batch":          {"app/history_background.go:*App.advanceHistoryWorkers"},
			"Control":        {"app/history_background.go:*page.backgroundPlan"},
			"Interrupted":    {"app/history_background.go:*page.backgroundPlan"},
		},
	},
	"xggit/internal/feature/pages.ResultCache": {steps: map[string][]string{"Observe": {"app/result_projection.go:resultProjection"}}},
	"xggit/internal/feature/history.FindVersions": {free: []string{"Intent", "Revision"}, steps: map[string][]string{
		"Requested": {"app/history_locate.go:*page.historyLocateAction", "app/list_find.go:*page.historyFindPlan"},
		"Published": {"app/history_scan.go:*App.advanceHistoryScan", "app/history_scan.go:*page.revealFindHit"},
		"Converted": {"app/history_requests.go:*App.applyHistoryInputs"},
		"Reading":   {"app/history_read_result.go:*App.beginHistoryRead"},
	}},
	"xggit/internal/feature/history.Tracker": {
		free: []string{"CanPreview", "CanceledFor", "Candidates", "Complete", "KeepCancellation", "Key", "Locate", "Matches", "NeedsPreview", "Owns", "Pending", "Problem", "Progress", "Result", "Step", "Stopped"},
		steps: map[string][]string{
			"JumpRow":        {"app/history_scan.go:*App.readFindTarget"},
			"TargetStep":     {"app/history_scan.go:*App.readFindTarget"},
			"ReceiveJump":    {"app/history_scan.go:*App.readFindTarget"},
			"ReceivePreview": {"app/history_scan.go:*App.readFindPreview"},
			"Advance":        {"app/history_scan.go:*App.advanceHistoryScan"},
			"Reconcile":      {"app/history_scan.go:*App.advanceHistoryScan"},
			"Delivered":      {"app/history_scan.go:*App.advanceHistoryScan"},
			"PreviewCurrent": {"app/history_scan.go:*App.advanceHistoryScan"},
			"WithProgress":   {"app/history_scan.go:*App.advanceHistoryScan"},
			"WithIndex":      {"app/history_scan.go:*App.readFindTarget"},
			"WithStep":       {},
			"WithTarget":     {},
			"WithoutMove":    {"app/history_scan.go:*page.dropLocateMove"},
			"Failed":         {"app/history_scan.go:*App.advanceHistoryScan"},
		},
	},
	"xggit/internal/feature/history.Acknowledgements": {
		steps: map[string][]string{
			"Selection":       {"app/history_command_port.go:*historyCommandBridge.finishSelection"},
			"SignMenu":        {"app/history_command_port.go:*historyCommandBridge.menuResult"},
			"VerifyMenu":      {"app/history_host.go:*App.consumeHistoryReport"},
			"VerifySelection": {"app/history_host.go:*App.consumeHistoryReport"},
		},
	},
	"xggit/internal/feature/history.RowCache": {
		steps: map[string][]string{
			"Frame": {"app/history_projection.go:*App.projectHistory"},
			"Prune": {"app/history_rows_cache.go:*App.pruneHistoryRows"},
		},
	},
	"xggit/internal/feature/history.MatchCache": {
		steps: map[string][]string{
			"Rows":     {"app/history_projection.go:*App.projectHistory"},
			"Subject":  {"app/history_scan.go:*page.ensureLocateScan"},
			"Decorate": {"app/history_projection.go:*App.projectHistory"},
		},
	},
	"xggit/internal/feature/history.RowProjection": {
		free: []string{"Index", "Rows", "Version", "Selected"},
		steps: map[string][]string{
			"Token":   {"app/history_selection.go:historyProjectionToken"},
			"Observe": {"app/history_selection.go:historyProjection"},
			"Graph":   {"app/history_graph_commands.go:historyGraphState"},
		},
	},
	"xggit/internal/feature/history.NextRead": {steps: map[string][]string{
		"RecordSearch": {"app/history_requests.go:*page.requestSearchRecord", "app/history_requests.go:*App.applyHistoryInputs"},
		"Retry":        {"app/history_requests.go:*App.retryQuery"},
		"Opened":       {"app/history_search.go:*App.selectedHistoryTab", "app/identity_search.go:*App.applyIdentitySearch"},
		"Advance":      {"app/history_search.go:*App.stepHistory"},
		"TakeSearch":   {"app/history_read_result.go:*App.prepareHistoryRead"},
		"TakeTarget":   {"app/history_read_result.go:*App.prepareHistoryRead"},
	}},
	"xggit/internal/feature/history.Queries": {
		free: []string{"Attempt", "EditBase", "EditScope", "Failed", "FailureState", "FilterView", "Requested", "RetryDisabled", "RunningHistory", "SavedRequest"},
		steps: map[string][]string{
			"Retry":   {"app/history_requests.go:*App.retryQuery"},
			"Start":   {"app/query_failure.go:beginQuery"},
			"Settled": {"app/query_failure.go:settleQuery"},
		},
	},
	"xggit/internal/feature/history.State": {
		free: []string{"All", "AppliedConditions", "AppliedFilter", "AppliedRange", "AppliedScope", "Baseline", "CanFold", "CheckSearch", "Checkpoint", "Commit", "CommitKey", "Commits", "CompleteMessages", "ConditionFocus", "ConditionX", "ConditionY", "ConditionsHidden", "CountDetail", "CountLabel", "Criteria", "CurrentFilter", "Cursor", "DescribeScope", "DetailSource", "DisplayedFilter", "Document", "Draft", "DraftIsExpression", "EditorContext", "ExactCount", "ExactQuery", "Excludes", "ExpandDetail", "FileLocator", "Filters", "FiltersOpen", "Find", "FoldAction", "FoldIndex", "FoldTargets", "Foldable", "FoldableCount", "Folded", "Folds", "Follow", "GraphSummary", "GraphX", "HasAppliedFilter", "HasSelection", "Hidden", "HiddenCount", "HiddenCountRefs", "Highlights", "ID", "IdentityTab", "Included", "IncludedCount", "Includes", "Indexed", "InitialCommit", "InputSnapshot", "Inputs", "IsMerge", "Jump", "Lane", "Lanes", "LegacyFilter", "Len", "Lineage", "List", "Listed", "Loaded", "Lookup", "MetadataRow", "More", "Navigate", "PageConditions", "PageFilters", "PageReferences", "PagedPosition", "ParentNowAvailable", "Position", "Preferred", "Previous", "Query", "QueryMatches", "RangeFor", "Reading", "ReadingAnchor", "ReadingChange", "ReadingRowsToken", "ReferenceInput", "ReferenceMode", "ReferenceState", "ReferenceTips", "ReplaceSummary", "ReusableFile", "Row", "RowIndex", "RowsKey", "SavedRange", "Scan", "Scope", "SearchLabel", "SearchScope", "SelectTerms", "Selected", "SelectionForTerms", "SelectionMatches", "SelectionState", "SelectionTab", "SelectionToken", "Series", "ShownSearch", "Start", "Step", "SuggestFolds", "Table", "TermSelection", "Terms", "Tip", "TipCount", "Tips", "ValidateConfiguration", "Visible", "VisibleCommit", "VisibleID", "VisibleIDs", "VisibleRow", "VisibleSummary", "VisitChanged", "VisitedRow", "Window"},
		steps: map[string][]string{
			"ReceiveRows":             {"app/history_read_result.go:*App.installHistoryResult"},
			"Adding":                  {},
			"RestoredSelection":       {},
			"ReplayQuery":             {"app/search_records.go:prepareRecordedSearch"},
			"DisplayedDetail":         {"app/detail_requests.go:rememberDetail"},
			"FixedWindow":             {"app/fixed_file_commands.go:*App.applyFixedFileNavigation"},
			"ApplyFind":               {"app/list_find.go:*page.historyFindPlan"},
			"VisitWindow":             {"app/page_visits.go:restoreHistoryWindow"},
			"WithVisitSelection":      {"app/page_visits.go:*App.applyVisit"},
			"WithVisitWindow":         {"app/page_visits.go:*App.applyVisit"},
			"StartRecent":             {"app/navigator_recent_typed.go:*App.rebuildRecentTypedPage"},
			"WithRecentWindow":        {"app/navigator_recent_history.go:readRecentHistoryPage"},
			"SearchSummary":           {"app/history_search.go:historySearchState"},
			"WithRelated":             {"app/related_references.go:*App.openRelatedReferences"},
			"LocationRows":            {"app/history_location_execution.go:*App.publishHistoryLocation"},
			"LocationWindow":          {"app/history_location_execution.go:*App.publishHistoryLocation"},
			"PreviewLocation":         {"app/history_location_execution.go:*App.publishHistoryLocation"},
			"PrepareLocation":         {"app/history_location_execution.go:*App.applyHistoryLocation"},
			"WithLocationDraft":       {"app/history_location_execution.go:*App.applyHistoryLocation"},
			"WithFinalPose":           {"app/history_reading.go:*page.captureHistoryComponentPose"},
			"ResumeCursor":            {"app/history_read_result.go:*App.installHistoryReading"},
			"ExternalRow":             {"app/history_read_result.go:*App.installHistoryResult"},
			"ResetWindow":             {"app/history_read_result.go:*App.installHistoryResult"},
			"Arrival":                 {"app/history_read_result.go:*App.prepareHistoryInstallation"},
			"AcceptsSource":           {"app/history_read_result.go:*historyReadPlan.sourceCurrent"},
			"PrepareWindow":           {"app/history_read_result.go:*App.prepareHistoryRead"},
			"ReadFilters":             {"app/history_read_result.go:*App.prepareHistoryRead"},
			"AfterJump":               {"app/history_scan.go:*App.readFindTarget"},
			"PrepareLoad":             {"app/history_read_commands.go:*App.prepareHistoryCommand"},
			"RevealLane":              {"app/graph_viewport.go:*App.revealGraphLane"},
			"PlanScope":               {"app/reference_scope_commands.go:prepareReferenceScope"},
			"AfterDetailCancellation": {"app/task_cancel_commands.go:cancelPageRead"},
			"Fingerprints":            {"app/page_observation.go:*page.observationKeys"},
			"SelectedIDs":             {"app/page_observation.go:*page.observedSelection"},
			"NavigationQueryToken":    {"app/navigation_menus.go:*App.navigationMenuToken", "app/cli_find_guard.go:*page.cliHistoryFindToken"},
			"AnchorPosition":          {"app/history_checkpoint.go:restoreHistoryReading"},
			"RestoreViewport":         {"app/history_checkpoint.go:restoreHistoryReading"},
			"WithLegacyDraft":         {"app/history_checkpoint.go:installLegacyFilterDraft"},
			"RestoreTraversal":        {"app/history_checkpoint.go:installMainTraversal"},
			"RestoreReferences":       {"app/history_checkpoint.go:installMainTraversal"},
			"LimitedQuery":            {"app/operation_snapshot.go:*App.operationState"},
			"ForIdentity":             {"app/identity_search.go:prepareIdentitySearch"},
			"ApplyFold":               {"app/history_graph_commands.go:*App.applyHistoryFold"},
			"EditDraft":               {"app/search_input.go:*App.searchInputPlan"},
			"EditedInputs":            {"app/history_requests.go:*App.applyHistoryInputs"},
			"Installed":               {"app/history_read_result.go:*page.installHistoryRange"},
			"Positioned":              {"app/history_checkpoint.go:installHistoryPosition"},
			"PrepareFold":             {"app/history_graph_commands.go:prepareHistoryFold"},
			"PrepareInputs":           {"app/history_input_commands.go:prepareHistoryInputs"},
			"PrepareRead":             {"app/history_read_result.go:*App.beginHistoryRead"},
			"Published":               {"app/history_read_result.go:*App.installHistoryResult"},
			"Remapped":                {"app/history_graph_commands.go:remapHistoryGraphCursor"},
			"Restored":                {"app/history_checkpoint.go:installAppliedHistory"},
			"Selecting":               {"app/comparison_pages.go:comparisonHost.ShowCommit", "app/comparison_pages.go:comparisonHost.ShowCompared", "app/history_read_result.go:*App.installHistoryReading"},
			"WithCanFold":             {"app/app.go:newPage"},
			"WithChoice":              {"app/history_selection_execution.go:*App.applyHistorySelection"},
			"WithConditionFocus":      {"app/history_host.go:*App.consumeHistoryReport", "app/display_panels.go:*App.panelPlan"},
			"WithConditionX":          {},
			"AcceptFrame":             {"app/history_host.go:*App.installHistoryComponentReading"}, "WithLivePose": {"app/history_host.go:*App.installHistoryComponentReading"},
			"WithConditionY":       {},
			"WithConditionsHidden": {"app/display_panels.go:*App.panelPlan"},
			"WithDraft":            {"app/app.go:newPage", "app/identity_search.go:prepareIdentitySearch", "app/navigator_recent_typed.go:*App.reopenSearch", "app/pages.go:*App.codeSearch", "app/search_pages.go:*App.selectedSearchTab", "app/tag_pages.go:*page.showTag"},
			"WithFiltersOpen":      {"app/display_panels.go:*App.panelPlan"},
			"WithFindHit":          {"app/history_scan.go:*page.revealFindHit"},
			"WithFolds":            {"app/app.go:newPage"},
			"WithFollow":           {"app/file_reading_options.go:*App.applyFileReadingOptions"},
			"WithGraphX":           {"app/graph_viewport.go:*App.revealGraphLane", "app/history_read_result.go:*App.installHistoryResult"},
			"WithHidden":           {"app/app.go:newPage"},
			"WithIncluded":         {"app/app.go:newPage"},
			"WithInputs":           {"app/history_checkpoint.go:installHistoryInputs"},
			"WithPosition":         {"app/history_reading.go:*historyPageState.restoreHistoryPosition"},
			"WithQuery":            {"app/fixed_file_commands.go:*App.applyFixedFileNavigation", "app/history_search.go:*App.selectedHistoryTab", "app/pages.go:*App.filePage"},
			"WithReferenceMode":    {"app/app.go:newPage"},
			"WithRow":              {"app/app.go:newPage"},
			"WithScope":            {"app/reference_scope_commands.go:*App.applyReferenceScope"},
			"WithStart":            {"app/history_read_result.go:*App.installHistoryResult"},
		}, host: true,
	},
	"xggit/internal/feature/detail.State": {
		free: []string{"Parent", "Part", "Parts", "Focused", "Hidden", "Info", "X", "Y", "Notice", "Counts", "Save", "Scroll", "Layout"},
		steps: map[string][]string{
			"InfoReading":   {"app/detail_component_reading.go:*page.infoReadingValue"},
			"WithNotice":    {"app/app.go:*page.clearCommitDetailsState", "app/artifact_pages.go:*App.loadArtifact", "app/detail_read_result.go:*App.installDetailResult", "app/file_content.go:*App.installFileContent", "app/history_location_execution.go:*historyLocationIntent.release", "app/navigator_recent_typed.go:*App.reopenComparison", "app/page_display.go:installFileIdentity", "app/task_cancel_commands.go:*App.applyTaskCancel", "app/task_cancel_commands.go:cancelPageRead"},
			"WithParent":    {"app/collaboration_index.go:*App.openCollaborationLocation", "app/comparison_pages.go:comparisonHost.ShowCompared", "app/comparison_pages.go:comparisonHost.ShowConfigured", "app/history_selection_execution.go:*App.applySelectedCommitState", "app/page_visits.go:*App.applyVisit"},
			"WithParts":     {"app/page_restore_read.go:*App.installRestoredPageRead", "app/pages.go:*App.stashPage"},
			"WithPart":      {"app/comparison_pages.go:comparisonHost.ShowConfigured"},
			"WithInfo":      {"app/comparison_pages.go:comparisonHost.ShowCompared", "app/display_panels.go:*App.panelPlan"},
			"WithHidden":    {"app/body_pages.go:bodyHost.PublishBody", "app/collaboration_commands.go:*App.applyCollaboration", "app/comparison_pages.go:*page.showDetails", "app/file_selection_execution.go:bodyHost.commitFileSelection", "app/history_location_execution.go:*App.publishHistoryLocation", "app/keyboard_pages.go:keyboardHost.Show", "app/display_panels.go:*App.panelPlan", "app/reading_target.go:*App.activateReadingTarget", "app/reading_transition.go:*detailHost.BeginTransition"},
			"WithFocused":   {"app/keyboard_pages.go:keyboardHost.Show", "app/display_panels.go:*App.panelPlan", "app/history_location_execution.go:*App.publishHistoryLocation"},
			"WithCounts":    {"app/detail_read_result.go:*App.installDetailResult"},
			"At":            {"app/detail_component_reading.go:*page.captureInfoComponentPose", "app/detail_component_reading.go:*page.archiveDisplayedInfoPose"},
			"Restored":      {"app/detail_checkpoint.go:installDetailPage"},
			"Positioned":    {"app/detail_checkpoint.go:installInfoReading"},
			"Shown":         {"app/detail_requests.go:rememberDetail"},
			"FocusedLayout": {},
		}, host: true,
	},
	"xggit/internal/feature/detail.Panel": {
		free: []string{"Open", "Commit", "Session", "X", "Y", "Fact", "Summary", "Save"},
		steps: map[string][]string{
			"View":        {"app/message_host.go:*App.projectMessage"},
			"Showing":     {"app/message_commands.go:*App.messageIntent"},
			"WithOpen":    {"app/auxiliary_commands.go:*App.resolvePanelClose"},
			"WithSession": {"app/auxiliary_commands.go:*App.resolvePanelClose"},
			"WithCommit":  {},
			"At":          {"app/message_host.go:*App.captureMessageComponentPose", "app/detail_checkpoint.go:captureMessageWindow"},
			"Restored":    {"app/detail_checkpoint.go:installMessageWindow"},
		}, host: true,
	},
	"xggit/internal/feature/body.State": {
		free: []string{"AcceptsPose", "ArtifactKind", "ArtifactName", "ArtifactSurface", "CanPreview", "CanRevealComment", "CommentReading", "Content", "ContentStatus", "Context", "Describe", "Diagram", "Diagrams", "Diff", "DiffAt", "DiffOptions", "DiffReport", "DiffSize", "EffectiveContext", "Fit", "Full", "HasContent", "HasModule", "Headers", "Image", "InstalledDocument", "Large", "LoadDisabled", "Loaded", "Markdown", "Model", "Module", "Outline", "PlanRead", "Preview", "Raw", "ReaderVisible", "Reading", "ReadingAt", "SameDocument", "Save", "Size", "SourceLine", "Surface", "Text", "TextBlocked", "TextFrame", "ValidModes", "Views", "X", "Y", "Zoom"},
		steps: map[string][]string{
			"SidePreview":       {"app/detail_read_result.go:*App.installDetailResult"},
			"MarkdownSnapshot":  {"app/markdown_host.go:*App.markdownProjection"},
			"CheckMarkdown":     {"app/markdown_host.go:*App.consumeMarkdownReport"},
			"InitialSide":       {"app/file_content.go:*App.installFileContent"},
			"WithArtifactRead":  {"app/filebody_result.go:*App.installFileBodyResult"},
			"WithPose":          {"app/filebody_reading.go:*page.installBodyComponentPose"},
			"WithPageContext":   {"app/diff_options.go:*App.configurePageDiff"},
			"Placement":         {"app/reading_target.go:*App.planReadingPosition"},
			"RestoredContext":   {"app/body_checkpoint.go:*savedPage.readingWithPageContext"},
			"RestorablePreview": {"app/body_checkpoint.go:restoreReadingPreview"},
			"RestoredReading":   {"app/body_checkpoint.go:restoreReadingPreview"},
			"Cleared":           {"app/body_pages.go:*page.clearBodyDocument"},
			"WithArtifact":      {"app/artifact_pages.go:*App.artifactPage", "app/artifact_pages.go:*App.prepareArtifactName"},
			"WithFull":          {"app/cli_ui_show.go:*App.installCLIShow", "app/collaboration_index.go:*App.openCollaborationLocation", "app/working_comment_locations.go:*App.openWorkingCommentLocation"},
			"WithContext":       {"app/comparison_pages.go:comparisonHost.ShowCompared", "app/page_reading_options.go:*App.installEditorOverride"},
			"Shown":             {"app/body_pages.go:*page.copyDisplayedBody"},
			"WithReading":       {"app/file_content.go:*App.installFileContent", "app/filebody_host.go:*App.revealCommentLine", "app/reader_pages.go:*bodyHost.InstallReader", "app/body_pages.go:*page.installReadingPosition"},
			"WithContent":       {"app/file_content.go:*App.installFileContent"},
			"At":                {"app/body_checkpoint.go:installBodyReading"},
			"Scrolled":          {"app/markdown_host.go:*App.consumeMarkdownReport"},
			"Restored":          {"app/body_checkpoint.go:installBodyPage"},
			"WithZoom":          {"app/body_checkpoint.go:installImageScale"},
			"WithOutline":       {}, "WithDiagrams": {}, "WithNotice": {}, "WithPanel": {}, "WithDiagram": {}, "WithHeaders": {},
		}, host: true,
	},
	"xggit/internal/feature/files.FolderPlan": {steps: map[string][]string{
		"Query": {"app/directory_derived_read.go:*App.maintainDirectoryReads"},
	}},
	"xggit/internal/feature/files.FolderQuery": {steps: map[string][]string{
		"Current": {"app/directory_derived_read.go:*App.directoryDerivedCurrent"},
		"Result":  {"app/directory_derived_read.go:*App.installDirectoryDerivedRead"},
	}},
	"xggit/internal/feature/files.State": {
		free: []string{"About", "AcceptsPose", "AllCollapsed", "Collapsed", "Counts", "Directory", "Expanded", "Files", "First", "Folders", "Generation", "HasFolders", "Hidden", "Hint", "InOrder", "Kept", "KeptOpen", "Known", "Left", "Len", "Listed", "Loaded", "OpenCount", "OpenFolders", "OpenRevision", "Opened", "Options", "Partial", "Place", "Reading", "RowMenu", "Rows", "Save", "StatisticsError", "Token", "Tree", "Unread"},
		steps: map[string][]string{
			"LoadedTree":          {"app/detail_read_result.go:*App.installDetailResult"},
			"BeginChanges":        {"app/detail_read_result.go:*App.installDetailResult"},
			"FailedRead":          {"app/detail_read_result.go:*App.installDetailResult"},
			"MergePaths":          {"app/detail_read_result.go:*App.installDetailResult"},
			"NextFolder":          {"app/directory_derived_read.go:*App.maintainDirectoryReads"},
			"SaveForPage":         {"app/files_checkpoint.go:capturePageFiles"},
			"RestoredForPage":     {"app/files_checkpoint.go:installPageFiles"},
			"RebindTree":          {"app/page_restore_read.go:*App.installRestoredPageRead"},
			"WithHidden":          {"app/files_checkpoint.go:installFilesVisibility", "app/display_panels.go:*App.panelPlan", "app/keyboard_pages.go:keyboardHost.Show"},
			"Leaving":             {"app/filetree_reading.go:*page.leaveFilesMode"},
			"Viewed":              {"app/comparison_pages.go:comparisonHost.ShowCompared"},
			"Fresh":               {"app/comparison_pages.go:*page.showDetails"},
			"WithStatisticsError": {"app/detail_read_result.go:*App.beginDetailRead", "app/detail_read_result.go:*App.installDetailResult"},
			"WithPartial":         {"app/detail_read_result.go:*App.installDetailResult"},
			"WithInput":           {"app/files_checkpoint.go:installFileInputs"},
			"Input":               {"app/files_checkpoint.go:captureFileInputs"},
			"Revealing":           {"app/detail_requests.go:setFileIdentity"},
			"WithFiles":           {"app/reading_load.go:*page.installReadingList", "app/page_restore_read.go:*App.restoreDetailPage"},
			"WithDirectory":       {"app/directory_derived_read.go:*App.installDirectoryDerivedRead"},
			"WithSelectedFolders": {"app/file_selection_execution.go:bodyHost.commitFileSelection"},
			"NeedsWholeTree":      {"app/detail_read_result.go:*App.prepareDetailRead"},
			"Canceled":            {"app/task_cancel_commands.go:cancelDirectoryRead"},
			"WithoutKept":         {"app/external_pages.go:*App.readExternalPage"},
			"WithoutDirectory":    {"app/app.go:*page.clearCommitDetailsState", "app/detail_read_result.go:*App.installDetailResult"},
			"Emptied":             {"app/app.go:*page.clearCommitDetailsState", "app/detail_read_result.go:*App.installDetailResult"},
			"WithCount":           {"app/content.go:setLoadedFileStats"},
			"WithCounts":          {"app/detail_read_result.go:*App.installDetailResult"},
			"At":                  {"app/filetree_host.go:*App.consumeFileTreeReport", "app/detail_requests.go:*page.archiveDisplayedFilePose", "app/filetree_reading.go:*page.listedFiles"},
			"MovedTo":             {"app/files_checkpoint.go:installFileTreeReading", "app/detail_read_result.go:*App.installSnapshotDetailResult", "app/detail_read_result.go:*App.installDetailResult", "app/page_list_reading.go:filesTop", "app/body_checkpoint.go:restoreReadingPreview"},
			"WithReading":         {"app/files_host.go:filesHost.SetFolderRead"},
			"WithRead":            {"app/directory_derived_read.go:*App.maintainDirectoryReads"},
			"Stopped":             {"app/detail_read_result.go:*App.prepareDetailRead"},
			"Resumed":             {"app/detail_read_result.go:*App.beginDetailRead"},
			"WithoutRead":         {"app/directory_derived_read.go:*page.endDirectoryRead", "app/app.go:*page.clearCommitDetailsState"},
			"Shown":               {"app/filetree_reading.go:*page.shownFiles"},
			"WithLeft":            {}, "Opening": {}, "Closing": {}, "Expand": {}, "CollapseAll": {}, "ExpandLoaded": {}, "Arranged": {}, "Relisted": {},
		},
		host: true,
	},
	// The application reads the commits that are compared and the list between
	// them, and the history of a page clears what no longer applies.
	compareFeature + ".State": {
		free: []string{"Only", "Compact", "Metadata", "Listed", "Shows", "Visit", "Visiting", "PersistentTarget", "Ends", "Find", "Timeline", "OfDetails", "Inputs", "Save", "Describe"},
		steps: map[string][]string{
			"WithVisit":    {"app/comparison_pages.go:comparisonHost.ShowCommit"},
			"HasDetails":   {"app/page_kinds.go:comparisonHasDetails"},
			"WithoutVisit": {"app/comparison_pages.go:*page.endVisit"},
			"WithOnly":     {"app/history_location_execution.go:*App.publishHistoryLocation", "app/history_read_result.go:*App.installHistoryReading", "app/history_selection_execution.go:*App.applyHistorySelection"},
			"WithEnds":     {"app/comparison_pages.go:*page.installComparisonEnds", "app/comparison_pages.go:comparisonHost.ShowCompared", "app/history_read_result.go:*App.installHistoryReading", "app/history_selection_execution.go:*App.applyHistorySelection"},
			"WithFind":     {"app/list_find.go:*page.historyFindPlan"},
			"WithTimeline": {"app/comparison_pages.go:*App.maintainComparisonHistoryRead"},
			"WithInputs":   {"app/compare_checkpoint.go:installComparisonInputs"},
			"Restored":     {},
		},
		host: true,
	},
	searchFeature + ".Panel": {
		free: []string{"Open", "Filter", "Changes", "Input", "Save"},
		steps: map[string][]string{
			"Showing":  {"app/display_panels.go:*App.panelPlan"},
			"Filtered": {"app/search_input.go:*App.searchInputPlan"},
			"Closed":   {}, "CloseAfterReplay": {"app/panel_coordination.go:*App.closeReplayedSearchRecords"},
			"Restored": {"app/search_checkpoint.go:installSearchRecordInputs"},
		},
	},
	operationsFeature + ".Observation": {steps: map[string][]string{
		"Describe":   {"app/command_record.go:*App.beginCommandRecord"},
		"Settle":     {"app/command_record.go:*App.beginCommandRecord"},
		"Track":      {"app/command_record.go:*App.observeCommandTask"},
		"Repository": {"app/command_record.go:*App.recordCommandRepository"},
		"Finish":     {"app/command_record.go:*App.finishCommandRecord"},
	}},
	operationsFeature + ".Engine": {
		free: []string{"Summary", "Choices", "Token", "Listed", "Retained", "Names", "Save"},
		steps: map[string][]string{
			"Mount":   {"app/operations_host.go:*App.operationsView"},
			"Panel":   {"app/operations_host.go:*App.operationsPanel"},
			"Drawn":   {"app/operations_host.go:*App.operationsView"},
			"Check":   {"app/operations_host.go:*App.consumeOperations"},
			"Install": {"app/operations_host.go:*App.consumeOperations"},
			"Resolve": {"app/operations_host.go:*App.consumeOperations"},
			"Next":    {"app/operations_host.go:*App.consumeOperations"},
			"Undone":  {"app/operations_host.go:*App.consumeOperations"},
			"Refresh": {"app/panel_open_commands.go:*App.applyPanelOpen"},
			"Restore": {"app/operations_checkpoint.go:installOperationsWindow"},
		},
		keeper: "app/operations_pages.go:operationsHost.History",
	},
	operationsFeature + ".State": {
		free:  []string{"Open", "Session", "Query", "Expanded", "Result", "Scope", "WindowFact"},
		steps: map[string][]string{"WithOpen": {"app/operations_pages.go:*App.setOperationsWindow"}},
		host:  true,
	},
	// The records follow what commands do. Only the command that clears the
	// history takes them away.
	"xggit/internal/operation.Store": {
		free:  []string{"Snapshot", "Revision", "Metadata", "Status", "Enabled", "ReceiptSnapshot", "Begin", "Command", "LinkCommand", "Repository", "Capture", "AppendReceipt", "ObservePublication", "Task", "TaskResult", "Finish", "SetEnabled", "Close"},
		steps: map[string][]string{"Clear": {"feature/operations/commands.go:*clearing.Apply"}},
	},
	versionsFeature + ".Engine": {
		free: []string{"Token", "Report", "Scene", "Unavailable", "Save", "Holds"},
		steps: map[string][]string{
			"Window":  {"app/versions_host.go:*App.versionsFrame"},
			"Check":   {"app/versions_host.go:*App.consumeVersions"},
			"Install": {"app/versions_host.go:*App.consumeVersions"},
			"Order":   {"app/versions_host.go:*App.consumeVersions"},
			"Capture": {"app/versions_host.go:*App.releaseVersions"},
			"Restore": {"app/versions_host.go:*App.restoreVersions"},
			"Follow":  {"app/panel_coordination.go:*App.coordinateCommittedPanels"},
			"Leave":   {"app/fixed_file_commands.go:*App.publishFixedFileNavigation"},
		},
		keeper: "app/versions_pages.go:versionsHost.Versions",
	},
	versionsFeature + ".State": {
		free:  []string{"Open", "Loaded", "Epoch", "SeeksQuery", "Lifetime", "FormValues", "Paths"},
		steps: map[string][]string{"WithQueryFocus": {"app/versions_pages.go:*App.deferVersionFocus"}},
		host:  true,
	},
	exportFeature + ".Engine": {
		free:   []string{"Slot"},
		keeper: "app/export_pages.go:exportHost.Exports",
	},
	exportFeature + ".State": {free: []string{"Path"}, steps: map[string][]string{"Seen": {"app/export_pages.go:*App.acknowledgeExport"}}, host: true},
	activityFeature + ".Engine": {
		free: []string{"Summary"},
		steps: map[string][]string{
			"Mount":   {"app/activity_host.go:*App.mountActivity"},
			"Panel":   {"app/activity_host.go:*App.activityFrame"},
			"Resolve": {"app/activity_host.go:*App.consumeActivity"},
		},
		keeper: "app/activity_pages.go:activityHost.Activity",
	},
	activityFeature + ".State": {
		free: []string{"Open", "Session", "PanelSummary", "Save"},
		steps: map[string][]string{
			"WithOpen": {"app/activity_pages.go:*App.setActivityWindow"},
			"Restored": {"app/activity_checkpoint.go:installActivityWindow"},
		},
		host: true,
	},
	// Cleaning and exporting take a cut of the store. The commands that asked
	// for it keep it to themselves.
	"xggit/internal/diagnostic.Store": {
		free: []string{"Config", "Configure", "StartDisk", "Status", "Archive", "Close", "Run", "Repository", "Begin", "Snapshot"},
		steps: map[string][]string{
			"CaptureMaintenance": {"feature/logs/clean.go:prepareClean"},
			"CaptureExport":      {"feature/logs/transfer.go:prepareExport"},
		},
	},
	"xggit/internal/diagnostic.MaintenanceScope": {
		steps: map[string][]string{
			"Metadata":     {"feature/logs/clean.go:prepareClean"},
			"Current":      {"feature/logs/clean.go:*cleaning.valid"},
			"CurrentAfter": {"feature/logs/clean.go:*cleaning.valid"},
			"Prepare":      {"feature/logs/clean.go:*cleaning.Apply"},
		},
		owners: []string{"feature/logs/clean.go:cleaning", "feature/logs/clean.go:*cleaning.Start"},
	},
	"xggit/internal/diagnostic.MaintenanceLease": {
		steps: map[string][]string{
			"Discard": {"feature/logs/clean.go:*handoff.put", "feature/logs/clean.go:*handoff.discard", "feature/logs/clean.go:*cleaning.commit"},
			"Commit":  {"feature/logs/clean.go:*cleaning.commit"},
		},
		owners: []string{"feature/logs/clean.go:handoff", "feature/logs/clean.go:*handoff.put", "feature/logs/clean.go:*handoff.take"},
	},
	"xggit/internal/diagnostic.ExportSnapshot": {
		steps: map[string][]string{
			"Metadata":    {"feature/logs/transfer.go:prepareExport"},
			"WriteBundle": {"feature/logs/transfer.go:prepareExport"},
		},
		owners: []string{},
	},
}

// openings are the commands of a feature that the application begins as part
// of its own.
var openings = map[string][]string{
	"xggit/internal/feature/history.RestoreQueries": {"app/history_checkpoint.go:installRequestedHistory"},
	"xggit/internal/feature/pages.NewState":         {"app/page_state.go:newPageShell"},
	"xggit/internal/feature/pages.PendingSnapshot":  {"app/page_slots.go:*page.restoreSnapshot"},
	"xggit/internal/feature/catalog.BeforeReading":  {"app/read_lifecycle.go:*App.readLifecycleGuard"},
	"xggit/internal/feature/catalog.ReadingGuard":   {"app/read_lifecycle.go:*App.readLifecycleGuard"},

	"xggit/internal/feature/pages.MayPublish":          {"app/read_lifecycle.go:readsPages"},
	"xggit/internal/feature/history.SetReadingTarget":  {"app/read_lifecycle.go:*App.beginReadLifecycle"},
	"xggit/internal/feature/versions.SetReadingTarget": {"app/read_lifecycle.go:*App.beginReadLifecycle"},

	"xggit/internal/feature/operations.BeginObservation":  {"app/command_record.go:*App.beginCommandRecord"},
	"xggit/internal/feature/operations.RetainPublication": {"app/command_record.go:*App.retainCommandPublication"},
	"xggit/internal/feature/operations.PublicationOwner":  {"app/command_record.go:*App.commandPublicationState"},
	"xggit/internal/feature/operations.PublicationPage":   {"app/command_record.go:*App.commandPublicationState"},
	"xggit/internal/feature/operations.MissingSnapshot":   {"app/command_record.go:*App.commandPublicationState"},
	"xggit/internal/feature/operations.ReceiptOwner":      {"app/command_record.go:*App.commandPublicationState"},
	"xggit/internal/cmdexec.Deliver":                      {"app/receipt_persistence.go:*App.captureExecutionReceipts"},
	"xggit/internal/feature/logs.Cancellation":            {"app/task_cancel_commands.go:*App.taskCancelRequest"},
	"xggit/internal/feature/tasks.Cancellation":           {"app/task_cancel_commands.go:*App.applyTaskCancel"},
	"xggit/internal/feature/tasks.CancelGuard":            {"app/task_cancel_commands.go:*App.taskCancelGuard"},
	"xggit/internal/feature/history.MetadataFor":          {"app/history_metadata.go:*App.readHistoryMetadata"},

	"xggit/internal/feature/workspace.Inverse":        {"app/workspace_inverse.go:closedPageInverse.applyInverse"},
	"xggit/internal/feature/workspace.Next":           {"app/workspace_commands.go:*App.beginWorkspace", "app/workspace_commands.go:*App.applyWorkspace"},
	"xggit/internal/feature/workspace.Describe":       {"app/workspace_tab_transition.go:workspaceTabs.value"},
	"xggit/internal/feature/undo.Release":             {"app/undo_receipts.go:*App.consumeUndoReceipt"},
	"xggit/internal/feature/workspace.ForUndo":        {"app/workspace_commands.go:*App.applyWorkspace"},
	"xggit/internal/feature/workspace.Effects":        {"app/workspace_commands.go:*App.applyWorkspace"},
	"xggit/internal/feature/workspace.Reopening":      {"app/workspace_inverse.go:closedPageInverse.prepareInverse"},
	"xggit/internal/feature/workspace.PageRepository": {"app/workspace_inverse.go:closedPageInverse.prepareInverse"},

	"xggit/internal/feature/workspace.Unavailable":  {"app/unavailable.go:*App.addUnavailable"},
	"xggit/internal/feature/workspace.Placeholder":  {"app/unavailable.go:*App.addUnavailable"},
	"xggit/internal/feature/workspace.Recover":      {"app/workspace_state.go:*App.loadWorkspace"},
	"xggit/internal/feature/workspace.SaveNow":      {"app/workspace_state.go:*App.checkpoint"},
	"xggit/internal/sessionstate.BackupLegacy":      {"app/workspace_state.go:*App.backupWorkspaceSchema"},
	"xggit/internal/sessionstate.Window":            {"app/app.go:Run"},
	"xggit/internal/preferencefile.Read":            {"app/app.go:*App.load"},
	"xggit/internal/preferencefile.Write":           {"app/workspace_state.go:*App.writePreferenceData"},
	"xggit/internal/preferences.ConnectionSwitches": {"feature/settings/fields.go:definitions", "feature/settings/view.go:*list.general"},
	"xggit/internal/feature/undo.Ready":             {"app/undo.go:*App.undoReady"},
	"xggit/internal/feature/undo.Origin":            {"app/undo_receipts.go:*App.consumeUndoReceipt"},
	"xggit/internal/feature/undo.LoadEntries":       {"app/workspace_undo_codec.go:loadUndo"},
	"xggit/internal/feature/undo.EncodeStack":       {"app/undo_checkpoint.go:encodeSessionUndo"},
	"xggit/internal/feature/undo.DecodeStack":       {"app/undo_checkpoint.go:decodeSessionUndo"},

	"xggit/internal/feature/workspace.NewInputs":      {"app/workspace_state.go:*App.loadWorkspace"},
	"xggit/internal/feature/workspace.RestoreInputs":  {"app/workspace_recovery.go:*workspaceRuntime.installFocusRecord"},
	"xggit/internal/feature/workspace.Renamed":        {"app/workspace_recovery.go:*workspaceRuntime.renameInputKeys"},
	"xggit/internal/feature/workspace.RenameRecord":   {"app/catalog_source_execution.go:*App.prepareCatalogSourcePanel"},
	"xggit/internal/feature/sidebar.StartMembership":  {"app/sidebar_reference_read.go:*App.maintainSidebarReferenceReads"},
	"xggit/internal/feature/sidebar.ReferenceOrder":   {"feature/sidebar/references.go:*ReferenceCache.Order"},
	"xggit/internal/feature/navigator.ReleaseWindows": {"app/navigation.go:releaseSupersededWindows"},
	"xggit/internal/feature/navigator.ShareWindow":    {"app/navigation.go:shareWindow"},
	"xggit/internal/feature/navigator.CaptureTrail":   {"app/navigator_checkpoint.go:captureTrail"},
	"xggit/internal/feature/navigator.Leaving":        {"app/navigation_receipts.go:*App.projectTrail", "app/page_visits.go:*App.applyVisit"},
	"xggit/internal/feature/navigator.PushReading":    {"app/navigation.go:pushVisit"},
	"xggit/internal/feature/navigator.RebindTrail":    {"app/navigator_checkpoint.go:restoreTrail"},
	"xggit/internal/feature/navigator.NewBuilder":     {"app/navigator_sources.go:*App.collectNavigatorSources"},
	"xggit/internal/feature/discussion.Todo":          {"app/app.go:newPage"},
	"xggit/internal/feature/discussion.Resolve":       {"feature/discussion/commands.go:prepare", "feature/discussion/prepare.go:Resolve", "feature/discussion/view.go:*Change.prepareView"},
	"xggit/internal/feature/discussion.Current":       {"app/collaboration_projection.go:*App.collaborationViewState"},
	"xggit/internal/cmdexec.CaptureSource":            {"app/command_sequence_execution.go:*App.startSequencePlan"},
	"xggit/internal/cmdexec.StartPrepared":            {"app/command_domain_route.go:prepareFeatureIntent"},
	"xggit/internal/cmdexec.CompleteAction":           {"app/ui_command_execution.go:*App.executeUICommand"},
	"xggit/internal/cmdexec.ReuseRead":                {"app/history_selection_execution.go:*App.applyHistorySelection"},
	"xggit/internal/cmdexec.AdmitAction":              {"app/ui_command_execution.go:*App.executeUICommand"},
	"xggit/internal/cmdexec.AppliedAction":            {"app/ui_command_execution.go:*App.executeUICommand"},
	"xggit/internal/cmdexec.RunRead":                  {"app/app.go:*App.runTask"},
	"xggit/internal/cmdexec.ApplyTaskResult":          {"app/task_completion.go:*App.completeTask"},
	"xggit/internal/cmdexec.TaskPolicyRejection":      {"app/app.go:*App.runTask", "app/task_completion.go:*App.completeTask"},
	"xggit/internal/cmdexec.AppliedTaskResult":        {"app/task_completion.go:*App.completeTask"},
	"xggit/internal/cmdexec.FailWork":                 {"app/feature_work.go:commandAnswer.FailWork"},
	"xggit/internal/cmdexec.ValidateTask":             {"app/ui_command_execution.go:*App.taskOwnerAllowed"},
	"xggit/internal/cmdexec.ContentFailure":           {"app/ui_command_execution.go:*App.commandContentFailure"},
	"xggit/internal/cmdexec.StartKernel":              {"app/history_location_execution.go:*App.newHistoryLocationExecution", "cmdexec/invocation.go:StartPrepared", "app/clipboard_commands.go:*App.newClipboardExecution", "app/command_sequence_execution.go:*App.newSequenceFrame", "app/ui_command_execution.go:*App.ExecuteUICommand"},
	"xggit/internal/feature/history.ReadRelated":      {"app/related_references.go:*App.openRelatedReferences"},
	"xggit/internal/feature/history.Track":            {"app/history_scan.go:*page.ensureLocateScan"},
	"xggit/internal/feature/history.Canceled":         {"app/history_locate.go:*page.historyLocateAction"},
	"xggit/internal/feature/history.ReadPreview":      {"app/history_scan.go:*App.readFindPreview"},
	"xggit/internal/feature/history.PrepareFind":      {"app/list_find.go:*page.historyFindPlan"},
	logsFeature + ".OpenLinked":                       {"app/operations_pages.go:operationsHost.Diagnostics"},
	logsFeature + ".CloseConsole":                     {"app/auxiliary_commands.go:*App.resolvePanelClose"},

	catalogFeature + ".Close":                {"app/auxiliary_commands.go:*App.resolvePanelClose", "app/panel_open_commands.go:*App.finishPanelOpen", "feature/catalog/window.go:prepareOpen", "feature/catalog/window.go:CloseAfterActivation"},
	catalogFeature + ".CloseAfterActivation": {"app/auxiliary_commands.go:*App.resolvePanelClose"},
	catalogFeature + ".Fill":                 {"app/catalog_folders.go:catalogFolders.Fill", "feature/catalog/edit.go:prepareDraft"},

	connectionsFeature + ".ApplySettings": {"feature/connections/git.go:prepareSettings"},
	connectionsFeature + ".Remember":      {"app/connections_pages.go:*App.rememberSSHServer"},
}

// settingsWriters save settings for a feature, which installs them together with
// its own effects.
var settingsWriters = []string{
	"app/settings_apply.go:connectionSettings.write",
	"app/browse_pages.go:browseSettings.SaveVisits",
	"app/settings_pages.go:settingsStore.Save",
	"app/theme_pages.go:themeSettings.Save",
	"app/keyboard_pages.go:keyboardHost.Show",
	"app/favorites_host.go:favoritesHost.Save",
	"app/search_records_host.go:searchRecordsHost.Save",
}

// checkSettingsWriter refuses a writer that installs before the file is written
// or without being asked to by what it returns.
func checkSettingsWriter(r *Report, pkg *appsource.Package, owner string, fn *ast.FuncDecl) {
	if !slices.Contains(settingsWriters, owner) {
		return
	}
	saved := token.NoPos
	ast.PreorderStack(fn.Body, nil, func(n ast.Node, stack []ast.Node) bool {
		inside := slices.ContainsFunc(stack, func(n ast.Node) bool { _, ok := n.(*ast.FuncLit); return ok })
		switch v := n.(type) {
		case *ast.CallExpr:
			if sel, ok := ast.Unparen(v.Fun).(*ast.SelectorExpr); ok {
				if (sel.Sel.Name == "persistPrefs" || sel.Sel.Name == "saveFavorites") && !inside {
					saved = v.Pos()
				}
				if _, installs := preferenceInstallations[sel.Sel.Name]; installs && (!inside || !saved.IsValid()) {
					r.Violations = append(r.Violations, "settings installed before their feature asks for it: "+owner)
				}
			}
		case *ast.AssignStmt:
			for _, lhs := range v.Lhs {
				if holdsSettings(pkg.Info, lhs) && (!inside || !saved.IsValid()) {
					r.Violations = append(r.Violations, "settings installed before their feature asks for it: "+owner)
				}
			}
		}
		return true
	})
	if !saved.IsValid() {
		r.Violations = append(r.Violations, "settings installed without being written: "+owner)
	}
}

// savesSettings reports a method that saves settings when a feature asks its
// host to.
func savesSettings(receiver types.Type, method string) bool {
	name := typeName(receiver)
	if types.IsInterface(receiver) {
		return strings.HasPrefix(name, "xggit/internal/feature/") && strings.HasPrefix(method, "Save")
	}
	return slices.ContainsFunc(settingsWriters, func(writer string) bool {
		_, writer, _ = strings.Cut(writer, ":")
		return "xggit/internal/app."+writer == name+"."+method && strings.HasPrefix(method, "Save")
	})
}

// holdsSettings reports the settings of the application, or a part of them.
func holdsSettings(info *types.Info, expr ast.Expr) bool {
	for {
		sel, ok := ast.Unparen(expr).(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if sel.Sel.Name == "prefs" && typeName(info.TypeOf(sel.X)) == "xggit/internal/app.App" {
			return true
		}
		expr = sel.X
	}
}

// succeeds reports whether a state is made from the state of the same feature
// by the methods that change it.
func succeeds(info *types.Info, value ast.Expr, state types.Type) bool {
	made := false
	for {
		call, ok := ast.Unparen(value).(*ast.CallExpr)
		if !ok {
			sel, ok := ast.Unparen(value).(*ast.SelectorExpr)
			return made && ok && sel.Sel.Name == "State" && types.Identical(info.TypeOf(sel), state)
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || info.Selections[sel] == nil || !types.Identical(info.TypeOf(sel.X), state) {
			return false
		}
		made, value = true, sel.X
	}
}

// Worker state can advance only in its page's command or delivery path.
// Check the destination type as well as calls, including a write through
// an alias that never calls a transition method.
var pageRuntimeWriters = map[string][]string{
	"xggit/internal/feature/pages.ResultCache":    {},
	"xggit/internal/feature/history.FindVersions": {},
	"xggit/internal/feature/history.NextRead":     {},
	// Only their checked methods can modify frame caches or confirmations.
	// A whole-value assignment could restore a stale page generation.
	"xggit/internal/feature/history.RowProjection":    {},
	"xggit/internal/feature/history.RowCache":         {},
	"xggit/internal/feature/history.MatchCache":       {},
	"xggit/internal/feature/history.Acknowledgements": {},
	"xggit/internal/feature/history.Suspension":       {"app/history_background.go:*page.backgroundPlan"},
	"xggit/internal/feature/history.Enrichment":       {"app/history_background.go:*page.backgroundPlan", "app/history_background.go:*App.advanceHistoryWorkers"},
	"xggit/internal/feature/history.Tracker":          {"app/history_locate.go:*page.historyLocateAction", "app/history_locate.go:*page.applyLocateMove", "app/history_scan.go:*page.ensureLocateScan", "app/history_scan.go:*page.dropLocateMove", "app/history_scan.go:*App.advanceHistoryScan", "app/history_scan.go:*App.readFindPreview", "app/history_scan.go:*App.readFindTarget"},
}

// These are the only sites that install page, unsaved-draft and management
// values. A pointer alias must not let a component replace the whole value.
var discussionWriters = map[string][]string{
	"xggit/internal/feature/discussion.State": {
		"app/page_collaboration_state.go:*page.installDiscussionState", "app/collaboration_commands.go:*App.applyCollaboration",
		"app/page_collaboration_state.go:*page.installCollaborationView", "app/page_collaboration_state.go:*page.finishEditor", "app/page_collaboration_state.go:*page.installTodoTarget", "app/page_collaboration_state.go:*page.restoreCollaborationView"},
	"xggit/internal/feature/discussion.Local":      {"app/collaboration_commands.go:*App.applyCollaboration", "app/collaboration_management.go:*App.applyPagelessCollaboration"},
	"xggit/internal/feature/discussion.Management": {"app/management_collaboration.go:*App.beginManagementDraftRestore", "app/management_collaboration.go:*App.settleManagementDraftRestore", "app/collaboration_management.go:*App.applyPagelessCollaboration", "app/management_collaboration.go:*App.clearDraftRestore"},
}

// A model can be replaced only where its owner accepts a value. Address
// capture is narrower: only a running report or step follows live changes.
var navigationWriters = map[string][]string{
	"xggit/internal/feature/navigator.Receipts": {},
	"xggit/internal/feature/undo.Queue":         {"app/undo_receipts.go:stageUndo", "app/undo_receipts.go:*App.consumeUndoReceipt", "app/undo_commands.go:*App.prepareUndoMove"},
	checkpointPackage + ".InputState":           {"app/workspace_recovery.go:*workspaceRuntime.acceptInputReport", "app/workspace_recovery.go:*workspaceRuntime.acceptFocus", "app/workspace_recovery.go:*workspaceRuntime.discardPendingPose", "app/workspace_recovery.go:*workspaceRuntime.restoreDefinitionFocus", "app/workspace_recovery.go:*workspaceRuntime.installFocusRecord", "app/workspace_recovery.go:*workspaceRuntime.renameInputKeys", "app/workspace_state.go:*App.loadWorkspace"},
	"xggit/internal/feature/history.Queries":    {"app/query_failure.go:beginQuery", "app/query_failure.go:settleQuery", "app/query_failure.go:*page.installQueries"},
	checkpointPackage + ".State":                {"app/workspace_startup.go:*App.queueWorkspaceStartup", "app/workspace_startup.go:*App.finishStartupPaths", "app/workspace_startup.go:*App.upsertCatalogRestore", "app/session.go:*App.nextOpen", "app/workspace_startup.go:*App.steerStartup"},
	checkpointPackage + ".Offline":              {"app/unavailable.go:*App.addUnavailable", "app/read_lifecycle.go:*App.beginReadLifecycle", "app/catalog_activation_commands.go:*App.prepareCatalogActivation"},
	checkpointPackage + ".Deferred":             {"app/workspace_recovery.go:*workspaceRuntime.awaitNavigator", "app/workspace_recovery.go:*workspaceRuntime.takeNavigator", "app/workspace_recovery.go:*workspaceRuntime.awaitPicker", "app/workspace_recovery.go:*workspaceRuntime.takePicker", "app/workspace_recovery.go:*workspaceRuntime.replacedPicker"},
	"xggit/internal/feature/sidebar.RefOrder":   {"app/sidebar_order.go:*App.sortedRefs"},
	"xggit/internal/feature/navigator.Model":    {"app/navigation_host.go:*App.prepareNavigatorPresentation", "app/navigation_host.go:*App.consumeNavigatorReport", "app/navigation_input_commands.go:navigatorHost.Panel", "app/navigator_actions.go:*App.executeNavigator", "app/navigator_checkpoint.go:*App.restoreNavigatorContext", "app/navigator_checkpoint.go:installNavigatorWindow", "app/navigator_actions.go:*App.invalidateNavigator", "app/navigator_actions.go:*App.closeNavigatorPanel"},
	"xggit/internal/feature/navigator.Trail":    {"app/navigation_receipts.go:*App.projectTrail", "app/navigation_receipts.go:*App.updateNavigationReading", "app/navigation_receipts.go:*App.reconcileNavigationPage", "app/page_visits.go:*App.applyVisit", "app/navigator_checkpoint.go:restoreTrail", "app/page_visits.go:*session.removeVisitedPage", "app/page_visits.go:*session.inheritVisits"},
	"xggit/internal/feature/navigator.Recents":  {"app/application_preferences.go:*App.installNavigatorVisit"},
	"xggit/internal/feature/navigator.Pending":  {"app/navigator_actions.go:*App.navigatorArrived", "app/navigator_actions.go:*App.cancelPendingNavigation"},
	"xggit/internal/feature/sidebar.State":      {"app/page_sidebar_state.go:*page.initialSidebar", "app/page_sidebar_state.go:restorePageSidebar", "app/sidebar_checkpoint.go:installMainSidebar", "app/sidebar_checkpoint.go:installSidebarControls", "app/sidebar_commands.go:*App.applySidebarInteraction", "app/sidebar_commands.go:*App.resolveSidebarInteraction", "app/sidebar_commands.go:*App.sidebarContainerRows", "app/sidebar_host.go:sidebarHost.Install", "app/sidebar_order.go:*App.buildSidebarRows", "app/sidebar_location.go:*page.installSidebarSelection", "app/page_sidebar_state.go:*page.useSelectedReferences", "app/page_sidebar_state.go:*page.installFavoriteOrder"},
	"xggit/internal/feature/sidebar.Reading":    {"app/sidebar_list.go:*App.prepareSidebarPresentation", "app/page_sidebar_state.go:restorePageSidebar", "app/sidebar_checkpoint.go:installMainSidebar", "app/sidebar_commands.go:*App.applySidebarInteraction", "app/sidebar_list.go:*App.captureSidebarComponentReading", "app/sidebar_list.go:*App.consumeSidebarReport", "app/sidebar_location.go:*page.installSidebarSelection"},
	"xggit/internal/feature/sidebar.Membership": {"app/page_sidebar_state.go:*page.invalidateMembership", "app/sidebar_reference_read.go:*App.installSidebarReferenceRead", "app/sidebar_reference_read.go:*App.maintainSidebarReferenceReads"},
}
var navigationAddresses = map[string][]string{
	"xggit/internal/feature/navigator.Model": {"app/navigation_host.go:*App.consumeNavigatorReport"},
	"xggit/internal/feature/navigator.Trail": {"app/page_visits.go:*App.stepVisit"},
}

// checkFeatureControllers judges by type, so that another name for the
// application or for a controller does not get around it.
func checkFeatureControllers(r *Report, packages []*appsource.Package) {
	for _, pkg := range packages {
		limited := func(t types.Type) (controllerRule, bool) {
			name := typeName(t)
			rule, ok := controllerRules[name]
			declaring := strings.HasPrefix(name, pkg.Path+".")
			return rule, ok && (!declaring || rule.port) && !(rule.host && pkg.Path != "xggit/internal/app")
		}
		passed := passedTypes(pkg.Host)
		for _, file := range pkg.Files {
			rel := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok {
					checkSettingsWriter(r, pkg, strings.TrimPrefix(rel, "internal/")+":"+FunctionName(pkg.FileSet, fn), fn)
				}
				ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
					owner := strings.TrimPrefix(rel, "internal/") + ":" + declaredOwner(pkg, append(stack, n))
					issue := func(what string) {
						r.Violations = append(r.Violations, "feature controller "+what+": "+owner)
					}
					if !strings.HasPrefix(owner, "cmdexec/slot.go:*Slot.") || owner == "cmdexec/slot.go:*Slot.Root" || owner == "cmdexec/slot.go:*Slot.Info" || owner == "cmdexec/slot.go:*Slot.LoadStatus" {
						checkSlotControl(pkg.Info, owner, n, stack, issue)
					}
					// A pointer identifies a published snapshot. Assigning to a
					// different local pointer is fine; overwriting the object is
					// not, even if it has been passed through a local alias.
					replace := func(expr ast.Expr) {
						if expr == nil {
							return
						}
						if pkg.Path == "xggit/internal/app" {
							switch ast.Unparen(expr).(type) {
							case *ast.SelectorExpr, *ast.StarExpr:
								if writers, ok := commandWindowWriters[typeName(pkg.Info.TypeOf(expr))]; ok && !slices.Contains(writers, owner) {
									issue("replaces command window or sequence state")
								}
								if writers, ok := cliWriters[typeName(pkg.Info.TypeOf(expr))]; ok && !slices.Contains(writers, owner) {
									issue("replaces CLI state or revision")
								}
								// An installed page's feature state is immutable, even through
								// promotion, a local alias, or a dereferenced destination.
								switch typeName(pkg.Info.TypeOf(expr)) {
								case "xggit/internal/feature/pages.State":
									issue("replaces the embedded page state")
								case appsource.Path + ".pageState":
									if owner != "app/page_state.go:*page.installPageState" && owner != "app/page_state.go:*page.bindPageRepository" {
										issue("replaces the page binding")
									}
								}
								if typeName(pkg.Info.TypeOf(expr)) == undoStateType && !slices.Contains(undoWriters, owner) {
									issue("replaces undo state")
								}
								if writers := navigationWriters[typeName(pkg.Info.TypeOf(expr))]; writers != nil && !slices.Contains(writers, owner) {
									issue("replaces navigation state")
								}
								if typeName(pkg.Info.TypeOf(expr)) == catalogFeature+".Readings" {
									issue("replaces catalog readings")
								}
								if writers := discussionWriters[typeName(pkg.Info.TypeOf(expr))]; writers != nil && !slices.Contains(writers, owner) {
									issue("replaces discussion state")
								}
								if writers := pageRuntimeWriters[typeName(pkg.Info.TypeOf(expr))]; writers != nil && !slices.Contains(writers, owner) {
									issue("replaces page runtime state")
								}
							}
						}
						if _, ok := ast.Unparen(expr).(*ast.StarExpr); !ok {
							return
						}
						name := typeName(pkg.Info.TypeOf(expr))
						if strings.HasPrefix(name, pkg.Path+".") {
							return
						}
						switch name {
						case featurePackage + "/sequence.Driver", cliPackage + ".ShowTicket", cliPackage + ".Admission", cliPackage + ".SearchReceipt", "xggit/internal/feature/files.Directory", "xggit/internal/feature/files.Tree", "xggit/internal/filereading.Model", "xggit/internal/filecontent.DiffHeaders", "xggit/internal/feature/body.Outline", "xggit/internal/feature/history.Matches", "xggit/internal/feature/discussion.Change", "xggit/internal/feature/discussion.Projection", "xggit/internal/feature/navigator.CommitSource", "xggit/internal/feature/sidebar.RefOrder":
							issue("replaces published content through a pointer")
						}
					}
					// state reports the state that a controller keeps.
					state := func(expr ast.Expr) bool {
						sel, ok := ast.Unparen(expr).(*ast.SelectorExpr)
						if !ok || sel.Sel.Name != "State" {
							return false
						}
						rule, ok := limited(pkg.Info.TypeOf(sel.X))
						return ok && rule.keeper != ""
					}
					switch v := n.(type) {
					case *ast.AssignStmt:
						for i, lhs := range v.Lhs {
							replace(lhs)
							if state(lhs) && (len(v.Rhs) != len(v.Lhs) || !succeeds(pkg.Info, v.Rhs[i], pkg.Info.TypeOf(lhs))) {
								issue("given a state that does not follow from its own")
							}
						}
					case *ast.RangeStmt:
						replace(v.Key)
						replace(v.Value)
						if v.Key != nil && state(v.Key) || v.Value != nil && state(v.Value) {
							issue("given a state that does not follow from its own")
						}
					case *ast.UnaryExpr:
						if v.Op == token.AND && pkg.Path == "xggit/internal/app" {
							name := typeName(pkg.Info.TypeOf(v.X))
							if name == "xggit/internal/feature/pages.State" || name == appsource.Path+".pageState" {
								issue("shares page state or binding")
							}
							if _, ok := commandWindowWriters[name]; ok && !slices.Contains(commandWindowAddresses[name], owner) {
								issue("shares command window or sequence state")
							}
							if name == cliPackage+".ReferenceBook" && owner != "app/cli_source.go:cliService.queryCLISource" {
								issue("shares CLI reference book")
							}
							if name == cliPackage+".Admission" && owner != "app/cli_marks.go:*App.submitCLIMark" {
								issue("shares CLI mark admission")
							}
							if name == cliPackage+".ShowTicket" || name == cliPackage+".SearchReceipt" || name == appsource.Path+".cliUIRuntime" || name == cliPackage+".Interaction" || name == cliPackage+".State" || name == cliPackage+".Revision" || name == cliPackage+".ShowLog" || name == cliPackage+".ObjectLog" {
								issue("shares CLI state or revision")
							}
							if name == undoStateType {
								issue("shares undo state")
							}
							if navigationWriters[name] != nil && !slices.Contains(navigationAddresses[name], owner) {
								issue("shares navigation state")
							}
						}
						if v.Op == token.AND && pkg.Path == "xggit/internal/app" && discussionWriters[typeName(pkg.Info.TypeOf(v.X))] != nil {
							issue("shares discussion state")
						}
						if v.Op == token.AND && pkg.Path == "xggit/internal/app" && pageRuntimeWriters[typeName(pkg.Info.TypeOf(v.X))] != nil {
							issue("shares page runtime state")
						}
						if v.Op == token.AND && state(v.X) {
							issue("state shared")
						}
					}
					expr, ok := n.(ast.Expr)
					if !ok {
						return true
					}
					if sel, ok := expr.(*ast.SelectorExpr); ok {
						if s := pkg.Info.Selections[sel]; s != nil && s.Kind() != types.FieldVal {
							receiver := s.Obj().(*types.Func).Signature().Recv().Type()
							if pkg.Path == appsource.Path {
								checkHostInstallation(pkg, owner, sel, s, stack, issue)
							}
							rule, ok := limited(receiver)
							if ok && !slices.Contains(rule.free, sel.Sel.Name) && !slices.Contains(rule.steps[sel.Sel.Name], owner) {
								issue("driven outside its lifecycle by " + sel.Sel.Name)
							}
							if pkg.Path == "xggit/internal/app" && savesSettings(receiver, sel.Sel.Name) {
								issue("replaced by its application in saving settings by " + sel.Sel.Name)
							}
							if shape, ok := receiver.Underlying().(*types.Interface); ok && slices.ContainsFunc(passed, func(t types.Type) bool {
								rule, ok := limited(t)
								return ok && !slices.Contains(rule.free, sel.Sel.Name) && types.Implements(t, shape)
							}) {
								issue("driven through an interface by " + sel.Sel.Name)
							}
						}
					}
					if id, ok := expr.(*ast.Ident); ok {
						if pkg.Path == appsource.Path {
							checkCLIIdentifier(pkg, owner, id, stack, issue)
						}
						switch o := pkg.Info.Uses[id].(type) {
						case *types.TypeName:
							if rule, ok := limited(o.Type()); ok && rule.owners != nil && !slices.Contains(rule.owners, owner) {
								issue("held by another as " + o.Name())
							}
						case *types.Func:
							if o.Pkg() != nil && o.Signature().Recv() == nil {
								if owners, ok := openings[o.Pkg().Path()+"."+o.Name()]; ok && !slices.Contains(owners, owner) {
									issue("opened outside its command by " + o.Name())
								}
							}
						}
					}
					rule, ok := limited(pkg.Info.TypeOf(expr))
					if ok && rule.keeper != "" && pkg.Info.Types[expr].IsValue() && rule.keeper != owner && !usedInPlace(pkg.Info, expr, stack) {
						issue("copied, replaced or shared")
					}
					return true
				})
			}
		}
	}
}

// passedTypes are the types of the rules that may be passed on, and so could be
// used through an interface. They are pointers, which have every method.
func passedTypes(pkg *types.Package) []types.Type {
	var found []types.Type
	seen := map[*types.Package]bool{}
	var visit func(*types.Package)
	visit = func(p *types.Package) {
		if seen[p] {
			return
		}
		seen[p] = true
		for name, rule := range controllerRules {
			if typ, ok := strings.CutPrefix(name, p.Path()+"."); ok && rule.keeper == "" && p.Scope().Lookup(typ) != nil {
				found = append(found, types.NewPointer(p.Scope().Lookup(typ).Type()))
			}
		}
		for _, dep := range p.Imports() {
			visit(dep)
		}
	}
	visit(pkg)
	return found
}

// declaredOwner names the function or type that the last node belongs to.
func declaredOwner(pkg *appsource.Package, stack []ast.Node) string {
	for _, n := range stack {
		switch v := n.(type) {
		case *ast.FuncDecl:
			return FunctionName(pkg.FileSet, v)
		case *ast.TypeSpec:
			return v.Name.Name
		}
	}
	return ""
}

// typeName names the type of a value or of what it points to.
func typeName(t types.Type) string {
	if t == nil {
		return ""
	}
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return ""
	}
	return named.Obj().Pkg().Path() + "." + named.Obj().Name()
}

// usedInPlace reports a value whose field is read or whose method is called.
func usedInPlace(info *types.Info, expr ast.Expr, stack []ast.Node) bool {
	sel, ok := stack[len(stack)-1].(*ast.SelectorExpr)
	if !ok {
		_, ok = stack[len(stack)-1].(*ast.ParenExpr)
		return ok
	}
	if s := info.Selections[sel]; s == nil || s.Kind() == types.FieldVal {
		return s != nil
	}
	call, ok := stack[len(stack)-2].(*ast.CallExpr)
	return ok && call.Fun == ast.Expr(sel)
}

// A whole host-runtime assignment also replaces its private feature value.
// Direct state pointers are never needed. Views may retain a native mount
// only at the enumerated synchronous lifecycle sites.
var commandWindowWriters = map[string][]string{
	"xggit/internal/cmdexec.Executions":    {},
	"xggit/internal/app.uiCommandRuntime":  {},
	featurePackage + "/panels.Management":  {"app/panel_open_commands.go:*App.applyPanelOpen", "app/management_host.go:*App.showCatalogSection", "app/management_host.go:*App.managementView", "app/management_host.go:*App.managementRestoreFailed"},
	featurePackage + "/panels.State":       {"app/shell_notices.go:*App.observeShellNotices", "app/shell_notices.go:*App.setWorkspaceError", "app/shell_notices.go:*App.feedback", "app/shell_notices.go:*App.exported", "app/shell_notices.go:*App.readNotice", "app/shell_notices.go:*App.dismissNotice", "app/notification_checkpoint.go:installNotificationHistory", "app/shell_notices.go:panelsHost.Mark"},
	featurePackage + "/palette.State":      {"app/palette_host.go:*App.dismissCommandWindow", "app/command_component_reading.go:*App.captureCommandLayout", "app/command_component_reading.go:*App.installCommandComponentReading", "app/command_host.go:*App.consumeCommandReport", "app/command_output.go:*App.setCommandPanelResult", "app/palette_host.go:*App.paletteIntent", "app/palette_host.go:*App.yieldCommandWindow", "app/palette_host.go:*App.showCommandPanel", "app/command_component_reading.go:*App.installCommandReading", "app/ui_command_panel.go:*App.bindPanelPage", "app/ui_command_panel.go:*App.selectPanelCommand", "app/ui_command_persistence.go:*App.restoreCommandPanel"},
	featurePackage + "/palette.Book":       {"app/command_component_reading.go:*App.installCommandComponentReading", "app/command_definition_drafts.go:*App.loadCommandDefinitions", "app/command_definition_drafts.go:*definitionRuntime.restoreDrafts", "app/command_host.go:*App.acceptCommandSource", "app/palette_host.go:*App.paletteIntent", "app/command_component_reading.go:*App.installCommandReading"},
	featurePackage + "/palette.Library":    {"app/palette_host.go:*App.dismissCommandWindow", "app/command_component_reading.go:*App.captureCommandLayout", "app/command_host.go:*App.consumeCommandReport", "app/palette_checkpoint.go:installLibraryWindow", "app/palette_host.go:*App.paletteIntent", "app/palette_host.go:*App.yieldCommandWindow"},
	featurePackage + "/sequence.Driver":    {},
	appsource.Path + ".commandSequenceRun": {},
	featurePackage + "/sequence.State":     {"app/command_sequence_execution.go:*App.finishSequenceRun"},

	appsource.Path + ".uiCommandPanel":    {},
	appsource.Path + ".definitionRuntime": {},
	appsource.Path + ".sequenceRuntime":   {"app/command_sequence_model.go:*App.restoreSequences"},
}
var commandWindowAddresses = map[string][]string{
	appsource.Path + ".uiCommandPanel": {
		"app/ui_command_persistence.go:*App.restoreCommandPanel", "app/command_projection.go:*App.commandPanelObservation", "app/command_projection.go:*App.projectCommandPanel", "app/ui_command_panel.go:*App.selectPanelCommand", "app/command_output.go:*App.setCommandPanelResult", "app/command_output.go:*App.commandOutputToken", "app/command_component_reading.go:*App.captureCommandLayout", "app/command_result_observation.go:*App.maintainCommandPanelResult", "app/command_result_observation.go:*App.publishCommandPanelObservation",
	},
	appsource.Path + ".definitionRuntime": {
		"app/command_definition_drafts.go:*App.loadCommandDefinitions", "app/command_text.go:*App.definitionText", "app/command_projection.go:*App.projectCommandLibrary",
	},
	appsource.Path + ".commandSequenceRun": {"app/command_sequence_execution.go:*App.startSequencePlan"},
	appsource.Path + ".sequenceRuntime":    {"app/command_sequence_model.go:*App.sequenceState"},
}
