package app

// Registration. Every feature part must have a typed adapter in the capture and install
// order, sharing its lossless translation to disk.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/body"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/files"
	"xggit/internal/feature/history"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/panels"
	"xggit/internal/feature/search"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/tag"
	"xggit/internal/feature/theme"
	"xggit/internal/feature/updates"
	"xggit/internal/feature/versions"
	"xggit/internal/feature/workspace"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

type workspaceTables struct {
	writer      workspace.SessionWriter[savedSession, savedPage, QueryFailure]
	phases      workspace.PageCapture[page, savedPage, workspacesnapshot.AppSavedPage]
	root        workspace.Table[App, workspaceRecord, workspacesnapshot.State]
	readyPanels workspace.Table[App, savedPanels, workspacesnapshot.AppSavedPanels]
	page        workspace.Table[page, savedPage, workspacesnapshot.AppSavedPage]
	session     workspace.Table[session, savedSession, workspacesnapshot.AppSavedSession]
	inputs      workspace.Table[page, pageInputs, workspacesnapshot.AppPageInputs]
	reading     workspace.Table[page, pageReading, workspacesnapshot.AppPageReading]
	panels      workspace.Table[App, savedPanels, workspacesnapshot.AppSavedPanels]
}

var checkpoints workspaceTables

func registerWorkspace(manifest []feature.Part) workspaceTables {
	parts := workspace.NewParts(manifest)
	var tables workspaceTables
	tables.readyPanels = workspace.Register(parts,
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("NavigatorContext", 0, 10, nil, installNavigatorContext, nil, nil),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("PendingVersionFiles", 0, 20, nil, installPendingVersionFiles, nil, nil),
	)
	tables.phases.Waiting = workspace.Register(parts,
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("EarlierSearch", 10, 0, captureEarlierSearch, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingPageIdentity", 20, 0, captureWaitingPageIdentity, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("RequestedHistory", 30, 0, captureRequestedHistory, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingSidebar", 40, 0, captureWaitingSidebar, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("ReadingOptionsRecord", 50, 0, captureReadingOptionsRecord, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingDiscussion", 60, 0, captureWaitingDiscussion, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingReading", 70, 0, captureWaitingReading, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingReferences", 80, 0, captureWaitingReferences, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingDrafts", 90, 0, captureWaitingDrafts, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingText", 100, 0, captureWaitingText, nil, nil, nil),
	)
	tables.phases.Ready = workspace.Register(parts,
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingBlame", 10, 0, captureWaitingBlame, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingSearch", 20, 0, captureWaitingSearch, nil, nil, nil),
	)
	tables.page = workspace.Register(parts,
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("EndComparisonVisit", 0, 5, nil, installEndComparisonVisit, nil, nil),
		workspace.Embedded[discussion.Saved](40, 10, capturePageDiscussion, installPageDiscussion,
			func(v *savedPage) *discussion.Saved { return &v.savedDiscussion }, discussion.EncodePageDiscussion, discussion.DecodePageDiscussion),
		workspace.Member[*workspacesnapshot.AppPageReadingOptions]("ReadingOptionsRecord", 50, 20, captureReadingOptionsRecord, installReadingOptionsRecord,
			func(v *savedPage) **workspacesnapshot.AppPageReadingOptions { return &v.ReadingOptions }, pages.EncodeReadingOptionsRecord, pages.DecodeReadingOptionsRecord),
		workspace.Embedded[*sidebar.Checkpoint](60, 30, captureSidebarPage, installSidebarPage,
			func(v *savedPage) **sidebar.Checkpoint { return &v.Sidebar }, sidebar.EncodeSidebarPage, sidebar.DecodeSidebarPage).Nested("AppPageSidebar"),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("ResetDetail", 0, 35, nil, installResetDetail, nil, nil),
		workspace.Section[history.Requested, page, savedPage, workspacesnapshot.AppSavedPage]("RequestedHistory", 45, 40, captureRequestedHistory, installRequestedHistory,
			readRequestedHistoryFields, writeRequestedHistoryFields, history.EncodeRequestedHistory, history.DecodeRequestedHistory),
		workspace.Projected[detail.Saved](35, 50, captureDetailPage, installDetailPage,
			readDetailPageFields, writeDetailPageFields, detail.EncodeDetailPage, detail.DecodeDetailPage),
		workspace.Section[pages.Identity, page, savedPage, workspacesnapshot.AppSavedPage]("PageIdentity", 100, 60, capturePageIdentity, installPageIdentity,
			readPageIdentityFields, writePageIdentityFields, pages.EncodePageIdentity, pages.DecodePageIdentity),
		workspace.Projected[body.Saved](30, 70, captureBodyPage, installBodyPage,
			readBodyPageFields, writeBodyPageFields, body.EncodeBodyPage, body.DecodeBodyPage),
		workspace.Embedded[search.SavedQuery](80, 80, capturePageSearch, installPageSearch,
			func(v *savedPage) *search.SavedQuery { return &v.savedSearch }, search.EncodePageSearch, search.DecodePageSearch),
		workspace.Member[bool]("FilesVisibility", 105, 90, captureFilesVisibility, installFilesVisibility,
			func(v *savedPage) *bool { return &v.FilesHidden }, files.EncodeFilesVisibility, files.DecodeFilesVisibility),
		workspace.Section[pages.DestinationRecord, page, savedPage, workspacesnapshot.AppSavedPage]("ReadingDestination", 110, 100, captureReadingDestination, installReadingDestination,
			readReadingDestinationFields, writeReadingDestinationFields, pages.EncodeReadingDestination, pages.DecodeReadingDestination),
		workspace.Projected[history.Saved](20, 110, captureAppliedHistory, installAppliedHistory,
			readAppliedHistoryFields, writeAppliedHistoryFields, history.EncodeAppliedHistory, history.DecodeAppliedHistory),
		workspace.Section[pages.ReaderMode, page, savedPage, workspacesnapshot.AppSavedPage]("ReaderMode", 106, 120, captureReaderMode, installReaderMode,
			readReaderModeFields, writeReaderModeFields, pages.EncodeReaderMode, pages.DecodeReaderMode),
		workspace.Embedded[compare.Saved](130, 130, capturePageComparison, installPageComparison,
			func(v *savedPage) *compare.Saved { return &v.savedComparison }, compare.EncodePageComparison, compare.DecodePageComparison),
		workspace.Projected[files.Saved](120, 140, capturePageFiles, installPageFiles,
			readPageFilesFields, writePageFilesFields, files.EncodePageFiles, files.DecodePageFiles),
		workspace.Embedded[blame.SavedSelection](70, 150, captureBlameSelection, installBlameSelection,
			func(v *savedPage) *blame.SavedSelection { return &v.savedBlameLine }, blame.EncodeBlameSelection, blame.DecodeBlameSelection),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("PageDrafts", 90, 160, capturePageDrafts, installPageDrafts, encodePageDrafts, decodePageDrafts),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("LegacyTagName", 0, 170, nil, installLegacyTagName, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("LegacyFilterDraft", 0, 180, nil, installLegacyFilterDraft, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("PagePositions", 10, 190, capturePagePositions, installPagePositions, encodePagePositions, decodePagePositions),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("FileReopen", 0, 200, nil, installFileReopen, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("UnpublishedFile", 140, 0, captureUnpublishedFile, nil, nil, nil),
	)
	tables.session = workspace.Register(parts,
		workspace.Section[sidebar.Main, session, savedSession, workspacesnapshot.AppSavedSession]("MainSidebar", 0, 10, nil, installMainSidebar,
			readMainSidebarFields, writeMainSidebarFields, sidebar.EncodeMainSidebar, sidebar.DecodeMainSidebar),
		workspace.Section[workspace.SessionIdentity, session, savedSession, workspacesnapshot.AppSavedSession]("SessionIdentity", 30, 20, captureSessionIdentity, installSessionIdentity,
			readSessionIdentityFields, writeSessionIdentityFields, workspace.EncodeSessionIdentity, workspace.DecodeSessionIdentity),
		workspace.Section[history.Traversal, session, savedSession, workspacesnapshot.AppSavedSession]("MainTraversal", 20, 30, captureMainTraversal, installMainTraversal,
			readMainTraversalFields, writeMainTraversalFields, history.EncodeMainTraversal, history.DecodeMainTraversal),
		workspace.Section[sidebar.Controls, session, savedSession, workspacesnapshot.AppSavedSession]("SidebarControls", 0, 40, nil, installSidebarControls,
			readSidebarControlsFields, writeSidebarControlsFields, sidebar.EncodeSidebarControls, sidebar.DecodeSidebarControls),
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("SessionPages", 10, 50, captureSessionPages, installSessionPages, encodeSessionPages, decodeSessionPages),
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("SessionVisits", 50, 60, captureSessionVisits, installSessionVisits, encodeSessionVisits, decodeSessionVisits),
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("SessionUndo", 40, 70, captureSessionUndo, installSessionUndo, encodeSessionUndo, decodeSessionUndo),
	)
	tables.inputs = workspace.Register(parts,
		workspace.Projected[history.SavedInputs](10, 10, captureHistoryInputs, installHistoryInputs,
			readHistoryInputsFields, writeHistoryInputsFields, history.EncodeHistoryInputs, history.DecodeHistoryInputs),
		workspace.Embedded[files.SavedInput](20, 20, captureFileInputs, installFileInputs,
			func(v *pageInputs) *files.SavedInput { return &v.savedFileInput }, files.EncodeFileInputs, files.DecodeFileInputs),
		workspace.Projected[compare.SavedInputs](30, 30, captureComparisonInputs, installComparisonInputs,
			readComparisonInputsFields, writeComparisonInputsFields, compare.EncodeComparisonInputs, compare.DecodeComparisonInputs),
		workspace.Embedded[search.SavedPanel](40, 40, captureSearchRecordInputs, installSearchRecordInputs,
			func(v *pageInputs) *search.SavedPanel { return &v.savedSearchPanel }, search.EncodeSearchRecordInputs, search.DecodeSearchRecordInputs),
	)
	tables.reading = workspace.Register(parts,
		workspace.Embedded[tag.Saved](10, 10, captureTagReading, installTagReading,
			func(v *pageReading) *tag.Saved { return &v.savedTag }, tag.EncodeTagReading, tag.DecodeTagReading),
		workspace.Embedded[detail.SavedPosition](20, 30, captureInfoReading, installInfoReading,
			func(v *pageReading) *detail.SavedPosition { return &v.savedInfoPosition }, detail.EncodeInfoReading, detail.DecodeInfoReading),
		workspace.Embedded[search.Saved](30, 70, captureMatchReading, installMatchReading,
			func(v *pageReading) *search.Saved { return &v.savedMatches }, search.EncodeMatchReading, search.DecodeMatchReading),
		workspace.Embedded[blame.Saved](40, 60, captureBlameReading, installBlameReading,
			func(v *pageReading) *blame.Saved { return &v.savedBlame }, blame.EncodeBlameReading, blame.DecodeBlameReading),
		workspace.Section[files.TreePosition, page, pageReading, workspacesnapshot.AppPageReading]("FileTreeReading", 50, 50, captureFileTreeReading, installFileTreeReading,
			readFileTreeReadingFields, writeFileTreeReadingFields, files.EncodeFileTreeReading, files.DecodeFileTreeReading),
		workspace.Projected[body.Preview](60, 20, captureBodyReading, installBodyReading,
			readBodyReadingFields, writeBodyReadingFields, body.EncodeBodyReading, body.DecodeBodyReading),
		workspace.Section[body.Documents, page, pageReading, workspacesnapshot.AppPageReading]("VerifiedDocuments", 0, 0, nil, nil,
			readVerifiedDocumentsFields, writeVerifiedDocumentsFields, body.EncodeVerifiedDocuments, body.DecodeVerifiedDocuments),
		workspace.Coordinate[page, pageReading, workspacesnapshot.AppPageReading]("ImageScale", 0, 80, nil, installImageScale, nil, nil),
		workspace.Projected[history.SavedReading](70, 40, captureHistoryPosition, installHistoryPosition,
			readHistoryPositionFields, writeHistoryPositionFields, history.EncodeHistoryPosition, history.DecodeHistoryPosition),
		workspace.Section[workspace.LegacyColumns, page, pageReading, workspacesnapshot.AppPageReading]("LegacyColumns", 0, 0, nil, nil,
			readLegacyColumnsFields, writeLegacyColumnsFields, workspace.EncodeLegacyColumns, workspace.DecodeLegacyColumns),
	)
	tables.panels = workspace.Register(parts,
		workspace.Embedded[theme.SavedPanel](10, 100, captureThemeWindow, installThemeWindow,
			func(v *savedPanels) *theme.SavedPanel { return &v.savedTheme }, theme.EncodeThemeWindow, theme.DecodeThemeWindow),
		workspace.Projected[detail.SavedPanel](20, 140, captureMessageWindow, installMessageWindow,
			readMessageWindowFields, writeMessageWindowFields, detail.EncodeMessageWindow, detail.DecodeMessageWindow),
		workspace.Embedded[activity.SavedPanel](30, 10, captureActivityWindow, installActivityWindow,
			func(v *savedPanels) *activity.SavedPanel { return &v.SavedPanel }, activity.EncodeActivityWindow, activity.DecodeActivityWindow),
		workspace.Embedded[versions.Saved](40, 150, captureVersionsWindow, installVersionsWindow,
			func(v *savedPanels) *versions.Saved { return &v.VersionFiles }, versions.EncodeVersionsWindow, versions.DecodeVersionsWindow).Nested("AppSavedVersionFiles"),
		workspace.Embedded[connections.SavedWindow](50, 80, captureConnectionWindow, installConnectionWindow,
			func(v *savedPanels) *connections.SavedWindow { return &v.SavedWindow }, connections.EncodeConnectionWindow, connections.DecodeConnectionWindow),
		workspace.Member[palette.SavedPanel]("CommandWindow", 60, 160, captureCommandWindow, installCommandWindow,
			func(v *savedPanels) *palette.SavedPanel { return &v.Commands }, palette.EncodeCommandWindow, palette.DecodeCommandWindow),
		workspace.Embedded[logs.Saved](70, 130, captureLogWindow, installLogWindow,
			func(v *savedPanels) *logs.Saved { return &v.Saved }, logs.EncodeLogWindow, logs.DecodeLogWindow),
		workspace.Embedded[operations.SavedHistory](80, 120, captureOperationsWindow, installOperationsWindow,
			func(v *savedPanels) *operations.SavedHistory { return &v.SavedHistory }, operations.EncodeOperationsWindow, operations.DecodeOperationsWindow),
		workspace.Embedded[updates.SavedPanel](90, 60, captureUpdatesWindow, installUpdatesWindow,
			func(v *savedPanels) *updates.SavedPanel { return &v.savedUpdates }, updates.EncodeUpdatesWindow, updates.DecodeUpdatesWindow),
		workspace.Embedded[settings.SavedSettings](100, 110, captureSettingsWindow, installSettingsWindow,
			func(v *savedPanels) *settings.SavedSettings { return &v.SavedSettings }, settings.EncodeSettingsWindow, settings.DecodeSettingsWindow),
		workspace.Embedded[catalog.SavedCatalog](110, 90, captureCatalogWindow, installCatalogWindow,
			func(v *savedPanels) *catalog.SavedCatalog { return &v.SavedCatalog }, catalog.EncodeCatalogWindow, catalog.DecodeCatalogWindow),
		workspace.Embedded[navigator.SavedPanel](5, 70, captureNavigatorWindow, installNavigatorWindow,
			func(v *savedPanels) *navigator.SavedPanel { return &v.savedNavigator }, navigator.EncodeNavigatorWindow, navigator.DecodeNavigatorWindow),
		workspace.Member[palette.SavedLibrary]("LibraryWindow", 120, 20, captureLibraryWindow, installLibraryWindow,
			func(v *savedPanels) *palette.SavedLibrary { return &v.CommandLibrary }, palette.EncodeLibraryWindow, palette.DecodeLibraryWindow),
		workspace.Member[palette.SavedDrafts]("DefinitionDrafts", 130, 30, captureDefinitionDrafts, installDefinitionDrafts,
			func(v *savedPanels) *palette.SavedDrafts { return &v.CommandDefinitions }, palette.EncodeDefinitionDrafts, palette.DecodeDefinitionDrafts),
		workspace.Member[[]sequence.Run]("SequenceProgress", 140, 40, captureSequenceProgress, installSequenceProgress,
			func(v *savedPanels) *[]sequence.Run { return &v.CommandSequences }, sequence.EncodeSequenceProgress, sequence.DecodeSequenceProgress),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("LegacyDefinitionFocus", 0, 50, nil, installLegacyDefinitionFocus, nil, nil),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("ConsumedPanels", 0, 65, nil, installConsumedPanels, nil, nil),
	)
	tables.root = workspace.Register(parts,
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("PendingPickerCleanup", 10, 0, capturePendingPickerCleanup, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("ActiveCommandLayout", 20, 0, captureActiveCommandLayout, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("OpenSessions", 30, 30, captureOpenSessions, installOpenSessions, encodeOpenSessions, decodeOpenSessions),
		workspace.Member[int]("CheckpointVersion", 40, 50, captureCheckpointVersion, installCheckpointVersion,
			func(v *workspaceRecord) *int { return &v.Version }, workspace.EncodeCheckpointVersion, workspace.DecodeCheckpointVersion),
		workspace.Section[workspace.FocusRecord, App, workspaceRecord, workspacesnapshot.State]("FocusedInputs", 50, 60, captureFocusedInputs, installFocusedInputs,
			readFocusedInputsFields, writeFocusedInputsFields, workspace.EncodeFocusedInputs, workspace.DecodeFocusedInputs),
		workspace.Member[map[pagekind.Kind]workspace.TabLayout]("TabLayouts", 60, 40, captureTabLayouts, installTabLayouts,
			func(v *workspaceRecord) *map[pagekind.Kind]workspace.TabLayout { return &v.TabLayouts }, workspace.EncodeTabLayouts, workspace.DecodeTabLayouts),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("SourceReadings", 70, 10, captureSourceReadings, installSourceReadings, encodeSourceReadings, decodeSourceReadings),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("LegacyPageLayouts", 80, 0, captureLegacyPageLayouts, nil, nil, nil),
		workspace.Member[[]panels.Record]("NotificationHistory", 90, 20, captureNotificationHistory, installNotificationHistory,
			func(v *workspaceRecord) *[]panels.Record { return &v.Notifications }, panels.EncodeNotificationHistory, panels.DecodeNotificationHistory),
		workspace.Child("PanelRecord", 100, 70, capturePanelRecord, installPanelRecord,
			func(v *workspaceRecord) *savedPanels { return &v.Panels },
			func(v *workspacesnapshot.State) *workspacesnapshot.AppSavedPanels { return &v.Panels },
			tables.panels),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("UnconsumedFocus", 110, 0, captureUnconsumedFocus, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("UnconsumedPanels", 120, 0, captureUnconsumedPanels, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("UnconsumedPicker", 130, 0, captureUnconsumedPicker, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("PendingRepository", 140, 0, capturePendingRepository, nil, nil, nil),
	)

	tables.writer = workspace.NewSessionWriter(tables.session, tables.page,
		func(v *savedSession) *[]savedPage { return &v.Trail.Visits },
		func(v *savedPage) *[]string { return &v.Query.Tips },
		func(v *savedPage) **QueryFailure { return &v.RequestedQuery },
		func(v *QueryFailure) *[]string { return &v.Query.Tips },
	)
	parts.Complete()
	return tables
}
