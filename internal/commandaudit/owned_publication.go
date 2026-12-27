package commandaudit

// Host publication is part of the caller's existing authority. Keep both
// ends under review and refuse callbacks captured for later use.
var publicationAccess = map[string]hostAction{

	// Repository discovery and tab membership.
	"acceptSource":          {receiver: "session", callers: []string{"app/catalog_source_execution.go:*App.installCatalogSource"}},
	"initialSidebar":        {receiver: "page", callers: []string{"app/repository_session.go:newRepositorySession"}},
	"installDisplayName":    {receiver: "session", callers: []string{"app/catalog_activation_commands.go:*App.installCatalogActivation", "app/catalog_model.go:*App.syncCatalogNames"}},
	"installOpeningOptions": {receiver: "page", callers: []string{"app/page_open.go:pageOpenPlan.install"}},
	"installPlaceholder":    {receiver: "session", callers: []string{"app/unavailable.go:*App.addUnavailable"}},
	"installReferences": {receiver: "session", callers: []string{
		"app/catalog_reload_commands.go:*App.installCatalogReload",
		"app/external_pages.go:*App.installExternalObservation",
		"app/repository_session.go:*session.receivePageMetadata",
	}},
	"installTemporary":     {receiver: "session", callers: []string{"app/page_checkpoint.go:installSessionIdentity"}},
	"invalidateMembership": {receiver: "page", callers: []string{"app/external_pages.go:*App.installExternalObservation", "app/page_values.go:*session.installPageMetadata"}},
	"receivePageMetadata":  {receiver: "session", callers: []string{"app/page_values.go:*session.installPageMetadata"}},

	// A CLI load can select the verified side before installing its content.
	"selectSide": {receiver: "readingLoad", callers: []string{"app/cli_ui_show.go:readCLIShow"}},

	// Navigation state, row selection and native component lifetime.
	"bindSidebarRows":         {receiver: "page", callers: []string{"app/sidebar_location.go:*App.installSidebarCursor", "app/tag_pages.go:tagHost.selectRow"}},
	"cancelPendingNavigation": {receiver: "App", callers: []string{"app/history_location_execution.go:*App.applyHistoryLocation"}},
	"closeNavigatorPanel":     {receiver: "App", callers: []string{"app/auxiliary_commands.go:*App.resolvePanelClose"}},
	"ensureNavigationUI": {receiver: "App", callers: []string{
		"app/navigation_host.go:*App.paletteView",
		"app/sidebar_list.go:*App.renderSidebar",
		"app/versions_host.go:*App.versionsView",
	}},
	"inheritVisits":           {receiver: "session", callers: []string{"app/source_navigation.go:*App.installSessionState"}},
	"installFavoriteOrder":    {receiver: "page", callers: []string{"app/favorites_host.go:favoritesHost.Save"}},
	"installSidebarSelection": {receiver: "page", callers: []string{"app/sidebar_location.go:*App.applyPageSidebarCursor", "app/sidebar_location.go:*page.bindSidebarRows"}},
	"invalidateNavigator": {receiver: "App", callers: []string{
		"app/catalog_activation_commands.go:*App.installCatalogActivation",
		"app/catalog_closure_commands.go:*App.applyCatalogClosure",
		"app/catalog_model.go:*App.syncCatalogNames",
		"app/catalog_profiles.go:sharedProfiles.Settle",
		"app/catalog_source_execution.go:*App.installCatalogSource",
		"app/reading.go:*App.syncReadingSettings",
	}},
	"releaseAbsentSidebar":  {receiver: "App", callers: []string{"app/navigation_components.go:*App.releaseAbsentNavigationComponents"}},
	"removeVisitedPage":     {receiver: "session", callers: []string{"app/page_slots.go:*App.retirePage"}},
	"useSelectedReferences": {receiver: "page", callers: []string{"app/related_references.go:*App.openRelatedReferences"}},

	// Read follow-up, successful publication, and inverse operation state.
	"bindUndoRead":         {receiver: "session", callers: []string{"app/history_inverse.go:*historyReplay.applyInverse"}},
	"capturePendingUndo":   {receiver: "session", callers: []string{"app/favorites_host.go:*App.saveFavorites"}},
	"deferRefreshRequest":  {receiver: "page", callers: []string{"app/external_pages.go:*page.retryChangedHead", "app/pages.go:*App.refreshPage"}},
	"finishRefreshRequest": {receiver: "page", callers: []string{"app/external_pages.go:*App.installExternalObservation"}},
	"forgetMergeChanges":   {receiver: "session", callers: []string{"app/pages.go:*App.refreshPage"}},
	"requestReadingVisit":  {receiver: "page", callers: []string{"app/pages.go:*App.filePage"}},
	"requestSearchRecord":  {receiver: "page", callers: []string{"app/search_records.go:prepareRecordedSearch"}},
	"retryChangedHead":     {receiver: "page", callers: []string{"app/detail_read_result.go:*App.beginDetailRead"}},
	"retryExternalRead": {receiver: "page", callers: []string{
		"app/detail_read_result.go:*App.installSnapshotDetailResult",
		"app/detail_read_result.go:discardDetailRead",
		"app/history_read_result.go:*App.installSnapshotHistoryResult",
		"app/history_read_result.go:discardHistoryRead",
	}},
	"sealUndoGroup":      {receiver: "session", callers: []string{"app/command_sequence_undo.go:*App.sealSequenceUndo"}},
	"settleExternalRead": {receiver: "session", callers: []string{"app/detail_read_result.go:*App.installSnapshotDetailResult", "app/history_read_result.go:*App.installSnapshotHistoryResult"}},
	"takeReadingVisit":   {receiver: "page", callers: []string{"app/blame_read_result.go:*App.beginBlameRead", "app/history_read_result.go:*App.prepareHistoryRead"}},

	// Accepted panel requests and file-reader updates.
	"acknowledgeExport":        {receiver: "App", callers: []string{"app/auxiliary_commands.go:*App.resolvePanelClose"}},
	"clearDraftRestore":        {receiver: "App", callers: []string{"app/management_host.go:*App.consumeManagementReport"}},
	"deferVersionFocus":        {receiver: "App", callers: []string{"app/panel_open_commands.go:*App.applyPanelOpen"}},
	"dismissSettingsWindow":    {receiver: "App", callers: []string{"app/auxiliary_commands.go:*App.resolvePanelClose"}},
	"installDiagnosticReading": {receiver: "App", callers: []string{"app/reader_pages.go:*bodyHost.InstallReader"}},
	"installThemeChoice":       {receiver: "App", callers: []string{"app/theme_pages.go:themeSettings.Show"}},
	"loadAbout":                {receiver: "App", callers: []string{"app/app.go:Run"}},
	"noteSSHOpening":           {receiver: "App", callers: []string{"app/app.go:*App.openConfigured"}},
	"rebaseSettingsSpacing":    {receiver: "App", callers: []string{"app/graph_spacing_commands.go:*historyHost.SetSpacing"}},
	"setAboutWindow":           {receiver: "App", callers: []string{"app/auxiliary_commands.go:*App.resolvePanelClose", "app/panel_open_commands.go:*App.applyPanelOpen"}},
	"setActivityWindow":        {receiver: "App", callers: []string{"app/auxiliary_commands.go:*App.resolvePanelClose", "app/panel_open_commands.go:*App.applyPanelOpen"}},
	"setCatalogPath":           {receiver: "App", callers: []string{"app/draft_commands.go:panelsHost.EditDraft"}},
	"setOperationsWindow":      {receiver: "App", callers: []string{"app/auxiliary_commands.go:*App.resolvePanelClose", "app/panel_open_commands.go:*App.applyPanelOpen"}},
	"setSSHForm":               {receiver: "App", callers: []string{"app/draft_commands.go:panelsHost.EditDraft"}},
	"setSSHWindow":             {receiver: "App", callers: []string{"app/auxiliary_commands.go:*App.resolvePanelClose", "app/panel_open_commands.go:*App.applyPanelOpen"}},
	"setUpdateWindow":          {receiver: "App", callers: []string{"app/app.go:Run", "app/auxiliary_commands.go:*App.resolvePanelClose"}},
	"showSettingsWindow":       {receiver: "App", callers: []string{"app/panel_open_commands.go:*App.applyPanelOpen"}},
	"showUpdateWindow":         {receiver: "App", callers: []string{"app/panel_open_commands.go:*App.applyPanelOpen"}},

	// Read targets, content replacement and transient resources.
	"clearBodyDocument": {receiver: "page", callers: []string{"app/app.go:*page.clearCommitDetailsState", "app/page_display.go:installFileIdentity"}},
	"clearFileCache": {receiver: "App", callers: []string{
		"app/catalog_closing_snapshot.go:*App.installCatalogClosingSnapshot",
		"app/catalog_source_execution.go:*App.installCatalogSource",
		"app/pages.go:*App.refreshPage",
		"app/pages.go:*App.retireRepository",
	}},
	"closeFileCache":        {receiver: "App", callers: []string{"app/app.go:Run"}},
	"dropMarkdownView":      {receiver: "page", callers: []string{"app/app.go:*page.clearCommitDetailsState", "app/page_display.go:installFileIdentity"}},
	"fileCacheUsage":        {receiver: "App", callers: []string{"app/ui_summary_app.go:summarizeReaders"}},
	"forgetDisplayedDetail": {receiver: "page", callers: []string{"app/app.go:*page.clearCommitDetailsState"}},
	"restoreQueryStatus":    {receiver: "page", callers: []string{"app/history_checkpoint.go:installRequestedHistory"}},
	"showRecentTag":         {receiver: "page", callers: []string{"app/navigator_recent_typed.go:*App.reopenTag"}},

	// Only the accepted transition can supersede a waiting page or detail.
	"changeDetailSelection": {receiver: "page", callers: []string{"app/history_selection_execution.go:*App.applyHistorySelection"}},
	"clearPrimaryTarget": {receiver: "page", callers: []string{
		"app/history_location_execution.go:*App.publishHistoryLocation",
		"app/history_read_result.go:*App.installHistoryResult",
		"app/history_read_result.go:*App.prepareHistoryRead",
		"app/locate.go:clearRestoreForLocatedCommit",
		"app/page_restore_read.go:*App.installRestoredPageRead",
	}},
	"expectDetailSelection": {receiver: "page", callers: []string{"app/catalog_source_execution.go:*App.installCatalogSource", "app/comparison_pages.go:comparisonHost.ShowConfigured"}},
	"markPrimaryReady": {receiver: "page", callers: []string{
		"app/cli_ui_show.go:*App.installCLIShow",
		"app/fixed_file_commands.go:*App.applyFixedFileNavigation",
		"app/history_location_execution.go:*App.publishHistoryLocation",
		"app/history_read_result.go:*App.installHistoryResult",
	}},
	"parkDetail": {receiver: "page", callers: []string{
		"app/comparison_pages.go:*page.showDetails",
		"app/comparison_pages.go:comparisonHost.ShowConfigured",
		"app/page_slots.go:*page.awaitRestore",
	}},

	// Installed history, projected selection, and publication of discussion changes.
	"beginTodoPublication":      {receiver: "App", callers: []string{"app/cli_todo.go:*App.submitCLITodo"}},
	"commentSnapshotPatch":      {receiver: "App", callers: []string{"app/filebody_result.go:*App.prepareFileBodyRead"}},
	"endTodoPublication":        {receiver: "App", callers: []string{"app/cli_todo.go:*App.submitCLITodo"}},
	"installHistoryIndex":       {receiver: "page", callers: []string{"app/fixed_file_commands.go:*App.applyFixedFileNavigation", "app/navigator_recent_history.go:readRecentHistoryPage"}},
	"invalidateDiscussionIndex": {receiver: "page", callers: []string{"app/pages.go:*App.refreshTodoPage"}},
	"observationKeys":           {receiver: "page", callers: []string{"app/ui_summary_page.go:summarizePageCollections"}},
	"observedSelection":         {receiver: "page", callers: []string{"app/history_table.go:*page.displayedHistory"}},
	"revealFirstCommit":         {receiver: "page", callers: []string{"app/fixed_file_commands.go:*App.applyFixedFileNavigation"}},
	"revealVisitedCommit":       {receiver: "page", callers: []string{"app/page_visits.go:*App.applyVisit"}},

	// Window resources, pending opens, and single-delivery reader focus.
	"closeExecutionBindings": {receiver: "App", callers: []string{"app/app.go:Run"}},
	"closeOperationStore":    {receiver: "App", callers: []string{"app/app.go:Run"}},
	"consumeDocumentFocus":   {receiver: "App", callers: []string{"app/filebody_host.go:*App.consumeFileBodyReport"}},
	"consumeReaderFocus":     {receiver: "App", callers: []string{"app/command_host.go:*App.consumeCommandReport", "app/logs_host.go:*App.consumeLogs"}},
	"discardPendingOpens":    {receiver: "App", callers: []string{"app/pages.go:*App.retireRepository", "app/task_cancel_commands.go:*App.applyTaskCancel"}},
	"requestReaderFocus":     {receiver: "App", callers: []string{"app/palette_host.go:*App.paletteIntent", "app/reader_pages.go:*bodyHost.InstallReader"}},
	"restoreDefinitionFocus": {receiver: "workspaceRuntime", callers: []string{"app/palette_checkpoint.go:installLegacyDefinitionFocus"}},
	"startHeapMonitor":       {receiver: "App", callers: []string{"app/external_host.go:*App.startExternalMonitor"}},
	"startOperationStore":    {receiver: "App", callers: []string{"app/app.go:Run"}},
	"stopComparisonHistory":  {receiver: "App", callers: []string{"app/app.go:Run"}},
	"stopHeapMonitor":        {receiver: "App", callers: []string{"app/external_host.go:*App.startExternalMonitor"}},

	// Native scene ownership, including per-frame capture and release.
	"beginBlameMount":      {receiver: "App", callers: []string{"app/workspace_frame.go:*App.beginWorkspaceFrame"}},
	"beginDetailMount":     {receiver: "App", callers: []string{"app/workspace_frame.go:*App.beginWorkspaceFrame"}},
	"beginDiscussionMount": {receiver: "App", callers: []string{"app/workspace_frame.go:*App.beginWorkspaceFrame"}},
	"beginFileBodyMount":   {receiver: "App", callers: []string{"app/workspace_frame.go:*App.beginWorkspaceFrame"}},
	"beginFileTreeMount":   {receiver: "App", callers: []string{"app/workspace_frame.go:*App.beginWorkspaceFrame"}},
	"beginHistoryMount":    {receiver: "App", callers: []string{"app/workspace_frame.go:*App.beginWorkspaceFrame"}},
	"beginMarkdownMount":   {receiver: "App", callers: []string{"app/workspace_frame.go:*App.beginWorkspaceFrame"}},
	"beginSearchMount":     {receiver: "App", callers: []string{"app/workspace_frame.go:*App.beginWorkspaceFrame"}},
	"beginTagMount":        {receiver: "App", callers: []string{"app/workspace_frame.go:*App.beginWorkspaceFrame"}},
	"ensurePageUI": {receiver: "App", callers: []string{
		"app/message_host.go:*App.commitMessageView",
		"app/page_header_host.go:*App.renderPageHeader",
		"app/tag_host.go:*App.tagView",
	}},
	"ensureSettingsUI":        {receiver: "App", callers: []string{"app/management_host.go:*App.managementView", "app/settings_host.go:*App.settingsView"}},
	"installInlineComments":   {receiver: "App", callers: []string{"app/filebody_host.go:*App.fileView", "app/filebody_host.go:*App.releaseHiddenFileBody"}},
	"keepSettingsScene":       {receiver: "App", callers: []string{"app/management_host.go:*App.managementView", "app/settings_host.go:*App.settingsView"}},
	"pendingDiscussionSearch": {receiver: "App", callers: []string{"app/cli_ui_find.go:*App.cliListSearchInputPending"}},
	"releaseHiddenBlame":      {receiver: "App", callers: []string{"app/workspace_frame.go:*App.endWorkspaceFrame"}},
	"releaseHiddenDetail":     {receiver: "App", callers: []string{"app/workspace_frame.go:*App.endWorkspaceFrame"}},
	"releaseHiddenDiscussion": {receiver: "App", callers: []string{"app/workspace_frame.go:*App.endWorkspaceFrame"}},
	"releaseHiddenFileBody":   {receiver: "App", callers: []string{"app/workspace_frame.go:*App.endWorkspaceFrame"}},
	"releaseHiddenFileTree":   {receiver: "App", callers: []string{"app/workspace_frame.go:*App.endWorkspaceFrame"}},
	"releaseHiddenHistory":    {receiver: "App", callers: []string{"app/workspace_frame.go:*App.endWorkspaceFrame"}},
	"releaseHiddenMarkdown":   {receiver: "App", callers: []string{"app/workspace_frame.go:*App.endWorkspaceFrame"}},
	"releaseHiddenSearch":     {receiver: "App", callers: []string{"app/workspace_frame.go:*App.endWorkspaceFrame"}},
	"releaseHiddenTag":        {receiver: "App", callers: []string{"app/workspace_frame.go:*App.endWorkspaceFrame"}},

	// Only the checked opening or activation may install a planned position.
	"installReadingPosition": {receiver: "page", callers: []string{"app/reading_target.go:*App.activateReadingTarget", "app/reading_target.go:*App.openPreparedReading"}},
}
