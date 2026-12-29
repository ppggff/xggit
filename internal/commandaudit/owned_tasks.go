package commandaudit

// Private host methods make cross-feature cancellation and registration
// explicit. Callers may identify a job, or ask for one particular operation.
// Retaining a method value would detach the operation from its authority.
type hostAction struct {
	receiver string
	callers  []string
}

var taskAccess = map[string]hostAction{
	"scanCommandJobs":     {receiver: "App", callers: []string{"app/task_cancel_commands.go:*App.commandJobRefs", "app/task_cancel_commands.go:*App.commandJobFor", "app/task_cancel_commands.go:*App.namedTask", "app/task_cancel_commands.go:*App.taskRuns"}},
	"commandJobFor":       {receiver: "App", callers: []string{"app/task_cancel_commands.go:*App.jobCancelRequest", "app/task_cancel_commands.go:*App.taskCancelGuard", "app/read_lifecycle.go:*App.readLifecycleGuard"}},
	"supersedeNavigation": {receiver: "App", callers: []string{"app/history_read_commands.go:*App.applyMainHistory", "app/navigator_recent_typed.go:*App.rebuildRecentTypedPage"}},
	"avatarReadSlot":      {receiver: "page", callers: []string{"app/task_cancel_commands.go:*page.jobRefs"}},
	"chooserSlot": {receiver: "App", callers: []string{
		"app/browse_pages.go:browseHost.Slot",
		"app/task_cancel_commands.go:*App.scanCommandJobs",
		"app/theme_host.go:*App.cancelThemeFile",
		"app/theme_host.go:*App.themeFrame",
		"app/theme_pages.go:themeFiles.Slot",
	}},
	"detailReadSlot": {receiver: "page", callers: []string{
		"app/catalog_reload_commands.go:*App.installCatalogReload",
		"app/catalog_reload_commands.go:catalogReloadTaskTarget",
		"app/catalog_source_execution.go:*App.installCatalogSource",
		"app/history_requests.go:*App.cancelLocationExecution",
		"app/history_selection.go:*App.bindSelection",
		"app/reading_reuse.go:readingJob",
		"app/task_cancel_commands.go:*page.jobRefs",
	}},
	"fileReadSlot": {receiver: "page", callers: []string{
		"app/catalog_reload_commands.go:*App.installCatalogReload",
		"app/catalog_reload_commands.go:catalogReloadTaskTarget",
		"app/catalog_source_execution.go:*App.installCatalogSource",
		"app/detail_read_result.go:*App.readFileSide",
		"app/history_requests.go:*App.cancelLocationExecution",
		"app/history_selection.go:*App.bindSelection",
		"app/reading_reuse.go:readingJob",
		"app/result_navigation.go:*App.openMatchedFile",
		"app/search_host.go:*App.projectSearch",
		"app/task_cancel_commands.go:*page.jobRefs",
	}},
	"invalidatePrimaryRead": {receiver: "page", callers: []string{
		"app/history_read_result.go:*App.publishCommandHistoryResult",
		"app/page_restore_read.go:*App.publishCommandPageRestore",
		"app/page_restore_read.go:discardPageRestoreRead",
	}},
	"invalidateWorktreeRead": {receiver: "session", callers: []string{"app/app.go:*App.switchWorktree"}},
	"locateReadSlot": {receiver: "session", callers: []string{
		"app/shell_progress.go:*App.shellProgress",
		"app/task_cancel_commands.go:*App.scanCommandJobs",
		"app/task_targets.go:*taskHost.PageCancellationTarget",
	}},
	"locationReadSlot": {receiver: "page", callers: []string{
		"app/history_location_execution.go:*App.applyHistoryLocation",
		"app/page_header_host.go:*App.projectPageHeader",
		"app/task_cancel_commands.go:*page.jobRefs",
		"app/task_guard.go:*App.typedTaskGuard",
	}},
	"metadataReadSlot": {receiver: "page", callers: []string{"app/history_metadata.go:*App.readHistoryMetadata", "app/task_cancel_commands.go:*page.jobRefs"}},
	"moduleReadSlot": {receiver: "session", callers: []string{
		"app/catalog_reload_commands.go:catalogReloadTaskTarget",
		"app/repository_session.go:*App.loadModules",
		"app/sidebar_projection.go:*App.sidebarProjection",
		"app/task_cancel_commands.go:*App.scanCommandJobs",
	}},
	"observePrimaryRead": {receiver: "page", callers: []string{"app/blame_read_result.go:*App.beginBlameRead"}},
	"primaryReadSlot": {receiver: "page", callers: []string{
		"app/blame_host.go:*App.projectBlame",
		"app/blame_read_result.go:*App.beginBlameRead",
		"app/blame_read_result.go:*App.loadBlame",
		"app/catalog_reload_commands.go:*App.installCatalogReload",
		"app/catalog_reload_commands.go:catalogReloadTaskTarget",
		"app/catalog_source_execution.go:*App.installCatalogSource",
		"app/detail_host.go:*App.projectDetail",
		"app/history_projection.go:*App.projectHistory",
		"app/history_read_result.go:*App.beginHistoryRead",
		"app/history_requests.go:*App.historyMode",
		"app/page_restore_read.go:*App.beginPageRestore",
		"app/page_restore_read.go:*App.publishCommandPageRestore",
		"app/search_host.go:*App.projectSearch",
		"app/search_read_result.go:*App.newSearchRead",
		"app/search_read_result.go:*App.searchText",
		"app/tag_host.go:*App.projectTag",
		"app/tag_read_result.go:*App.loadTag",
		"app/tag_read_result.go:*App.prepareTagRead",
	}},
	"recentReadSlot": {receiver: "session", callers: []string{
		"app/fixed_file_commands.go:*App.applyFixedFileNavigation",
		"app/page_header_host.go:*App.projectPageHeader",
		"app/page_header_host.go:pageHeaderRefreshBusy",
		"app/read_lifecycle.go:*App.readLifecycleGuard",
		"app/shell_progress.go:*App.shellProgress",
		"app/task_cancel_commands.go:*App.scanCommandJobs",
		"app/task_targets.go:*taskHost.PageCancellationTarget",
	}},
	"referenceReadSlot": {receiver: "page", callers: []string{
		"app/sidebar_projection.go:*App.sidebarProjection",
		"app/sidebar_reference_read.go:*App.maintainSidebarReferenceReads",
		"app/task_cancel_commands.go:*page.jobRefs",
	}},
	"reportFileReadError": {receiver: "page", callers: []string{
		"app/detail_read_result.go:*App.installDetailResult",
		"app/search_pages.go:searchHost.StopOpening",
		"app/task_cancel_commands.go:*App.applyTaskCancel",
		"app/task_cancel_commands.go:cancelPageRead",
	}},
	"reportLocateReadError":    {receiver: "session", callers: []string{"app/app.go:*App.switchWorktree"}},
	"reportLocationReadError":  {receiver: "page", callers: []string{"app/history_read_result.go:*App.prepareHistoryRead"}},
	"reportRecentReadError":    {receiver: "session", callers: []string{"app/page_values.go:cancelResultOpen"}},
	"reportReferenceReadError": {receiver: "page", callers: []string{"app/sidebar_reference_read.go:*App.installSidebarReferenceRead", "app/sidebar_reference_read.go:*App.maintainSidebarReferenceReads"}},
	"reportTreeReadError":      {receiver: "page", callers: []string{"app/detail_read_result.go:*App.installDetailResult"}},
	"repositoryOpenSlot": {receiver: "App", callers: []string{
		"app/catalog_activation_commands.go:*App.applyCatalogActivation",
		"app/connection_host.go:*App.sshFrame",
		"app/task_cancel_commands.go:*App.scanCommandJobs",
	}},
	"searchReadSlot": {receiver: "page", callers: []string{
		"app/catalog_reload_commands.go:*App.installCatalogReload",
		"app/catalog_reload_commands.go:catalogReloadTaskTarget",
		"app/catalog_source_execution.go:*App.installCatalogSource",
		"app/task_cancel_commands.go:*page.jobRefs",
	}},
	"settleFileRead": {receiver: "page", callers: []string{"app/result_navigation.go:*App.openMatchedFile"}},
	"settlePrimaryRead": {receiver: "page", callers: []string{
		"app/history_read_result.go:*App.installSnapshotHistoryResult",
		"app/history_read_result.go:discardHistoryRead",
		"app/page_restore_read.go:*App.publishSnapshotPageRead",
	}},
	"settleRepositoryOpen": {receiver: "App", callers: []string{"app/connections_pages.go:*App.sshWindowGone"}},
	"sourceReadSlot": {receiver: "page", callers: []string{
		"app/cli_ui_show.go:*App.applyCLIShow",
		"app/collaboration_commands.go:*App.applyCollaboration",
		"app/collaboration_index.go:*App.maintainCollaborationIndex",
		"app/collaboration_index.go:*App.openCollaborationLocation",
		"app/related_references.go:*App.openRelatedReferences",
		"app/search_records.go:*App.replaySearch",
		"app/task_guard.go:*App.typedTaskGuard",
		"app/working_comment_locations.go:*App.maintainWorkingCommentLocations",
		"app/working_comment_locations.go:*App.openWorkingCommentLocation",
	}},
	"statsReadSlot":  {receiver: "page", callers: []string{"app/task_cancel_commands.go:*page.jobRefs"}},
	"stopAvatarRead": {receiver: "page", callers: []string{"app/pages.go:*session.stop"}},
	"stopDetailRead": {receiver: "page", callers: []string{
		"app/app.go:*page.clearCommitDetails",
		"app/app.go:Run",
		"app/catalog_activation_commands.go:*App.applyCatalogActivation",
		"app/fixed_file_commands.go:*App.beginCachedFixedFileRestore",
		"app/history_read_result.go:stopHistoryDetailReads",
		"app/history_selection_execution.go:*App.applyHistorySelection",
		"app/page_slots.go:*App.retirePage",
		"app/page_visits.go:restoreHistoryWindow",
		"app/pages.go:*session.stop",
		"app/task_cancel_commands.go:cancelPageRead",
	}},
	"stopExternalRead": {receiver: "session", callers: []string{"app/pages.go:*session.stop"}},
	"stopFileRead": {receiver: "page", callers: []string{
		"app/app.go:*page.clearCommitDetails",
		"app/app.go:Run",
		"app/catalog_activation_commands.go:*App.applyCatalogActivation",
		"app/detail_read_result.go:*App.prepareDetailRead",
		"app/history_read_result.go:stopHistoryDetailReads",
		"app/history_selection_execution.go:*App.applyHistorySelection",
		"app/page_slots.go:*App.retirePage",
		"app/page_values.go:cancelResultOpen",
		"app/page_visits.go:restoreHistoryWindow",
		"app/pages.go:*session.stop",
		"app/search_pages.go:searchHost.StopOpening",
		"app/search_read_result.go:*App.beginSearchRead",
		"app/task_cancel_commands.go:*App.applyTaskCancel",
		"app/task_cancel_commands.go:cancelPageRead",
	}},
	"stopLocateRead": {receiver: "session", callers: []string{
		"app/app.go:*App.addPage",
		"app/app.go:*App.switchWorktree",
		"app/fixed_file_commands.go:*App.applyFixedFileNavigation",
		"app/page_values.go:*App.supersedeNavigation",
		"app/page_slots.go:*App.retirePage",
		"app/page_visits.go:*App.applyVisit",
		"app/pages.go:*session.stop",
		"app/tag_pages.go:tagHost.Open",
		"app/unavailable.go:*App.retireMergedSessionJobs",
	}},
	"stopLocationRead": {receiver: "page", callers: []string{
		"app/history_location_execution.go:*App.applyHistoryLocation",
		"app/history_read_result.go:*App.prepareHistoryRead",
		"app/history_requests.go:*App.cancelLocationExecution",
		"app/history_selection_execution.go:*App.applyHistorySelection",
		"app/page_slots.go:*App.retirePage",
		"app/pages.go:*session.stop",
	}},
	"stopMetadataRead": {receiver: "page", callers: []string{
		"app/page_slots.go:*App.retirePage",
		"app/pages.go:*session.stop",
		"app/unavailable.go:*App.retireMergedSessionJobs",
	}},
	"stopModuleRead": {receiver: "session", callers: []string{"app/pages.go:*session.stop", "app/unavailable.go:*App.retireMergedSessionJobs"}},
	"stopPrimaryRead": {receiver: "page", callers: []string{
		"app/app.go:Run",
		"app/catalog_activation_commands.go:*App.applyCatalogActivation",
		"app/undo.go:*session.bindUndoRead",
		"app/history_location_execution.go:*App.applyHistoryLocation",

		"app/page_visits.go:restoreHistoryWindow",
	}},
	"stopRecentRead": {receiver: "session", callers: []string{"app/page_values.go:cancelResultOpen", "app/pages.go:*session.stop"}},
	"stopReferenceRead": {receiver: "page", callers: []string{
		"app/page_slots.go:*App.retirePage",
		"app/pages.go:*session.stop",
		"app/sidebar_reference_read.go:*App.maintainSidebarReferenceReads",
		"app/unavailable.go:*App.retireMergedSessionJobs",
	}},
	"stopRepositoryOpen": {receiver: "App", callers: []string{
		"app/connections_pages.go:*App.stopSSHWindow",
		"app/page_values.go:*App.supersedeNavigation",
		"app/pages.go:*App.retireRepository",
	}},
	"stopSearchRead": {receiver: "page", callers: []string{
		"app/app.go:Run",
		"app/page_slots.go:*App.retirePage",
		"app/pages.go:*session.stop",
		"app/task_cancel_commands.go:*App.applyTaskCancel",
	}},
	"stopStatsRead": {receiver: "page", callers: []string{
		"app/app.go:*page.clearCommitDetails",
		"app/app.go:Run",
		"app/catalog_activation_commands.go:*App.applyCatalogActivation",
		"app/fixed_file_commands.go:*App.beginCachedFixedFileRestore",
		"app/history_read_result.go:stopHistoryDetailReads",
		"app/history_selection_execution.go:*App.applyHistorySelection",
		"app/page_slots.go:*App.retirePage",
		"app/page_visits.go:restoreHistoryWindow",
		"app/pages.go:*session.stop",
		"app/task_cancel_commands.go:cancelPageRead",
	}},
	"stopTreeRead": {receiver: "page", callers: []string{
		"app/app.go:*page.clearCommitDetails",
		"app/app.go:Run",
		"app/detail_read_result.go:*App.prepareDetailRead",
		"app/fixed_file_commands.go:*App.beginCachedFixedFileRestore",
		"app/history_read_result.go:stopHistoryDetailReads",
		"app/history_selection_execution.go:*App.applyHistorySelection",
		"app/page_slots.go:*App.retirePage",
		"app/page_visits.go:restoreHistoryWindow",
		"app/pages.go:*session.stop",
		"app/task_cancel_commands.go:cancelDirectoryRead",
	}},
	"stopVersionFilesRead": {receiver: "session", callers: []string{"app/page_values.go:cancelResultOpen", "app/pages.go:*session.stop"}},
	"stopWorktreeRead": {receiver: "session", callers: []string{
		"app/app.go:*App.addPage",
		"app/app.go:*App.switchWorktree",
		"app/fixed_file_commands.go:*App.applyFixedFileNavigation",
		"app/history_location_execution.go:*App.applyHistoryLocation",
		"app/page_values.go:*App.supersedeNavigation",
		"app/history_selection_execution.go:*App.applyHistorySelection",
		"app/page_slots.go:*App.retirePage",
		"app/pages.go:*session.stop",
		"app/reference_scope_commands.go:*App.applyReferenceScope",
		"app/tag_pages.go:tagHost.Open",
		"app/unavailable.go:*App.retireMergedSessionJobs",
		"app/workspace_commands.go:*App.applyWorkspace",
	}},
	"treeReadSlot": {receiver: "page", callers: []string{
		"app/catalog_reload_commands.go:*App.installCatalogReload",
		"app/catalog_reload_commands.go:catalogReloadTaskTarget",
		"app/catalog_source_execution.go:*App.installCatalogSource",
		"app/history_requests.go:*App.cancelLocationExecution",
		"app/task_cancel_commands.go:*page.jobRefs",
	}},
	"versionFilesReadSlot": {receiver: "session", callers: []string{"app/task_cancel_commands.go:*App.scanCommandJobs"}},
	"worktreeReadSlot": {receiver: "session", callers: []string{
		"app/app.go:*App.switchWorktree",
		"app/catalog_reload_commands.go:*App.startCatalogReload",
		"app/catalog_reload_commands.go:catalogReloadTaskTarget",
		"app/read_lifecycle.go:*App.readLifecycleGuard",
		"app/shell_progress.go:*App.shellProgress",
		"app/sidebar_projection.go:*App.sidebarProjection",
		"app/task_cancel_commands.go:*App.scanCommandJobs",
	}},
}

// Keep the caller under review when the actual write moves to the owner.
var hostBoundaries = func() map[string]bool {
	names := map[string]bool{}
	for _, action := range publicationAccess {
		for _, caller := range action.callers {
			names["internal/"+caller] = true
		}
	}
	for _, action := range taskAccess {
		for _, caller := range action.callers {
			names["internal/"+caller] = true
		}
	}
	for _, callers := range slotController.steps {
		for _, caller := range callers {
			names["internal/"+caller] = true
		}
	}
	return names
}()
