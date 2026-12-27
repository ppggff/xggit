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
	"xggit/internal/feature/search"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/tag"
	"xggit/internal/feature/theme"
	"xggit/internal/feature/updates"
	"xggit/internal/feature/versions"
	"xggit/internal/feature/workspace"
	"xggit/internal/workspacesnapshot"
)

type workspaceTables struct {
	waiting, ready workspace.Table[page, savedPage, workspacesnapshot.AppSavedPage]
	root           workspace.Table[App, workspaceRecord, workspacesnapshot.State]
	readyPanels    workspace.Table[App, savedPanels, workspacesnapshot.AppSavedPanels]
	page           workspace.Table[page, savedPage, workspacesnapshot.AppSavedPage]
	session        workspace.Table[session, savedSession, workspacesnapshot.AppSavedSession]
	inputs         workspace.Table[page, pageInputs, workspacesnapshot.AppPageInputs]
	reading        workspace.Table[page, pageReading, workspacesnapshot.AppPageReading]
	panels         workspace.Table[App, savedPanels, workspacesnapshot.AppSavedPanels]
}

var checkpoints workspaceTables

func registerWorkspace(manifest []feature.Part) workspaceTables {
	parts := workspace.NewParts(manifest)
	var tables workspaceTables
	tables.root = workspace.Register(parts,
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("PendingPickerCleanup", 10, 0, capturePendingPickerCleanup, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("ActiveCommandLayout", 20, 0, captureActiveCommandLayout, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("OpenSessions", 30, 30, captureOpenSessions, installOpenSessions, encodeOpenSessions, decodeOpenSessions),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("CheckpointVersion", 40, 50, captureCheckpointVersion, installCheckpointVersion, encodeCheckpointVersion, decodeCheckpointVersion),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("FocusedInputs", 50, 60, captureFocusedInputs, installFocusedInputs, encodeFocusedInputs, decodeFocusedInputs),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("TabLayouts", 60, 40, captureTabLayouts, installTabLayouts, encodeTabLayouts, decodeTabLayouts),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("SourceReadings", 70, 10, captureSourceReadings, installSourceReadings, encodeSourceReadings, decodeSourceReadings),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("LegacyPageLayouts", 80, 0, captureLegacyPageLayouts, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("NotificationHistory", 90, 20, captureNotificationHistory, installNotificationHistory, encodeNotificationHistory, decodeNotificationHistory),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("PanelRecord", 100, 70, capturePanelRecord, installPanelRecord, encodePanelRecord, decodePanelRecord),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("UnconsumedFocus", 110, 0, captureUnconsumedFocus, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("UnconsumedPanels", 120, 0, captureUnconsumedPanels, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("UnconsumedPicker", 130, 0, captureUnconsumedPicker, nil, nil, nil),
		workspace.Coordinate[App, workspaceRecord, workspacesnapshot.State]("PendingRepository", 140, 0, capturePendingRepository, nil, nil, nil),
	)
	tables.readyPanels = workspace.Register(parts,
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("NavigatorContext", 0, 10, nil, installNavigatorContext, nil, nil),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("PendingVersionFiles", 0, 20, nil, installPendingVersionFiles, nil, nil),
	)
	tables.waiting = workspace.Register(parts,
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
	tables.ready = workspace.Register(parts,
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingBlame", 10, 0, captureWaitingBlame, nil, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("WaitingSearch", 20, 0, captureWaitingSearch, nil, nil, nil),
	)
	tables.page = workspace.Register(parts,
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("EndComparisonVisit", 0, 5, nil, installEndComparisonVisit, nil, nil),
		workspace.SavedPart[discussion.Saved](40, 10, capturePageDiscussion, installPageDiscussion, encodePageDiscussion, decodePageDiscussion),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("ReadingOptionsRecord", 50, 20, captureReadingOptionsRecord, installReadingOptionsRecord, encodeReadingOptionsRecord, decodeReadingOptionsRecord),
		workspace.SavedPart[sidebar.Checkpoint](60, 30, captureSidebarPage, installSidebarPage, encodeSidebarPage, decodeSidebarPage).Nested("AppPageSidebar"),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("ResetDetail", 0, 35, nil, installResetDetail, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("RequestedHistory", 45, 40, captureRequestedHistory, installRequestedHistory, encodeRequestedHistory, decodeRequestedHistory),
		workspace.SavedPart[detail.Saved](35, 50, captureDetailPage, installDetailPage, encodeDetailPage, decodeDetailPage),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("PageIdentity", 100, 60, capturePageIdentity, installPageIdentity, encodePageIdentity, decodePageIdentity),
		workspace.SavedPart[body.Saved](30, 70, captureBodyPage, installBodyPage, encodeBodyPage, decodeBodyPage),
		workspace.SavedPart[search.SavedQuery](80, 80, capturePageSearch, installPageSearch, encodePageSearch, decodePageSearch),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("FilesVisibility", 105, 90, captureFilesVisibility, installFilesVisibility, encodeFilesVisibility, decodeFilesVisibility),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("ReadingDestination", 110, 100, captureReadingDestination, installReadingDestination, encodeReadingDestination, decodeReadingDestination),
		workspace.SavedPart[history.Saved](20, 110, captureAppliedHistory, installAppliedHistory, encodeAppliedHistory, decodeAppliedHistory),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("ReaderMode", 106, 120, captureReaderMode, installReaderMode, encodeReaderMode, decodeReaderMode),
		workspace.SavedPart[compare.Saved](130, 130, capturePageComparison, installPageComparison, encodePageComparison, decodePageComparison),
		workspace.SavedPart[files.Saved](120, 140, capturePageFiles, installPageFiles, encodePageFiles, decodePageFiles),
		workspace.SavedPart[blame.SavedSelection](70, 150, captureBlameSelection, installBlameSelection, encodeBlameSelection, decodeBlameSelection),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("PageDrafts", 90, 160, capturePageDrafts, installPageDrafts, encodePageDrafts, decodePageDrafts),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("LegacyTagName", 0, 170, nil, installLegacyTagName, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("LegacyFilterDraft", 0, 180, nil, installLegacyFilterDraft, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("PagePositions", 10, 190, capturePagePositions, installPagePositions, encodePagePositions, decodePagePositions),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("FileReopen", 0, 200, nil, installFileReopen, nil, nil),
		workspace.Coordinate[page, savedPage, workspacesnapshot.AppSavedPage]("UnpublishedFile", 140, 0, captureUnpublishedFile, nil, nil, nil),
	)
	tables.session = workspace.Register(parts,
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("MainSidebar", 0, 10, nil, installMainSidebar, encodeMainSidebar, decodeMainSidebar),
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("SessionIdentity", 30, 20, captureSessionIdentity, installSessionIdentity, encodeSessionIdentity, decodeSessionIdentity),
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("MainTraversal", 20, 30, captureMainTraversal, installMainTraversal, encodeMainTraversal, decodeMainTraversal),
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("SidebarControls", 0, 40, nil, installSidebarControls, encodeSidebarControls, decodeSidebarControls),
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("SessionPages", 10, 50, captureSessionPages, installSessionPages, encodeSessionPages, decodeSessionPages),
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("SessionVisits", 50, 60, captureSessionVisits, installSessionVisits, encodeSessionVisits, decodeSessionVisits),
		workspace.Coordinate[session, savedSession, workspacesnapshot.AppSavedSession]("SessionUndo", 40, 70, captureSessionUndo, installSessionUndo, encodeSessionUndo, decodeSessionUndo),
	)
	tables.inputs = workspace.Register(parts,
		workspace.SavedPart[history.SavedInputs](10, 10, captureHistoryInputs, installHistoryInputs, encodeHistoryInputs, decodeHistoryInputs),
		workspace.SavedPart[files.SavedInput](20, 20, captureFileInputs, installFileInputs, encodeFileInputs, decodeFileInputs),
		workspace.SavedPart[compare.SavedInputs](30, 30, captureComparisonInputs, installComparisonInputs, encodeComparisonInputs, decodeComparisonInputs),
		workspace.SavedPart[search.SavedPanel](40, 40, captureSearchRecordInputs, installSearchRecordInputs, encodeSearchRecordInputs, decodeSearchRecordInputs),
	)
	tables.reading = workspace.Register(parts,
		workspace.SavedPart[tag.Saved](10, 10, captureTagReading, installTagReading, encodeTagReading, decodeTagReading),
		workspace.SavedPart[detail.SavedPosition](20, 30, captureInfoReading, installInfoReading, encodeInfoReading, decodeInfoReading),
		workspace.SavedPart[search.Saved](30, 70, captureMatchReading, installMatchReading, encodeMatchReading, decodeMatchReading),
		workspace.SavedPart[blame.Saved](40, 60, captureBlameReading, installBlameReading, encodeBlameReading, decodeBlameReading),
		workspace.Coordinate[page, pageReading, workspacesnapshot.AppPageReading]("FileTreeReading", 50, 50, captureFileTreeReading, installFileTreeReading, encodeFileTreeReading, decodeFileTreeReading),
		workspace.SavedPart[body.Preview](60, 20, captureBodyReading, installBodyReading, encodeBodyReading, decodeBodyReading),
		workspace.Coordinate[page, pageReading, workspacesnapshot.AppPageReading]("VerifiedDocuments", 0, 0, nil, nil, encodeVerifiedDocuments, decodeVerifiedDocuments),
		workspace.Coordinate[page, pageReading, workspacesnapshot.AppPageReading]("ImageScale", 0, 80, nil, installImageScale, nil, nil),
		workspace.SavedPart[history.SavedReading](70, 40, captureHistoryPosition, installHistoryPosition, encodeHistoryPosition, decodeHistoryPosition),
		workspace.Coordinate[page, pageReading, workspacesnapshot.AppPageReading]("LegacyColumns", 0, 0, nil, nil, encodeLegacyColumns, decodeLegacyColumns),
	)
	tables.panels = workspace.Register(parts,
		workspace.SavedPart[theme.SavedPanel](10, 100, captureThemeWindow, installThemeWindow, encodeThemeWindow, decodeThemeWindow),
		workspace.SavedPart[detail.SavedPanel](20, 140, captureMessageWindow, installMessageWindow, encodeMessageWindow, decodeMessageWindow),
		workspace.SavedPart[activity.SavedPanel](30, 10, captureActivityWindow, installActivityWindow, encodeActivityWindow, decodeActivityWindow),
		workspace.SavedPart[versions.Saved](40, 150, captureVersionsWindow, installVersionsWindow, encodeVersionsWindow, decodeVersionsWindow).Nested("AppSavedVersionFiles"),
		workspace.SavedPart[connections.SavedWindow](50, 80, captureConnectionWindow, installConnectionWindow, encodeConnectionWindow, decodeConnectionWindow),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("CommandWindow", 60, 160, captureCommandWindow, installCommandWindow, encodeCommandWindow, decodeCommandWindow),
		workspace.SavedPart[logs.Saved](70, 130, captureLogWindow, installLogWindow, encodeLogWindow, decodeLogWindow),
		workspace.SavedPart[operations.SavedHistory](80, 120, captureOperationsWindow, installOperationsWindow, encodeOperationsWindow, decodeOperationsWindow),
		workspace.SavedPart[updates.SavedPanel](90, 60, captureUpdatesWindow, installUpdatesWindow, encodeUpdatesWindow, decodeUpdatesWindow),
		workspace.SavedPart[settings.SavedSettings](100, 110, captureSettingsWindow, installSettingsWindow, encodeSettingsWindow, decodeSettingsWindow),
		workspace.SavedPart[catalog.SavedCatalog](110, 90, captureCatalogWindow, installCatalogWindow, encodeCatalogWindow, decodeCatalogWindow),
		workspace.SavedPart[navigator.SavedPanel](5, 70, captureNavigatorWindow, installNavigatorWindow, encodeNavigatorWindow, decodeNavigatorWindow),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("LibraryWindow", 120, 20, captureLibraryWindow, installLibraryWindow, encodeLibraryWindow, decodeLibraryWindow),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("DefinitionDrafts", 130, 30, captureDefinitionDrafts, installDefinitionDrafts, encodeDefinitionDrafts, decodeDefinitionDrafts),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("SequenceProgress", 140, 40, captureSequenceProgress, installSequenceProgress, encodeSequenceProgress, decodeSequenceProgress),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("LegacyDefinitionFocus", 0, 50, nil, installLegacyDefinitionFocus, nil, nil),
		workspace.Coordinate[App, savedPanels, workspacesnapshot.AppSavedPanels]("ConsumedPanels", 0, 65, nil, installConsumedPanels, nil, nil),
	)
	parts.Complete()
	return tables
}
