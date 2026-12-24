// Package commandaudit inventories source boundaries without loading the app,
// running commands, or opening repositories. Its review gate is deliberately
// conservative: a changed interaction needs review, not automatic approval.
package commandaudit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/appsource"
)

type Function struct {
	Key      string   `json:"key"`
	Line     int      `json:"line"`
	Digest   string   `json:"digest"`
	Boundary string   `json:"boundary"`
	Calls    []string `json:"calls,omitempty"`
	Writes   []string `json:"writes,omitempty"`
	Commands []string `json:"commands,omitempty"`
}

type Command struct {
	Availability string `json:"availability,omitempty"`
	State        string `json:"state,omitempty"`
	Result       string `json:"result,omitempty"`
	Handler      string `json:"handler,omitempty"`
	Admission    string `json:"admission,omitempty"`
	Undo         string `json:"undo,omitempty"`
	ID           string `json:"id"`
	Title        string `json:"title"`
	File         string `json:"file"`
	Line         int    `json:"line"`
}

type Report struct {
	Version    int        `json:"version"`
	Functions  []Function `json:"functions"`
	Commands   []Command  `json:"commands"`
	Violations []string   `json:"violations,omitempty"`
}

type Review struct {
	Digest string `json:"digest"`
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

type CommandReview struct {
	Availability string `json:"availability,omitempty"`
	State        string `json:"state,omitempty"`
	Result       string `json:"result,omitempty"`
	Handler      string `json:"handler,omitempty"`
	Admission    string `json:"admission,omitempty"`
	Undo         string `json:"undo,omitempty"`
	Route        string `json:"route"`
	Reason       string `json:"reason"`
}

type Policy struct {
	Version   int                      `json:"version"`
	Functions map[string]Review        `json:"functions"`
	Commands  map[string]CommandReview `json:"commands"`
}

// FindRoot uses the working tree, not compiled debug paths, so tests also work
// when -trimpath removes the absolute source path from runtime.Caller.
func FindRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if module, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
			app, appErr := os.Stat(filepath.Join(dir, "internal/app"))
			if strings.HasPrefix(strings.TrimSpace(string(module)), "module xggit\n") && appErr == nil && app.IsDir() {
				return dir, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("xggit source root not found from %s", start)
		}
		dir = parent
	}
}

// These implementation functions are part of the review surface too. A change
// to dispatch/registration must not silently invalidate a reviewed route list.
var executionAnchors = map[string]bool{
	"*App.pageMountScene": true, "*App.commandOwnerPageByID": true,
	"commandDefinitionAt": true, "builtinCommandExists": true, "localizeCommandParameters": true, "UICommands": true, "commandSuggestions": true, "validateDefinition": true, "definitionCommandSchema": true,
	"commandObservation.count": true, "commandObservation.choice": true, "builtinCommandSpec": true, "collectNavigatorSources": true,
	"historyProjection": true, "restoreHistoryWindow": true, "revealCommit": true,
	"*App.executeCLIUI": true, "*App.cliUIState": true, "*App.cliUIFind": true, "*App.cliUIFindView": true,
	"*App.cliFindGuard": true, "*page.cliHistoryFindToken": true, "*page.historyBackgroundGeneration": true, "*page.backgroundPlan": true, "*historyEnrichment.failed": true,
	"*App.cliShowAvailability": true, "*App.cliMarkSetAvailability": true, "*App.cliShow": true, "*App.cliMark": true,
	"*App.cliUIFindAvailability": true, "*App.cliListSearchInputPending": true, "*page.historyFindPlan": true, "*App.prepareTodoFind": true,
	"*page.historyFilter": true, "*page.historySourcePending": true, "*page.sourceRefreshing": true, "historyFilterState.checkEdit": true, "retryQueryDisabled": true, "cliBackground": true, "*App.shellProgress": true,
	"*App.cliHistoryCommand": true, "cliHistorySearch": true, "*App.cliSearchResponse": true, "historySearchState": true, "*App.historySearchBar": true,
	"validateHistoryTermEdit": true, "filterTermChange": true, "editEffectiveTerms": true, "applyTermEdit": true,
	"fieldsForTermEdit": true, "*App.readingPresentationFormField": true, "replacementTerm": true,
	"changeTerms": true, "changeGroup": true, "appendHistoryTerms": true, "historyFindDraftTerms": true, "remapFindEdit": true,
	"*page.historyLocate": true, "*page.completeLocate": true, "historyLocateState.checkAction": true, "historyLocateState.canStep": true, "*page.canStepHistoryFind": true,
	"*page.historyLocateAction": true, "*page.planLocateMove": true, "*page.applyLocateMove": true, "*page.clearFindReveal": true, "*page.revealFindHit": true,
	"*page.ownsLocateScan": true, "*page.invalidateLocateIndex": true, "*page.ensureLocateScan": true, "*page.dropLocateMove": true, "*App.readFindPreview": true, "*App.readFindTarget": true,
	"resolveFindTerms": true, "*page.findInHistoryList": true, "historyFindCache.position": true, "*historyLocateResult.position": true, "listFindOffset": true,
	"startExternalMonitor": true, "maintainExternalReads": true, "installExternalObservation": true, "externalCommandPending": true, "readExternalPage": true, "externalPageKey": true, "externalWorkingPage": true, "externalHistoryBoundary": true, "repositoryFreshness": true, "repositoryLabels": true,
	"stageUndo": true, "installedFilterState": true, "prepareClosedPageUndo": true,
	"trackingUpstreams": true, "visibleCommitBadges": true, "commitRowBadges": true, "visitCommitBadges": true, "sortCommitBadges": true,
	"beginWorkspaceFrame": true, "formDefinition": true, "commandFormDisabled": true, "commandValuesFor": true, "revealGraphLane": true, "sidebarEffectiveCursor": true, "pageSidebarState": true, "sidebarRowKey": true, "sidebarCursorIndex": true, "sidebarKeyMatches": true,
	"applyWorkspace": true, "applyPageInputs": true, "applyRestoredPageInputs": true, "awaitRestore": true, "awaitBlame": true, "showBlame": true, "restoreResultSelection": true,
	"startSequencePlan": true, "resolveMessageOpen": true,
	"messageIntent": true, "loadMessageIntent": true, "readHistoryMetadata": true, "historyRowForMetadata": true, "preparePageCreation": true, "readComparisonCommitPair": true,
	"fileSelectionGuard": true, "restoreSession": true, "isWorktreeMain": true, "installWorktreeMain": true, "installSourcePages": true, "worktreeMain": true, "updateWorktreeRepository": true, "installRepositoryOrder": true, "installSessionState": true, "preserveMergedReading": true, "selectRepository": true, "applyVisit": true, "navigationReadVisible": true, "panelNavigationReady": true,
	"selectBlameOrigin": true, "*blameOrigin.shownBy": true, "opensFromBlame": true, "*page.savedSearchText": true, "*page.savedInputs": true, "*page.nameTag": true,
	"preparePageOpen": true, "pageOpenPlan.install": true, "tagHost.Source": true, "tagHost.Object": true, "tagHost.Find": true, "tagHost.Create": true, "tagHost.Leave": true, "tagHost.Open": true, "tagHost.Read": true, "tagPage.Target": true, "tagPage.Guard": true, "newTagHost": true, "resolveSidebarTag": true, "opensTag": true, "*page.shownTag": true, "*page.showTag": true, "tagUIState": true, "publishHistoryLocation": true,
	"addPage": true, "addReadingPage": true, "matchingReadingPage": true, "findReadingPage": true, "sameReadingTarget": true, "readingPending": true, "readingJob": true, "whenReadingReady": true, "reuseCommentPage": true, "matchesCommentContent": true, "installReadingComment": true, "activateRecentReader": true, "prepareDetailRead": true, "readCLIShow": true, "openPreparedReading": true, "activateReadingTarget": true, "planReadingPosition": true, "readingPosition.install": true, "matchesReadingContent": true, "installCLIShow": true, "revealCLILine": true, "activateLifecyclePage": true, "rebuildRecentTypedPage": true,
	"taskOwnerAllowed": true, "locationCommitTask": true, "stepHistory": true,
	"reconcileHistoryScan": true, "scheduleHistoryWake": true, "stopHistoryWake": true, "advanceHistoryScan": true,
	"newMarkdownTOC": true, "selectPanelCommand": true, "newPage": true, "resolveSearchLocation": true, "submitFileFilter": true, "applyHistoryLocation": true, "identitySearch": true, "applyIdentitySearch": true, "prepareIdentitySearch": true, "openMatchedFile": true, "applyPageCreation": true, "captureSequenceContext": true, "finishSequenceFrame": true, "executeSequenceLeaf": true, "applyHistorySelection": true, "stepVisit": true, "selectedSearchTab": true, "selectedHistoryTab": true, "working": true, "replaySearch": true, "refreshPage": true, "filePage": true, "stashPage": true, "operationRecordSummary": true,
	"sidebarAllCollapsed": true, "sidebarDirectoriesState": true, "resolveFileDirectoryExpansion": true, "buildSidebarRows": true, "sideRows": true, "sidebarRowsSnapshot": true, "sidebarContainerRows": true, "sidebarProjectionToken": true, "sidebarInteractionValue": true, "sidebarRowsView.closed": true, "sidebarRowsView.active": true, "resolveSidebarInteraction": true, "sidebarInteractionGuard": true, "newSidebarInteractionExecution": true, "applySidebarInteraction": true, "addUnavailable": true, "validateSidebarNavigation": true,
	"sortedRefs": true, "referenceSortRule": true, "*sidebarRefOrder.matches": true, "*sidebarRefOrder.matchingFavorites": true, "sidebarTokenForRows": true,
	"persistPrefs": true, "preferenceData": true, "writePreferenceData": true, "loadWorkspace": true, "checkpoint": true, "persistUndoFavorite": true, "*Store.pairedPath": true, "*Store.PreparePairedSnapshot": true, "*Store.HasPairedSnapshot": true, "*Store.ClearPairedSnapshot": true, "*Store.clearPairedSnapshot": true, "*Store.RecoverPairedSnapshot": true, "beginQuery": true, "settleQuery": true, "historyMode": true, "undoReady": true, "stopSequence": true, "cloneUndoPayload": true, "sameUndoGroup": true, "undoState": true, "resolveUndoReplay": true, "undoReplayGuard": true, "newUndoReplayExecution": true, "undoReplayTaskGuard": true, "prepareUndoMove": true, "persistUndoPublication": true, "applyUndoReplay": true, "prepareUndoHistoryPublication": true, "installUndoHistoryState": true, "sequenceStepHasEffects": true,
	"loadFiles": true, "rememberDetail": true, "resetFileTreeComponent": true,
	"pageSnapshot":              true,
	"updateCancellationPending": true, "updateCancelToken": true, "prepareUpdateCancelTarget": true, "resolveUpdateCancel": true, "updateCancelValid": true, "updateCancelGuard": true, "lockUpdateCancellation": true, "applyUpdateCancelRequest": true, "releaseUpdateCancel": true,
	"restartPending": true, "restartProjectionToken": true, "restartUIState": true, "restartDisabled": true, "resolveRestart": true, "restartIntentCurrent": true, "restartTaskGuard": true, "publishRestartFact": true, "applyRestart": true, "prepareApplicationClose": true, "beginRestartShutdown": true, "restartSurvivesShutdown": true, "recordRestartWorkspaceRelease": true, "finishRestartAtQuit": true, "settleRestart": true, "releaseRestart": true, "nativeRestartHost.OnQuit": true, "nativeRestartHost.RequestQuit": true, "nativeRestartHost.RequestUpdateRelaunch": true, "swapArmed": true, "awaitRestartStartup": true, "initRestart": true, "finishWorkspaceStartup": true, "startUpdateHealth": true, "updateHealthLifetimeCurrent": true, "releaseUpdateHealth": true, "stopUpdateHealth": true, "installUpdateHealth": true, "nextOpen": true,
	"resolveUpdateRecovery": true, "updateRecoveryValid": true, "updateRecoveryTaskGuard": true, "applyUpdateRecovery": true,
	"resolveUpdateInstall": true, "updateInstallValid": true, "updateInstallTaskGuard": true, "applyUpdateInstall": true, "captureUpdateStateFiles": true,
	"*App.load":       true,
	"applyTaskResult": true, "taskWithExecutor": true,
	"updateReadCommand": true, "updateProjectionToken": true, "resolveUpdateCheck": true, "updateCheckValid": true, "updateCheckTaskGuard": true, "applyUpdateCheck": true, "updateUIState": true, "updateCommandDisabled": true, "initUpdates": true,
	"maintainLocalUpdateInbox": true, "recordUpdateCheck": true, "*Schedule.RecordSuccess": true, "*Schedule.InboxChange": true,
	"titlebarSettingsCommand": true, "titlebarConfiguration": true, "withTitlebarConfiguration": true, "titlebarSettingsToken": true, "resolveTitlebarSettings": true, "applyTitlebarSettings": true, "toolbarUseEffect": true, "coordinateToolbarUse": true, "toolbarCommandIDs": true, "rankedToolbarActions": true, "toolbarActionStates": true, "readingSettings": true,
	"resolveDiagnosticMaintenance": true, "diagnosticMaintenanceSceneCurrent": true, "diagnosticMaintenanceValid": true, "diagnosticMaintenanceTaskGuard": true, "applyDiagnosticMaintenance": true, "failDiagnosticMaintenance": true, "commitDiagnosticMaintenance": true, "installDiagnosticMaintenance": true, "publishDiagnosticMaintenanceRead": true,
	"diagnosticExportOwned": true, "resolveDiagnosticCancel": true, "diagnosticCancelValid": true, "diagnosticCancelToken": true, "commandJobRefs": true, "taskCancelRequest": true, "jobCancelRequest": true, "resolveTaskCancel": true, "resolvePageCancel": true, "taskCancelGuard": true, "taskCancelFact": true, "newTaskCancelExecution": true, "applyTaskCancel": true, "cancelArguments": true, "cancelJobFromUI": true, "cancelTaskFromUI": true,
	"validateDiagnosticTransfer": true, "resolveDiagnosticClipboard": true, "resolveDiagnosticExport": true, "clipboardCommand": true, "CaptureExport": true, "mergeLiveDiagnostics": true, "ExportSnapshot.current": true, "requestArchive": true, "*Store.Archive": true, "snapshotLocked": true, "*Store.Snapshot": true, "ExportSnapshot.Metadata": true, "ExportSnapshot.WriteBundle": true, "MergeEntries": true, "Lines": true, "WriteLine": true, "ExportText": true, "WriteExport": true,
	"cancelUICommands": true, "resolveOperationControl": true, "operationCommandDefinitions": true,
	"diagnosticLifetimeCurrent": true, "releaseDiagnosticLifetime": true, "ownDiagnosticLifetime": true, "scheduleDiagnosticPulse": true, "pulseDiagnosticLifetime": true, "installDiagnosticPulse": true, "startDiagnosticSceneRead": true,
	"diagnosticReadAuxiliary": true, "diagnosticReadTaskGuard": true, "readDiagnosticSnapshot": true, "diagnosticSnapshotFact": true, "applyDiagnosticRead": true, "publishDiagnosticRead": true, "installDiagnosticReadSnapshot": true,
	"diagnosticReadCommand": true, "resolveDiagnosticRead": true, "diagnosticReadValid": true,
	"diagnosticConsoleCommand": true, "diagnosticConsoleState": true, "diagnosticConsoleToken": true, "resolveDiagnosticConsole": true, "applyDiagnosticConsole": true, "installDiagnosticConsole": true, "CloneEntry": true, "diagnosticCommandDefinitions": true, "diagnosticCommandDisabled": true, "validateDiagnosticCommand": true, "snapshotLogView": true, "restoreLogView": true, "resolveDiagnosticDetail": true, "diagnosticUIState": true,
	"publishReadModel": true, "resolveCatalogSourceLifecycle": true, "catalogSourceTaskGuard": true, "applyCatalogSource": true, "acceptCatalogSource": true, "publishCatalogSourceBinding": true, "prepareCatalogSourcePanel": true, "installCatalogSource": true, "coordinateCatalogSource": true,
	"catalogSourceChoiceKey": true, "catalogSourceValid": true, "prepareCatalogSourceInstallation": true, "captureSessionReading": true, "prepareCatalogSourceReading": true, "prepareObservedCatalogSource": true, "startCatalogReload": true, "beginCatalogReloadReading": true, "coordinateCatalogReload": true, "catalogSourceCommand": true, "catalogSourcePageKey": true, "resolveCatalogSource": true, "catalogSourceOwnersValid": true, "sameCatalogDraft": true, "catalogReloadTaskTarget": true, "trackCatalogReloadTask": true, "loadDirectoryTree": true, "catalogWriteTaskGuard": true, "applyCatalogWrite": true, "continueCatalogWrite": true, "catalogReloadTargetValid": true, "installCatalogReload": true, "cloneCatalogPageReading": true, "coordinateCatalogWrite": true, "settleCatalogReloads": true, "loadTag": true, "catalogSourceExecutor": true, "catalogExecutor": true, "catalogWriteCommand": true, "catalogWritePanelKey": true, "resolveCatalogWrite": true, "catalogWriteValid": true, "prepareObservedCatalogWrite": true, "catalogWriteTarget": true, "publishCatalogWrite": true,
	"catalogActivationSourceKey": true, "cloneCatalogReading": true, "prepareCatalogActivation": true, "resolveCatalogActivation": true, "catalogActivationValid": true, "applyCatalogActivation": true, "installCatalogActivation": true, "newRepositorySession": true, "coordinateCatalogActivation": true, "finishCatalogActivation": true, "openConfigured": true,
	"observeCatalogActivationSteering": true, "rememberCommandExecution": true, "commandContentFailure": true,
	"catalogInteractionError": true,
	"catalogClosureCommand":   true, "catalogClosureDisabled": true, "catalogClosureTargets": true, "catalogClosureTarget": true, "resolveCatalogClosure": true, "validateCatalogClosure": true, "applyCatalogClosure": true, "catalogClosureFailure": true,
	"prepareNavigationProjection": true,
	"Catalog.Clone":               true, "cloneSource": true, "*Catalog.observe": true, "*Catalog.recordSourceObservation": true, "*Catalog.RegisterObserved": true, "*Catalog.ImportLegacy": true, "*Catalog.bindSource": true, "*Catalog.BindSource": true, "*Catalog.mergeProvisional": true,
	"sharedProfileCommand": true, "sharedProfileDisabled": true, "sharedProfilePanelKey": true, "sharedProfileKey": true, "sharedProfileFact": true, "resolveSharedProfile": true, "sharedProfileFence": true, "sharedProfileGuard": true, "sharedProfileTaskGuard": true, "newSharedProfileExecution": true, "applySharedProfile": true, "startSharedProfileVerification": true, "commitSharedProfile": true, "publishSharedProfile": true, "retireSharedProfiles": true, "connectionCandidate": true, "executionCandidate": true, "connectionTargetChanged": true,
	"prepareCatalogClosingSnapshot": true, "persistCatalogClosingSnapshot": true, "installCatalogClosingSnapshot": true, "releaseCatalogClosedSessions": true,
	"captureSessions": true, "captureSessionState": true,
	"describeResponse": true, "queryObject": true, "objectUI": true, "submitObject": true, "finishObjectGit": true, "objectApp": true, "objectCollab": true, "planObjectGit": true, "cliAccess": true, "prepareLocalRequest": true, "objectResult": true, "openObjectRef": true, "checkObjectView": true, "cliActorLive": true, "reconcileAutomation": true, "queryAutomation": true,
	"ExecuteUICommand": true, "choose": true, "executeUICommand": true, "applyUICommand": true, "commandDefinitions": true, "buildCommandDefinitions": true, "historySelectionDefinition": true, "resultSelectionDefinition": true, "contentCommandDefinitions": true, "definitionCommandDefinitions": true, "pageCreationDefinitions": true,
	"commandDefinitionInfo": true, "recordCommandPhase": true,
	"prepareHistoryInputs": true, "historyInputSnapshot": true, "historyInputFact": true, "applyHistoryInputs": true, "newSequenceFrame": true,
	"executionResult": true, "snapshot": true, "trackUICommandTask": true, "finishLegacy": true,
	"auxiliaryCommand": true, "readLifecycleCommand": true,
	"pageCreationCommand": true, "readingPresentationCommand": true,
	"workspaceCommand": true, "repositoryPreferenceCommand": true,
	"fileExportCommand": true, "draftCommand": true, "definitionCommand": true,
	"commandLibraryCommand": true, "navigatorInputCommand": true,
	"operationControlCommand": true, "resultSelectionCommand": true,
	"invokeCommand": true, "invokeRawCommand": true, "parseCommandArguments": true, "UICommandResult": true, "hasSelectedHistory": true, "hasSelectedMatch": true, "invokePageCommand": true,
	"executeNavigator": true, "navigatorCommand": true, "navigatorActivation": true,
	"submitNavigator": true, "sideAction": true, "locateUser": true,
	"openUserTag": true, "filesUICommand": true,
	"coordinatePanelClose": true, "userOperation": true,
	"readerCommand": true, "readerMount": true, "resolveReader": true, "applyReaderAction": true, "applyPreparedReaderAction": true, "diagnosticText": true, "diagnosticSectionKey": true, "themeEditorSnapshot": true, "newReaderExecution": true, "applyReader": true, "bindReader": true, "pageReader": true, "readerStates": true,
	"CommitGuard": true, "captureExecutionReceipts": true, "preparePanelCoordination": true, "coordinateCommittedPanels": true, "closeReplayedSearchRecords": true,
	"readingPresentationPlan": true, "applyReadingPresentation": true, "resolveAuxiliary": true, "applyAuxiliary": true, "publishAuxiliary": true,
	"resolveSSHHelp": true, "applySSHHelp": true,
	"repositoryBrowserView": true, "repositoryBrowserProjection": true, "consumeRepositoryBrowser": true,
	"resolveRepositoryBrowse": true, "loadRepositoryBrowser": true, "publishRepositoryBrowser": true,
	"repositoryBrowserOpenRequest": true, "validateRepositoryBrowserOpen": true, "finishRepositoryBrowserSelection": true,
	"recordRepositoryBrowserVisit": true,
	"resolveCatalogBrowser":        true, "resolveCatalogBrowserSelection": true, "catalogBrowserCurrent": true, "catalogBrowserAvailable": true, "repositoryBrowserSelection": true,
	"captureReading": true, "restorePageReading": true, "restoreReadingPreview": true, "setFileIdentity": true, "validDiagramModes": true,
	"applyInputs": true,
	"capturePage": true, "restoreHistoryReading": true,
	"historyState": true, "todoDestination": true, "selectTodoEntry": true,
	"installCollaborationView": true, "savedCollaborationView": true, "restoreCollaborationView": true,
	"diffReadingCommand": true, "diffReadingState": true, "diffReadingIdentity": true,
	"diffReadingPresentation": true, "diffReadingToken": true, "prepareDiffReading": true,
	"applyDiffReading": true, "invokeDiffReading": true,
	"resolveReadLifecycle": true, "newReadLifecycleExecution": true, "validateCommandTarget": true,
	"workspaceFocusIdentity": true, "prepareWorkspaceFocus": true, "applyWorkspaceFocus": true,
	"workspaceFocusKey": true, "keyboardSnapshot": true, "clearPending": true, "cancelKeyboardTransfer": true,
	"commandOutputToken": true, "resolveCommandOutput": true, "commandOutputDocument": true,
	"restoreCommandPanel": true, "snapshotCommandPanel": true, "workspaceSnapshot": true,
	"setCommandPanelResult": true, "UIState": true,
	"panelOpenCommand": true, "panelOpenKey": true, "resolvePanelOpen": true,
	"applyPanelOpen": true, "settingsDraftFor": true, "restorePanels": true,
	"newAuxiliaryExecution": true, "diagnosticCommand": true,
	"panelAux":         true,
	"themeEditCommand": true, "themeEditEnvironment": true, "themePaletteData": true,
	"themeEditFact": true, "themeEditKey": true, "resolveThemeEdit": true, "applyThemeEdit": true,
	"parseThemeColor": true, "cloneTheme": true, "validateCustomTheme": true,
	"visibleThemeRoles": true, "themeColorsDiffer": true,
	"themeEditDisabled": true, "commandDisabled": true, "commandDisabledWith": true, "draftFormState": true, "resolveDraft": true,
	"themeDefaults":    true,
	"themeFileCommand": true, "themeFileDisabled": true, "themeImportIdentity": true,
	"resolveThemeImport": true, "newThemeImportExecution": true, "applyThemeImport": true, "themeImportGuard": true, "commitThemeImport": true, "readThemeFile": true, "resolveThemeExport": true,
	"taskWithOptions": true, "gitTaskResources": true, "runTask": true, "fileTask": true, "completeTask": true, "typedTaskGuard": true,
	"resolveFileExport": true, "newFileExportExecution": true, "applyFileExport": true, "commitFileExport": true, "fileExportGuard": true, "prepareExport": true, "install": true,
	"commandNeedsForm": true, "catalogWriteFormField": true, "panelCommandArguments": true, "resolveNavigatorInput": true,
	"versionFileCommandDefinitions": true, "versionFileCommandDisabled": true, "versionFileDraft": true, "versionFilesUIState": true,
	"versionFileSource": true, "versionFileContext": true, "versionFileDefaultRevision": true, "versionFileCandidate": true, "snapshotVersionFiles": true, "restoreVersionFiles": true,
	"versionFilesStateCommand": true, "versionFilesFact": true, "versionFilesDataFact": true, "versionFilesToken": true, "versionFilesIdentity": true, "resolveVersionFilesState": true, "applyVersionFilesState": true,
	"resolveVersionFilesLoad": true, "versionFilesLoadGuard": true, "applyVersionFilesLoad": true, "commitVersionFilesLoad": true, "prepareVersionFilesSnapshot": true,
	"resolveFixedFileNavigation": true, "resolveVersionFileActivation": true, "fixedFileFence": true, "fixedFileReadGuard": true, "applyFixedFileNavigation": true, "publishFixedFileNavigation": true,
	"coordinateVersionFilesContext": true, "retireVersionFileActivations": true, "coordinateFixedFileRestore": true,
	"readLifecycleGuard": true, "applyReadLifecycle": true, "readIndexedHistory": true, "fixedFileRevision": true, "validateReadingPath": true, "consumeNavigationReceipt": true, "navigationRebuildOnly": true,
	"openRecentPage": true,
	"behaviorOf":     true, "historyBehavior": true, "historyReady": true, "historySettled": true, "detailSettled": true, "searchReady": true, "primaryCompleted": true, "blameShown": true, "hasTag": true, "todoSettled": true, "refreshHistoryPage": true, "refreshTagPage": true, "refreshBlamePage": true, "refreshArtifactPage": true, "refreshSearchPage": true, "refreshDetailPage": true, "refreshTodoPage": true,
	"primaryPageReady": true, "beginCachedFixedFileRestore": true, "retireFixedFileSource": true, "publishPageBody": true, "moveVersionFile": true, "restorePage": true,
	"executionConfigurationCommand": true, "executionConfigurationDisabled": true, "executionConfigurationFact": true, "executionConfigurationKey": true, "resolveExecutionConfiguration": true, "executionConfigurationGuard": true, "executionConfigurationFence": true, "newExecutionConfigurationExecution": true, "applyExecutionConfiguration": true, "executionConfigurationFailure": true, "publishExecutionConfiguration": true, "commitExecutionConfiguration": true, "retireExecutionConfiguration": true, "verifyStartupGit": true, "gitUIState": true, "catalogExecutionFact": true, "SetApplicationGit": true,
	"catalogPanelCommand": true, "catalogPanelDisabled": true, "catalogPanelKey": true, "catalogPanelToken": true, "cloneCatalogDrafts": true, "cloneProfileDrafts": true, "catalogPanelFact": true, "resolveCatalogPanel": true, "applyCatalogPanel": true, "installCatalogPanelPlan": true, "releaseCatalogPanelTask": true, "installCatalogInputRenames": true, "installCatalogPanelSnapshot": true, "catalogPanelSnapshot": true, "catalogUIState": true, "catalogEntriesFor": true, "catalogEntries": true, "catalogHomeEntries": true, "catalogCall": true, "catalogCommand": true, "profileCommand": true, "validateCatalogCommand": true, "validateProfileCommand": true, "catalogCommandDefinitions": true, "profileCommandDefinitions": true, "resolveCatalogDraft": true, "resolveProfileDraft": true,
	"saveCatalogDraft": true, "commandFormDefaults": true, "catalogDraftValue": true, "profileDraftValue": true, "catalogDraftKey": true, "initialCatalogDraft": true, "initialProfileDraft": true, "catalogDraftFor": true, "profileDraftFor": true,
}

var eventMethods = map[string]bool{
	"Clicked": true, "DoubleClicked": true, "Chosen": true,
	"Changed": true, "Submitted": true, "Shortcut": true,
	"OnClick": true, "OnShortcut": true, "OnKey": true,
	"OnOpenFiles": true, "OnClose": true, "OnInput": true,
	"OnDrop": true, "OnEvent": true,
	"OnSubmit": true, "HandleInput": true,
}

func rendered(fset *token.FileSet, n ast.Node) string {
	var b bytes.Buffer
	_ = format.Node(&b, fset, n)
	return b.String()
}

// FunctionName is the function part of a review key.
func FunctionName(fset *token.FileSet, fn *ast.FuncDecl) string {
	if fn.Recv == nil {
		return fn.Name.Name
	}
	return rendered(fset, fn.Recv.List[0].Type) + "." + fn.Name.Name
}

// Digest identifies the reviewed text of a function. Positional whitespace is
// stripped by a second parse: moving a function must not require re-approval.
func Digest(fset *token.FileSet, fn *ast.FuncDecl) (string, error) {
	cleanSet := token.NewFileSet()
	clean, err := parser.ParseFile(cleanSet, "function.go", "package app\n"+rendered(fset, fn), 0)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(rendered(cleanSet, clean)))), nil
}

func literal(e ast.Expr) string {
	if v, ok := e.(*ast.BasicLit); ok && v.Kind == token.STRING {
		s, _ := strconv.Unquote(v.Value)
		return s
	}
	return ""
}

func callName(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return callName(v.X) + "." + v.Sel.Name
	case *ast.CallExpr:
		return callName(v.Fun) + "()"
	default:
		return "(...)"
	}
}

func sorted(set map[string]bool) []string {
	var values []string
	for s := range set {
		values = append(values, s)
	}
	slices.Sort(values)
	return values
}

// Pure state planners expose concrete local data, never an implicit interface
// (any/error), foreign capability type, or generic authority parameter. Error
// results are allowed separately; accepting an error can call arbitrary Error().
func pureDataType(t ast.Expr) bool {
	switch v := t.(type) {
	case *ast.Ident:
		return v.Name != "any" && v.Name != "error"
	case *ast.ArrayType:
		return pureDataType(v.Elt)
	case *ast.Ellipsis:
		return pureDataType(v.Elt)
	case *ast.MapType:
		return pureDataType(v.Key) && pureDataType(v.Value)
	case *ast.StructType:
		for _, f := range v.Fields.List {
			if !pureDataType(f.Type) {
				return false
			}
		}
		return true
	case *ast.ParenExpr:
		return pureDataType(v.X)
	}
	return false
}

// fileListDataType also admits the two saved-page groups that a file list value
// reads and writes. They are plain stored fields without behavior.
func fileListDataType(t ast.Expr) bool {
	if sel, ok := t.(*ast.SelectorExpr); ok {
		id, ok := sel.X.(*ast.Ident)
		return ok && id.Name == "workspacesnapshot" && slices.Contains([]string{"AppFilesLayout", "AppFilesOrder"}, sel.Sel.Name)
	}
	return pureDataType(t)
}

// Read preparation may receive the command's context and frozen repository
// read handles. It must not receive arbitrary callbacks, UI/app authority, or
// an implicit interface hidden in otherwise data-only request/result fields.
func repositoryReadType(t ast.Expr, contextParameter bool) bool {
	switch v := t.(type) {
	case *ast.Ident:
		return v.Name != "any" && v.Name != "error"
	case *ast.SelectorExpr:
		pkg, ok := v.X.(*ast.Ident)
		if !ok {
			return false
		}
		if pkg.Name == "context" {
			return contextParameter && v.Sel.Name == "Context"
		}
		return pkg.Name == "gitread" && slices.Contains([]string{"Repo", "HistoryIndex", "Query", "Commit", "Comparison", "BlameLine", "Ref", "Worktree", "HistoryFilter", "HistoryTerm"}, v.Sel.Name) || pkg.Name == "graph" && v.Sel.Name == "Layout"
	case *ast.StarExpr:
		x, ok := v.X.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		pkg, ok := x.X.(*ast.Ident)
		return ok && pkg.Name == "gitread" && (x.Sel.Name == "Repo" || x.Sel.Name == "HistoryIndex")
	case *ast.ArrayType:
		return repositoryReadType(v.Elt, false)
	case *ast.Ellipsis:
		return repositoryReadType(v.Elt, contextParameter)
	case *ast.MapType:
		return repositoryReadType(v.Key, false) && repositoryReadType(v.Value, false)
	case *ast.StructType:
		for _, field := range v.Fields.List {
			if !repositoryReadType(field.Type, false) {
				return false
			}
		}
		return true
	case *ast.ParenExpr:
		return repositoryReadType(v.X, contextParameter)
	}
	return false
}

// The branch cache shares storage across repository sessions. A previous
// window may borrow just the concrete, immutable commit positions. Keep
// each exception local to its declaration, without callback fields.
func historyStorageType(rel string, spec *ast.TypeSpec) bool {
	if spec.TypeParams != nil || spec.Assign.IsValid() {
		return false
	}
	var fields []string
	switch rel + ":" + spec.Name.Name {
	case "internal/historyread/window.go:PreviousWindow":
		fields = []string{"Commits []gitread.Commit", "Positions graph.CommitIndex"}
	case "internal/historyread/branch_cache.go:BranchBudget":
		fields = []string{"mu sync.Mutex", "entries []branchWindow"}
	case "internal/historyread/branch_cache.go:BranchWindows":
		fields = []string{"shared *BranchBudget", "local BranchBudget", "closed bool"}
	case "internal/historyread/branch_cache.go:branchWindow":
		// The immutable summary payload is private to this cache entry.
		// It must not become a general reader parameter or result.
		fields = []string{"owner *BranchWindows", "repo *gitread.Repo", "stamp string", "result WindowResult", "packed *gitread.PackedSummaries", "bytes int"}
	default:
		return false
	}
	body, ok := spec.Type.(*ast.StructType)
	if !ok || len(body.Fields.List) != len(fields) {
		return false
	}
	for i, field := range body.Fields.List {
		if len(field.Names) != 1 || field.Names[0].Name+" "+nodePublicationText(field.Type) != fields[i] {
			return false
		}
	}
	return true
}

func branchCacheResult(fn *ast.FuncDecl, result ast.Expr) bool {
	if fn.Recv.NumFields() != 1 || fn.Type.Params.NumFields() != 0 || fn.Type.Results.NumFields() != 1 {
		return false
	}
	receiver := nodePublicationText(fn.Recv.List[0].Type)
	return receiver == "*BranchBudget" && fn.Name.Name == "NewSession" && nodePublicationText(result) == "*BranchWindows" ||
		receiver == "*BranchWindows" && fn.Name.Name == "budget" && nodePublicationText(result) == "*BranchBudget"
}

func kernelSource(rel string) bool    { return strings.HasPrefix(rel, "internal/cmdkernel/") }
func executionSource(rel string) bool { return strings.HasPrefix(rel, "internal/cmdexec/") }

// application reports whether rel may hold commands, page state or tasks. Rules
// about them follow the code when it moves from the host into its own package.
func application(rel string) bool {
	return appsource.Owns("xggit/" + path.Dir(rel))
}

// Scan is syntax based, not a type checker or a proof of runtime reachability.
// All UI Context/Menu/InputEvent functions (including nested callbacks) and
// recognized event producers are reviewed, even if they only render content.
func Scan(root string) (Report, error) {
	r := Report{Version: 1}
	fset := token.NewFileSet()
	paths, err := filepath.Glob(filepath.Join(root, "internal/app/*.go"))
	if err != nil {
		return r, err
	}
	if len(paths) == 0 {
		return r, fmt.Errorf("no internal/app sources in %s", root)
	}
	dependencyViolations, err := applicationProcessDependencies(root)
	if err != nil {
		return r, err
	}
	r.Violations = append(r.Violations, dependencyViolations...)
	names, err := reservedPackageNames(root)
	if err != nil {
		return r, err
	}
	r.Violations = append(r.Violations, names...)

	for _, valueRoot := range []string{"internal/cmdkernel", "internal/cmdexec", "internal/feature", "internal/stdwidgets", "internal/stdreader", "internal/managementui", "internal/collaborationview", "internal/collaborationui", "internal/detailread", "internal/viewui", "internal/viewstate", "internal/previewresource", "internal/previewexec", "internal/markdownui", "internal/markdownview", "internal/activityui", "internal/activityview", "internal/settingsui", "internal/settingsview", "internal/connectionui", "internal/connectionview", "internal/logui", "internal/logview", "internal/themeui", "internal/themeview", "internal/operationsui", "internal/operationsview", "internal/updatesui", "internal/updatesview", "internal/commandui", "internal/commandview", "internal/navigationui", "internal/navigationview", "internal/navigationcommand", "internal/historyui", "internal/historyrow", "internal/historyview", "internal/historycommand", "internal/filetreeui", "internal/filetreeview", "internal/filetreecommand", "internal/filebodyview", "internal/filebodyui", "internal/filereading", "internal/readingcontrol", "internal/blameui", "internal/blameview", "internal/blameread", "internal/searchui", "internal/searchview", "internal/searchcommand", "internal/searchread", "internal/pageui", "internal/pageview", "internal/detailui", "internal/detailview", "internal/shellui", "internal/shellview", "internal/keyboardui", "internal/keyboardview", "internal/keyboardcommand"} {
		if err := filepath.WalkDir(filepath.Join(root, valueRoot), func(path string, entry os.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if !entry.IsDir() && strings.HasSuffix(path, ".go") {
				paths = append(paths, path)
			}
			return nil
		}); err != nil {
			return r, err
		}
	}

	domainPaths, err := filepath.Glob(filepath.Join(root, "internal/diffreading/*.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, domainPaths...)
	themePaths, err := filepath.Glob(filepath.Join(root, "internal/themeedit/*.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, themePaths...)
	for _, domain := range []string{"operation", "sidebarstate", "titlebar", "versionfiles", "fuzzymatch", "repopath", "historyread", "repocatalog", "catalogstate", "logconsole", "filelist", "readwait", "blamestate", "readtarget"} {
		more, err := filepath.Glob(filepath.Join(root, "internal", domain, "*.go"))
		if err != nil {
			return r, err
		}
		paths = append(paths, more...)
	}
	detailPaths, err := filepath.Glob(filepath.Join(root, "internal/diagnostic/detail.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, detailPaths...)
	logExportPaths, err := filepath.Glob(filepath.Join(root, "internal/diagnostic/export*.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, logExportPaths...)
	storePaths, err := filepath.Glob(filepath.Join(root, "internal/diagnostic/store.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, storePaths...)
	diskPaths, err := filepath.Glob(filepath.Join(root, "internal/diagnostic/disk.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, diskPaths...)
	for _, pattern := range []string{"internal/diagnostic/maintenance*.go", "internal/diagnostic/retention.go", "internal/gitread/diagnostics.go"} {
		more, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			return r, err
		}
		paths = append(paths, more...)
	}
	for _, pattern := range []string{"internal/selfupdate/*.go", "internal/updatecheck/*.go", "internal/updatecontrol/*.go", "internal/updateexec/*.go", "internal/appexec/*.go", "internal/sessionstate/*.go", "internal/workspacesnapshot/*.go"} {
		more, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			return r, err
		}
		paths = append(paths, more...)
	}
	ids := map[string]bool{}
	_, registryErr := os.Stat(filepath.Join(root, "internal/app/command_registry.go"))
	registeredCatalog := registryErr == nil
	hasNavigationImport := false
	implementedHandlers := map[string]bool{}
	var registrationDecls []ast.Decl
	handlerValues := map[string]string{}
	admissionValues := map[string]string{}
	undoValues := map[string]string{}
	availabilityValues, stateValues, resultValues := map[string]string{}, map[string]string{}, map[string]string{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return r, err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		themeDomain := strings.HasPrefix(rel, "internal/themeedit/")
		fileDomain := strings.HasPrefix(rel, "internal/versionfiles/")
		fuzzyDomain := strings.HasPrefix(rel, "internal/fuzzymatch/")
		pathDomain := strings.HasPrefix(rel, "internal/repopath/")
		processSource(&r, rel, file)
		undoSource(&r, rel, file)
		updateCheckSource(&r, rel, file)
		updateControlSource(&r, rel, file)
		updateControlUse(&r, rel, file)
		sidebarSource(&r, rel, file)
		retiredDispatchSource(&r, rel, file)
		registrySource(&r, rel, file)
		standardAdapterSource(&r, rel, file)
		uiValueSource(&r, rel, file)
		appUIHostSource(&r, rel, file)
		workspaceResultSource(&r, rel, file)
		if application(rel) && !hasNavigationImport {
			for _, imp := range file.Imports {
				if literal(imp.Path) == navigationPackage {
					hasNavigationImport = true
					break
				}
			}
		}
		auxiliaryPublicationSource(&r, rel, file)
		taskOwnershipSource(&r, rel, file)
		repositorySnapshotSource(&r, rel, file)
		pageRestoreSource(&r, rel, file)
		previewResourceSource(&r, rel, file)
		markdownUISource(&r, rel, file)
		activityUISource(&r, rel, file)
		settingsUISource(&r, rel, file)
		managementUISource(&r, rel, file)
		connectionUISource(&r, rel, file)
		logUISource(&r, rel, file)
		logReadingSource(&r, rel, file)
		themeUISource(&r, rel, file)
		operationsUISource(&r, rel, file)
		updatesUISource(&r, rel, file)
		commandUISource(&r, rel, file)
		commandReadingSource(&r, rel, file)
		navigationUISource(&r, rel, file)
		historyUISource(&r, rel, file)
		historyRowSource(&r, rel, file)
		fileTreeUISource(&r, rel, file)
		fileBodyDocumentSource(&r, rel, file)
		fileBodyUISource(&r, rel, file)
		blameUISource(&r, rel, file)
		blameHostSource(&r, rel, file)
		partStateSource(&r, rel, file)
		pageSlotSource(&r, rel, file)
		nativeKeySource(&r, rel, file)
		searchSource(&r, rel, file)
		searchHostSource(&r, rel, file)
		pageUISource(&r, rel, file)
		pageHostSource(&r, rel, file)
		pageReadSource(&r, rel, file)
		collaborationUISource(&r, rel, file)
		detailUISource(&r, rel, file)
		detailHostSource(&r, rel, file)
		shellUISource(&r, rel, file)
		shellHostSource(&r, rel, file)
		keyboardSource(&r, rel, file)
		keyboardHostSource(&r, rel, file)
		fileBodyDomainSource(&r, rel, file)
		fileBodyHostSource(&r, rel, file)
		historyHostSource(&r, rel, file)
		fileTreeHostSource(&r, rel, file)
		readingMountSource(&r, rel, file)
		focusComponentSource(&r, rel, file)
		sshOpenCompletionSource(&r, rel, file)
		if strings.HasPrefix(rel, "internal/workspacesnapshot/") {
			for _, imp := range file.Imports {
				if literal(imp.Path) != "time" {
					r.Violations = append(r.Violations, "workspace wire schema imports runtime authority: "+rel+":"+literal(imp.Path))
				}
			}
		}
		if application(rel) {
			registrationDecls = append(registrationDecls, file.Decls...)
		}
		if application(rel) {
			collectRegisteredValues(availabilityValues, rel, file, "AvailabilityID")
			collectRegisteredValues(stateValues, rel, file, "StateID")
			collectRegisteredValues(resultValues, rel, file, "ResultID")
			collectRegisteredValues(admissionValues, rel, file, "Admission")
			for _, c := range featureCommands(&r, rel, file, func(p token.Pos) int { return fset.Position(p).Line }) {
				if ids[c.ID] {
					return r, fmt.Errorf("duplicate feature command %s", c.ID)
				}
				ids[c.ID] = true
				r.Commands = append(r.Commands, c)
			}
			for _, name := range featureBindings(&r, rel, file) {
				implementedHandlers[name], handlerValues[name] = true, "feature"
			}
		}
		if rel == "internal/app/command_registry.go" {
			collectRegisteredValues(handlerValues, rel, file, "commandHandler")
			collectRegisteredValues(undoValues, rel, file, "commandUndo")
		}
		updateIOPackage := strings.HasPrefix(rel, "internal/updateexec/") || strings.HasPrefix(rel, "internal/selfupdate/") || strings.HasPrefix(rel, "internal/appexec/")
		if updateIOPackage {
			for _, imp := range file.Imports {
				if path := literal(imp.Path); path == "github.com/egoist/mygo/ui" || appsource.Owns(path) {
					r.Violations = append(r.Violations, "update execution package imports UI authority: "+rel)
				}
			}
			for _, decl := range file.Decls {
				if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.TYPE {
					for _, spec := range gen.Specs {
						t := spec.(*ast.TypeSpec)
						if slices.Contains([]string{"Summary", "Metadata", "Transaction", "InstallOutcome", "RecoveryMetadata", "RevealResult", "LaunchResult"}, t.Name.Name) {
							st, ok := t.Type.(*ast.StructType)
							if !ok {
								r.Violations = append(r.Violations, "update value DTO hides authority: "+rel)
								continue
							}
							for _, field := range st.Fields.List {
								if t.Name.Name == "InstallOutcome" && len(field.Names) == 1 && field.Names[0].Name == "LastSaved" {
									if id, ok := field.Type.(*ast.Ident); ok && id.Name == "Transaction" {
										continue
									}
								}
								if t.Name.Name == "Transaction" && len(field.Names) == 1 && field.Names[0].Name == "Created" {
									if sel, ok := field.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Time" {
										if id, ok := sel.X.(*ast.Ident); ok {
											valid := false
											for _, imp := range file.Imports {
												if literal(imp.Path) == "time" {
													alias := "time"
													if imp.Name != nil {
														alias = imp.Name.Name
													}
													valid = alias == id.Name
												}
											}
											if valid {
												continue
											}
										}
									}
								}
								id, ok := field.Type.(*ast.Ident)
								if !ok || !slices.Contains([]string{"string", "bool", "int", "int64", "uint64", "uint32"}, id.Name) {
									r.Violations = append(r.Violations, "update value DTO leaks shared authority: "+rel+":"+t.Name.Name)
								}
							}
						}
					}
				}
			}
		}
		readDomain := strings.HasPrefix(rel, "internal/historyread/")
		catalogDomain := strings.HasPrefix(rel, "internal/catalogstate/")
		catalogDataPlanner := rel == "internal/repocatalog/execution_targets.go" || rel == "internal/repocatalog/order_plan.go"
		listDomain := strings.HasPrefix(rel, "internal/filelist/")
		pureDomain := listDomain || strings.HasPrefix(rel, "internal/sidebarstate/") || strings.HasPrefix(rel, "internal/titlebar/") || strings.HasPrefix(rel, "internal/logconsole/") || catalogDataPlanner || catalogDomain || strings.HasPrefix(rel, "internal/diffreading/") || themeDomain || fileDomain || fuzzyDomain || pathDomain
		if pureDomain {
			dataType := pureDataType
			if listDomain {
				dataType = fileListDataType
			}
			// This domain accepts detached data only: neither imported authority
			// nor callback/interface/pointer capabilities can smuggle an App,
			// executor or shared mutable owner into the reading planner.
			allowed := map[string]bool{"fmt": true, "slices": true, "sort": true, "strconv": true}
			if strings.HasPrefix(rel, "internal/sidebarstate/") {
				allowed["maps"] = true
			}
			if themeDomain {
				allowed["maps"], allowed["strings"] = true, true
				allowed["bytes"], allowed["encoding/json"], allowed["io"] = true, true, true
			}
			if fileDomain {
				for _, name := range []string{"crypto/sha256", "encoding/json", "strings", "xggit/internal/fuzzymatch", "xggit/internal/repopath"} {
					allowed[name] = true
				}
			}
			if listDomain {
				allowed["encoding/json"], allowed["xggit/internal/workspacesnapshot"] = true, true
			}
			if fuzzyDomain {
				allowed["strings"], allowed["unicode"] = true, true
			}
			if catalogDomain || catalogDataPlanner {
				allowed["strings"] = true
			}
			if pathDomain {
				allowed["path"], allowed["strings"] = true, true
			}
			for _, imp := range file.Imports {
				if imp.Name != nil && imp.Name.Name == "." {
					r.Violations = append(r.Violations, "state domain dot import hides authority type: "+rel)
				}
				if !allowed[literal(imp.Path)] {
					r.Violations = append(r.Violations, "reading domain imports authority: "+rel+":"+literal(imp.Path))
				}
			}
			for _, decl := range file.Decls {
				if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
					r.Violations = append(r.Violations, "pure state domain declares mutable global: "+rel)
				}
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if spec, ok := n.(*ast.TypeSpec); ok {
					if !pureDataType(spec.Type) || spec.TypeParams != nil {
						r.Violations = append(r.Violations, "state domain type hides writable authority: "+rel)
					}
					switch spec.Type.(type) {
					case *ast.FuncType, *ast.InterfaceType, *ast.ChanType, *ast.StarExpr:
						r.Violations = append(r.Violations, "state domain declares writable capability alias: "+rel)
					}
				}
				if signature, ok := n.(*ast.FuncType); ok {
					if signature.TypeParams != nil {
						r.Violations = append(r.Violations, "state domain generic parameter hides authority: "+rel)
					}
					if signature.Params != nil {
						for _, p := range signature.Params.List {
							if !dataType(p.Type) {
								r.Violations = append(r.Violations, "state domain accepts indirect authority: "+rel)
							}
						}
					}
					if signature.Results != nil {
						for _, p := range signature.Results.List {
							id, plainError := p.Type.(*ast.Ident)
							if plainError && id.Name == "error" {
								continue
							}
							if !dataType(p.Type) {
								r.Violations = append(r.Violations, "state domain returns indirect authority: "+rel)
							}
						}
					}
				}
				field, ok := n.(*ast.Field)
				if !ok {
					return true
				}
				ast.Inspect(field.Type, func(n ast.Node) bool {
					switch n.(type) {
					case *ast.FuncType, *ast.InterfaceType, *ast.ChanType, *ast.StarExpr:
						r.Violations = append(r.Violations, "reading domain accepts writable capability: "+rel)
					}
					return true
				})
				return true
			})
		}
		if readDomain {
			branchCache := rel == "internal/historyread/branch_cache.go"
			allowed := map[string]bool{"context": true, "encoding/hex": true, "fmt": true, "slices": true, "strconv": true, "strings": true, "xggit/internal/gitread": true, "xggit/internal/graph": true, "xggit/internal/repopath": true}
			if branchCache {
				allowed["sync"] = true
			}
			for _, imp := range file.Imports {
				if imp.Name != nil || !allowed[literal(imp.Path)] {
					r.Violations = append(r.Violations, "repository reader imports unsupported authority: "+rel+":"+literal(imp.Path))
				}
			}
			for _, decl := range file.Decls {
				if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
					r.Violations = append(r.Violations, "repository reader retains mutable global: "+rel)
				}
				if fn, ok := decl.(*ast.FuncDecl); ok {
					if fn.Type.TypeParams != nil {
						r.Violations = append(r.Violations, "repository reader accepts generic authority: "+rel)
					}
					if fn.Type.Params != nil {
						for _, p := range fn.Type.Params.List {
							if !repositoryReadType(p.Type, true) {
								r.Violations = append(r.Violations, "repository reader accepts unsupported authority: "+rel)
							}
						}
					}
					if fn.Type.Results != nil {
						for _, p := range fn.Type.Results.List {
							if id, ok := p.Type.(*ast.Ident); ok && id.Name == "error" {
								continue
							}
							pendingWindow := (rel == "internal/historyread/first_window.go" && fn.Name.Name == "First" || rel == "internal/historyread/message_window.go" && fn.Name.Name == "firstMessage" ||
								rel == "internal/historyread/summary.go" && (fn.Name.Name == "firstRemote" || fn.Name.Name == "Advance")) && nodePublicationText(p.Type) == "*PendingWindow"
							loadedFilter := rel == "internal/historyread/loaded_filter.go" && fn.Name.Name == "RememberLoadedFilter" && nodePublicationText(p.Type) == "*LoadedFilter"
							if !repositoryReadType(p.Type, false) && !pendingWindow && !loadedFilter && !(branchCache && branchCacheResult(fn, p.Type)) {
								r.Violations = append(r.Violations, "repository reader returns unsupported authority: "+rel)
							}
						}
					}
				}
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if spec, ok := n.(*ast.TypeSpec); ok && (!repositoryReadType(spec.Type, false) || spec.TypeParams != nil) {
					if rel == "internal/historyread/first_window.go" && spec.Name.Name == "PendingWindow" && spec.TypeParams == nil {
						if body, ok := spec.Type.(*ast.StructType); ok && len(body.Fields.List) == 5 && nodePublicationText(body.Fields.List[0].Type) == "[]gitread.Commit" && nodePublicationText(body.Fields.List[1].Type) == "*gitread.HistoryIndex" && nodePublicationText(body.Fields.List[2].Type) == "*WindowResult" && nodePublicationText(body.Fields.List[3].Type) == "*BranchWindows" && nodePublicationText(body.Fields.List[4].Type) == "string" {
							return true
						}
					}
					if historyStorageType(rel, spec) {
						return true
					}
					r.Violations = append(r.Violations, "repository reader type hides authority: "+rel)
				}
				return true
			})
		}
		uiAliases := map[string]bool{}
		updateAliases := map[string]bool{}
		logAliases := map[string]bool{}
		for _, imp := range file.Imports {
			if path := literal(imp.Path); slices.Contains(updateAuthorityPackages, path) {
				alias := filepath.Base(path)
				if imp.Name != nil {
					alias = imp.Name.Name
				}
				updateAliases[alias] = true
			}
			if imp.Name != nil && imp.Name.Name == "." && slices.Contains(updateAuthorityPackages, literal(imp.Path)) {
				r.Violations = append(r.Violations, "dot import hides update authority: "+rel)
			}
			if literal(imp.Path) == "xggit/internal/diagnostic" && application(rel) {
				alias := "diagnostic"
				if imp.Name != nil {
					alias = imp.Name.Name
				}
				if alias == "." {
					r.Violations = append(r.Violations, "dot log import hides export authority: "+rel)
				}
				logAliases[alias] = true
			}
			if literal(imp.Path) == "github.com/egoist/mygo/ui" {
				alias := "ui"
				if imp.Name != nil {
					alias = imp.Name.Name
				}
				if alias == "." {
					return r, fmt.Errorf("dot UI import cannot be audited: %s", rel)
				}
				uiAliases[alias] = true
			}
		}
		// Execution keeps frozen export authority in its owned worker closure.
		// App/UI state structures and aliases may expose metadata values only.
		if len(logAliases) > 0 {
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.TYPE {
					continue
				}
				ast.Inspect(gen, func(n ast.Node) bool {
					if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ExportSnapshot" {
						if alias, ok := sel.X.(*ast.Ident); ok && logAliases[alias.Name] {
							r.Violations = append(r.Violations, "app type exposes log export authority: "+rel)
						}
					}
					return true
				})
			}
		}
		if application(rel) {
			for _, decl := range file.Decls {
				if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.TYPE {
					checkMaintenanceTypes(&r, rel, gen, logAliases)
					checkTitlebarTypes(&r, rel, gen)
					checkUpdateTypes(&r, rel, gen, file.Imports)
					for _, spec := range gen.Specs {
						t := spec.(*ast.TypeSpec)
						if slices.Contains([]string{"UIRestartState", "UIUpdateState", "restartSummary"}, t.Name.Name) {
							st, ok := t.Type.(*ast.StructType)
							if !ok {
								r.Violations = append(r.Violations, "update projection hides authority: "+rel+":"+t.Name.Name)
								continue
							}
							for _, field := range st.Fields.List {
								id, ok := field.Type.(*ast.Ident)
								if !ok || !slices.Contains([]string{"string", "bool", "int", "int64", "uint64"}, id.Name) {
									r.Violations = append(r.Violations, "update projection leaks writable payload: "+rel+":"+t.Name.Name)
								}
							}
						}
					}

				}
				if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
					ast.Inspect(gen, func(n ast.Node) bool {
						if id, ok := n.(*ast.Ident); ok && updateWriteCapability(id.Name) {
							r.Violations = append(r.Violations, "global captures update authority: "+rel+":"+id.Name)
						}
						if sel, ok := n.(*ast.SelectorExpr); ok {
							if updateWriteCapability(sel.Sel.Name) {
								r.Violations = append(r.Violations, "global captures update authority: "+rel+":"+sel.Sel.Name)
							}
							if alias, ok := sel.X.(*ast.Ident); ok && updateAliases[alias.Name] && updateAuthorityType(sel.Sel.Name) {
								r.Violations = append(r.Violations, "global exposes update authority: "+rel+":"+sel.Sel.Name)
							}
						}
						return true
					})
				}
			}
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				// Do not silently lose a new package-level callback. Requiring
				// a named adapter also gives it a stable review identity.
				globalUI := false
				ast.Inspect(decl, func(n ast.Node) bool {
					if sel, ok := n.(*ast.SelectorExpr); ok {
						if id, ok := sel.X.(*ast.Ident); ok && uiAliases[id.Name] && (sel.Sel.Name == "Context" || sel.Sel.Name == "Menu" || sel.Sel.Name == "InputEvent") {
							globalUI = true
						}
					}
					return true
				})
				if globalUI {
					// UI state type declarations are fine; executable global
					// initializers/callbacks need the named boundary instead.
					if gen, ok := decl.(*ast.GenDecl); ok && (gen.Tok == token.VAR || gen.Tok == token.CONST) {
						return r, fmt.Errorf("global UI initializer needs named reviewed adapter: %s:%d", rel, fset.Position(decl.Pos()).Line)
					}
				}
				continue
			}
			if fn.Body == nil {
				continue
			}
			name := FunctionName(fset, fn)
			key := rel + ":" + name
			checkFileTreeFrameLifetime(&r, rel, fn)
			logMaintenanceDomain := strings.HasPrefix(rel, "internal/diagnostic/maintenance") || rel == "internal/diagnostic/retention.go" || rel == "internal/app/log_maintenance_commands.go"
			updateExecutionDomain := strings.HasPrefix(rel, "internal/updateexec/") || strings.HasPrefix(rel, "internal/selfupdate/") || strings.HasPrefix(rel, "internal/appexec/")
			if strings.HasPrefix(rel, "internal/diagnostic/") && (name == "*Store.Clear" || name == "*Store.Clean" || name == "*Store.archive" || fn.Name.Name == "cleanLogs") || strings.HasPrefix(rel, "internal/gitread/") && fn.Name.Name == "ClearDiagnostics" || application(rel) && name == "*App.diagnosticCommand" {
				r.Violations = append(r.Violations, "retired log execution declaration: "+key)
			}
			snapshotInstaller := rel == "internal/app/app.go" && name == "*App.load" || slices.Contains([]string{"loadWorkspace", "pageSnapshot", "capturePage", "captureReading", "restoreReadingPreview", "restoreLogView", "restoreCommandPanel", "workspaceSnapshot", "restorePanels", "restoreVersionFiles", "verifyStartupGit", "installCatalogPanelSnapshot", "restoreSession", "catalogPrepareRestore", "restoreCollaborationView", "savedCollaborationView", "applyPageInputs", "applyRestoredPageInputs", "awaitRestore", "awaitBlame", "showBlame", "restorePageReading", "restoreHistoryReading", "restoreResultSelection"}, fn.Name.Name)
			retiredOpeners := map[string]bool{"restart": true, "updateHealth": true, "revealUpdateRecovery": true, "updateRecoveryAvailable": true, "cancelUpdate": true, "checkUpdates": true, "installUpdate": true, "applyUpdateCancellation": true, "taskNamedCancellationCleanup": true, "updateStateFiles": true, "configureToolbar": true, "recordToolbarUse": true, "toolbarSlotCount": true, "normalizeToolbarUsage": true, "refreshDiagnostics": true, "cleanDiagnostics": true, "resetDiagnosticFilters": true, "ClearDiagnostics": true, "beginSettings": true, "beginUpdates": true, "openOperations": true, "openSSHDialog": true, "openCommandPanel": true, "prepareCommandPanel": true}
			for _, name := range []string{"exportFileStream", "writeExportStream", "diagnosticExport", "diagnosticBundle", "writeDiagnosticBundle", "beginDiagnostics", "prepareDiagnostics", "pulseDiagnostics", "applyDiagnosticFilter", "openDiagnosticDetail", "profileCommand", "validateProfileCommand", "configureSource", "beginProfileJob", "sourceCandidate", "replaceSourceSession", "catalogStoredDraft", "catalogApplyError", "catalogCommand", "validateCatalogCommand", "startCatalogSave", "catalogEditMetadata", "moveCatalogEntry", "activateCatalog", "reloadCatalogSessions", "closeCatalog", "saveConnection", "saveExecution", "finishProfile", "profileExecutors", "openCatalog", "startGitProbe", "applySettingsCommand", "probeSSH", "sshProbeCanceled", "applySettings", "changeThemeDraft", "themePrefs", "saveThemeDraft", "cancelThemeDraft", "selectThemeRole", "moveThemeRole", "selectThemeGroup", "filterThemeRoles", "versionFileCommand", "validateVersionFileCommand", "openVersionFiles", "loadVersionFiles", "activateVersionFile", "resetVersionFileSnapshot", "cancelVersionFiles", "closeVersionFiles", "openFixedFilePage", "makeVersionFileCandidates", "rankVersionFiles", "themeCommand", "importTheme", "editTheme", "exportFile", "writeExport"} {
				retiredOpeners[name] = true
			}
			if fn.Name.Name == "openConfigured" && (len(fn.Type.Params.List) != 3 || nodePublicationText(fn.Type.Params.List[0].Type) != "*cmdexec.Execution") {
				r.Violations = append(r.Violations, "retired catalog open mode: "+key)
			}
			if retiredOpeners[fn.Name.Name] {
				r.Violations = append(r.Violations, "retired panel opener declaration: "+key)
			}
			boundary := ""
			readPublicationUse := false
			commandDeclarationUse := false
			if fn.Type.Results != nil {
				ast.Inspect(fn.Type.Results, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok && id.Name == "commandRoute" {
						commandDeclarationUse = true
					}
					return true
				})
			}
			if application(rel) {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok {
						if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "def" && len(call.Args) > 0 && literal(call.Args[0]) != "" {
							commandDeclarationUse = true
						}
					}
					if lit, ok := n.(*ast.CompositeLit); ok {
						if typ, ok := lit.Type.(*ast.Ident); ok && (typ.Name == "commandDefinition" || typ.Name == "commandRoute") {
							commandDeclarationUse = true
						}
					}
					if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains([]string{"publishReadModel", "publishReadLifecycle", "installMarkdownRead", "startPreviewResources", "stopAllPreviewResources"}, sel.Sel.Name) {
						readPublicationUse = true
					}
					if id, ok := n.(*ast.Ident); ok && id.Name == "stopPreviewResources" {
						readPublicationUse = true
					}
					return true
				})
			}
			if strings.HasPrefix(rel, "internal/detailread/") {
				boundary = "execution"
			}
			if commandDeclarationUse || featureExecution(rel) || kernelSource(rel) || executionSource(rel) || rel == "internal/app/task_cancel_commands.go" && name == "*page.jobRefs" || rel == "internal/app/shell_progress.go" || rel == "internal/app/update_commands.go" || rel == "internal/app/update_install_commands.go" || rel == "internal/app/update_recovery_commands.go" || strings.HasPrefix(rel, "internal/updatecontrol/") {
				boundary = "execution"
			}
			if slices.Contains([]string{"internal/app/command_result_observation.go", "internal/app/navigation_reference_projection.go", "internal/app/history_read_result.go", "internal/app/detail_read_result.go", "internal/historyread/window.go", "internal/app/command_routes.go", "internal/app/command_domain_route.go", "internal/app/activity_panel_commands.go", "internal/app/workspace_state.go", "internal/app/ui_state.go", "internal/app/ui_state_observation.go", "internal/app/command_availability.go", "internal/app/command_contracts.go", "internal/app/command_target_validation.go", "internal/app/repository_preferences_commands.go", "internal/app/paired_preferences.go", "internal/app/undo_commands.go", "internal/app/command_sequence_context.go"}, rel) {
				boundary = "execution"
			}
			if strings.HasPrefix(rel, "internal/stdwidgets/") || strings.HasPrefix(rel, "internal/stdreader/") || strings.HasPrefix(rel, "internal/managementui/") || rel == pageReadFile || rel == "internal/app/management_host.go" || strings.HasPrefix(rel, "internal/collaborationui/") || strings.HasPrefix(rel, "internal/app/collaboration") || strings.HasPrefix(rel, "internal/keyboardui/") || strings.HasPrefix(rel, "internal/keyboardview/") || strings.HasPrefix(rel, "internal/keyboardcommand/") || slices.Contains([]string{"internal/app/keyboard_host.go", "internal/app/keyboard_command_port.go"}, rel) || strings.HasPrefix(rel, "internal/shellui/") || strings.HasPrefix(rel, "internal/shellview/") || slices.Contains([]string{"internal/app/shell_header_host.go", "internal/app/shell_host.go"}, rel) || rel == "internal/app/shell_notices.go" && name == "*App.resolveNoticeHistory" || strings.HasPrefix(rel, "internal/detailui/") || strings.HasPrefix(rel, "internal/detailview/") || slices.Contains([]string{"internal/app/detail_host.go", "internal/app/detail_component_reading.go"}, rel) || rel == "internal/app/tags.go" && name == "tagPayloadReady" || strings.HasPrefix(rel, "internal/pageui/") || strings.HasPrefix(rel, "internal/pageview/") || slices.Contains([]string{"internal/app/page_header_host.go", "internal/app/message_host.go", "internal/app/tag_host.go", "internal/app/tag_read_result.go", "internal/app/tag_component_reading.go"}, rel) || rel == "internal/app/result_navigation.go" && name == "resultNavigationState" || strings.HasPrefix(rel, "internal/searchui/") || strings.HasPrefix(rel, "internal/searchview/") || strings.HasPrefix(rel, "internal/searchcommand/") || strings.HasPrefix(rel, "internal/searchread/") || slices.Contains([]string{"internal/app/search_host.go", "internal/app/search_projection.go", "internal/app/search_command_port.go", "internal/app/search_component_reading.go", "internal/app/search_read_result.go", "internal/app/search_context_result.go", "internal/app/search_columns.go"}, rel) || strings.HasPrefix(rel, "internal/blameread/") || slices.Contains([]string{"internal/app/blame_projection.go", "internal/app/blame_host.go", "internal/app/blame_reading.go", "internal/app/blame_result.go", "internal/app/blame_columns.go", "internal/app/result_projection.go"}, rel) || strings.HasPrefix(rel, "internal/blameui/") || strings.HasPrefix(rel, "internal/blameview/") || strings.HasPrefix(rel, "internal/filereading/") || strings.HasPrefix(rel, "internal/readingcontrol/") || strings.HasPrefix(rel, "internal/filebodyui/") || strings.HasPrefix(rel, "internal/filebodyview/") || rel == "internal/app/app.go" && slices.Contains([]string{"*page.buildTree", "*App.taskRepo", "*App.repositoryTaskResources", "*App.loadFileLimit"}, name) || strings.HasPrefix(rel, "internal/filetreeui/") || strings.HasPrefix(rel, "internal/filetreeview/") || strings.HasPrefix(rel, "internal/historyui/") || strings.HasPrefix(rel, "internal/historycommand/") || slices.Contains([]string{"internal/app/automation_context.go", "internal/app/navigator_recent_typed.go", "internal/app/reader_commands.go", "internal/app/content_commands.go", "internal/app/diff_options.go", "internal/app/diff_reading_commands.go", "internal/app/file_content.go", "internal/app/filebody_reader_commands.go", "internal/app/filebody_result.go", "internal/app/reader_state.go", "internal/app/filebody_projection.go", "internal/app/filebody_surface_projection.go", "internal/app/filebody_host.go", "internal/app/filebody_reading.go", "internal/app/filetree_host.go", "internal/app/filetree_projection.go", "internal/app/filetree_reading.go", "internal/app/filetree_columns.go", "internal/app/directory_derived_read.go", "internal/app/directory_read_execution.go", "internal/app/tree_directory_commands.go", "internal/app/files_view_commands.go", "internal/app/tree_controls.go", "internal/app/history_command_port.go", "internal/app/history_host.go", "internal/app/history_reading.go", "internal/app/history_projection.go", "internal/app/history_projection_details.go", "internal/app/history_columns.go", "internal/app/artifact_source.go"}, rel) || strings.HasPrefix(rel, "internal/historyview/") || slices.Contains([]string{"internal/app/file_picker_host.go", "internal/app/navigation_host.go", "internal/app/navigation_projection.go", "internal/app/navigation_menus.go", "internal/app/navigation_external_menu.go", "internal/app/sidebar_reference_read.go", "internal/app/navigation_input_commands.go", "internal/app/navigator_types.go", "internal/app/navigator_actions.go", "internal/app/command_host.go", "internal/app/command_projection.go", "internal/app/command_component_reading.go", "internal/app/definition_native_edit.go", "internal/app/command_definition_commands.go", "internal/app/command_definition_editor.go", "internal/app/command_definition_drafts.go", "internal/app/command_library.go"}, rel) || strings.HasPrefix(rel, "internal/navigationui/") || strings.HasPrefix(rel, "internal/navigationview/") || strings.HasPrefix(rel, "internal/navigationcommand/") || rel == "internal/app/sidebar_command_port.go" || strings.HasPrefix(rel, "internal/commandui/") || strings.HasPrefix(rel, "internal/commandview/") || rel == "internal/app/repository_snapshot_read.go" || rel == "internal/app/page_restore_read.go" || rel == "internal/app/execution_binding.go" || strings.HasPrefix(rel, "internal/viewui/") || rel == "internal/app/text_controls.go" || rel == "internal/app/settings_numbers.go" || rel == "internal/app/settings_draft_commands.go" || rel == "internal/app/operation_snapshot.go" || rel == "internal/app/command_record.go" || rel == "internal/app/command_steering.go" || rel == "internal/operation/publication.go" || rel == "internal/operation/receipts.go" || rel == "internal/operation/store.go" && name == "*Store.changedLocked" || rel == "internal/app/command_registry.go" || pureDomain || readDomain || logMaintenanceDomain || updateExecutionDomain || rel == "internal/diagnostic/disk.go" && (name == "*Store.Close" || name == "*diskSink.writeLoop") || executionAnchors[fn.Name.Name] || executionAnchors[name] || readPublicationUse || strings.HasPrefix(rel, "internal/readtarget/") || strings.HasPrefix(rel, "internal/previewexec/") || strings.HasPrefix(rel, "internal/previewresource/") || rel == "internal/app/markdown_preview.go" || rel == "internal/app/clipboard_commands.go" || name == "markdownUIState" && rel == "internal/app/reading_presentation.go" || rel == "internal/app/ssh_open_completion.go" || rel == "internal/app/ssh_open.go" || rel == "internal/app/operation_commands.go" || rel == "internal/app/about_host.go" || rel == "internal/app/updates_host.go" || rel == "internal/app/updates_projection.go" || strings.HasPrefix(rel, "internal/updatesui/") || strings.HasPrefix(rel, "internal/updatesview/") || rel == "internal/app/operations_host.go" || rel == "internal/app/operations_projection.go" || rel == "internal/app/operation_inspection.go" || strings.HasPrefix(rel, "internal/operationsui/") || strings.HasPrefix(rel, "internal/operationsview/") || rel == "internal/app/theme_host.go" || rel == "internal/app/theme_projection.go" || strings.HasPrefix(rel, "internal/themeui/") || strings.HasPrefix(rel, "internal/themeview/") || rel == "internal/app/log_host.go" || rel == "internal/app/log_projection.go" || rel == "internal/app/text_reader_commands.go" || rel == "internal/app/command_text.go" || rel == "internal/app/log_component_reading.go" || strings.HasPrefix(rel, "internal/logui/") || strings.HasPrefix(rel, "internal/logview/") || rel == "internal/app/connection_host.go" || rel == "internal/app/connection_projection.go" || strings.HasPrefix(rel, "internal/connectionui/") || strings.HasPrefix(rel, "internal/connectionview/") || rel == "internal/app/settings_host.go" || rel == "internal/app/settings_projection.go" || strings.HasPrefix(rel, "internal/settingsui/") || strings.HasPrefix(rel, "internal/settingsview/") || rel == "internal/app/activity_host.go" || rel == "internal/app/activity.go" || strings.HasPrefix(rel, "internal/activityui/") || strings.HasPrefix(rel, "internal/activityview/") || rel == "internal/app/markdown_host.go" || rel == "internal/app/markdown_toc.go" || strings.HasPrefix(rel, "internal/markdownui/") || strings.HasPrefix(rel, "internal/markdownview/") {
				boundary = "execution"
			}
			calls, writes := map[string]bool{}, map[string]bool{}
			restrictedSnapshotUses := map[string]bool{}
			checkSceneCapability := func(name string) {
				if !snapshotInstaller || !slices.Contains([]string{"diagnosticLifetimeCurrent", "releaseDiagnosticLifetime", "ownDiagnosticLifetime", "scheduleDiagnosticPulse", "pulseDiagnosticLifetime", "installDiagnosticPulse", "startDiagnosticSceneRead"}, name) {
					return
				}
				// Only the outer scene installer owns teardown and the explicit
				// post-install system read. Nested snapshot decoding stays pure.
				if fn.Name.Name == "restorePanels" && (name == "releaseDiagnosticLifetime" || name == "startDiagnosticSceneRead") {
					return
				}
				r.Violations = append(r.Violations, "snapshot captures derived reading capability: "+key+":"+name)
			}
			maintenanceUses := map[string]bool{}
			titlebarUses := map[string]bool{}
			updateCapabilityUses := map[string]bool{}
			processConstructorIdentifiers := map[*ast.Ident]bool{}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if sel, ok := node.(*ast.SelectorExpr); ok && (navigationNativeFocusBind(rel, fn, sel) || historyCommandBind(rel, fn, sel) || searchCommandBind(rel, fn, sel)) {
					processConstructorIdentifiers[sel.Sel] = true
				}
				if sel, ok := node.(*ast.SelectorExpr); ok && sel.Sel.Name == "NewNative" {
					if id, ok := sel.X.(*ast.Ident); ok {
						for _, imp := range file.Imports {
							alias := "appexec"
							if imp.Name != nil {
								alias = imp.Name.Name
							}
							if literal(imp.Path) == "xggit/internal/appexec" && id.Name == alias {
								processConstructorIdentifiers[sel.Sel] = true
							}
						}
					}
				}
				return true
			})

			taskSettlementUses := map[string]bool{}
			validReadTaskCalls := map[ast.Node]bool{}
			expectedTaskPolicy := ""
			if taskReadScheduler(rel, fn.Name.Name) {
				expectedTaskPolicy = "DiscardCanceledRead"
			}
			if updateTransactionScheduler(key) {
				expectedTaskPolicy = "SettleCanceledTransaction"
			}
			if expectedTaskPolicy != "" {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "runTask" {
						return true
					}
					if len(call.Args) == 8 && !call.Ellipsis.IsValid() {
						if nodePublicationText(call.Args[6]) == "cmdkernel."+expectedTaskPolicy {
							validReadTaskCalls[sel] = true
						}
					}
					return true
				})
			}

			checkMaintenanceUse := func(name string) {
				if logMaintenanceCapability(name) {
					maintenanceUses[name] = true
				}
			}
			ast.Inspect(fn, func(n ast.Node) bool {

				switch v := n.(type) {
				case *ast.Ident:
					if taskSettlementCapability(v.Name) {
						taskSettlementUses[v.Name] = true
					}
					if updateWriteCapability(v.Name) && !processConstructorIdentifiers[v] {
						updateCapabilityUses[v.Name] = true
					}
					if titlebarWriteCapability(v.Name) {
						titlebarUses[v.Name] = true
					}
					checkMaintenanceUse(v.Name)
					checkSceneCapability(v.Name)
					if snapshotInstaller && slices.Contains([]string{"commandJobRefs", "resolveDiagnosticCancel", "diagnosticCancelValid", "resolveTaskCancel", "resolvePageCancel", "taskCancelGuard", "taskCancelFact", "newTaskCancelExecution", "applyTaskCancel", "cancelTaskFromUI", "cancelJobFromUI", "validateDiagnosticTransfer", "resolveDiagnosticClipboard", "resolveDiagnosticExport", "CaptureExport", "WriteBundle", "diagnosticReadAuxiliary", "diagnosticReadTaskGuard", "readDiagnosticSnapshot", "diagnosticSnapshotFact", "applyDiagnosticRead", "publishDiagnosticRead", "installDiagnosticReadSnapshot", "resolveDiagnosticRead", "diagnosticReadValid", "resolveDiagnosticConsole", "applyDiagnosticConsole", "installDiagnosticConsole", "resolveCatalogSourceLifecycle", "catalogSourceTaskGuard", "applyCatalogSource", "acceptCatalogSource", "publishCatalogSourceBinding", "prepareCatalogSourcePanel", "installCatalogSource", "coordinateCatalogSource", "prepareCatalogSourceInstallation", "prepareObservedCatalogSource", "startCatalogReload", "beginCatalogReloadReading", "installCatalogReload", "resolveCatalogSource", "applyCatalogWrite", "continueCatalogWrite", "installCatalogReload", "publishCatalogWrite", "prepareObservedCatalogWrite", "resolveCatalogWrite", "applyCatalogActivation", "prepareCatalogActivation", "resolveCatalogActivation", "installCatalogActivation"}, v.Name) {
						r.Violations = append(r.Violations, "snapshot captures execution capability: "+key+":"+v.Name)
					}
					if slices.Contains([]string{"commandJobRefs", "resolveDiagnosticCancel", "diagnosticCancelValid", "resolveTaskCancel", "resolvePageCancel", "taskCancelGuard", "taskCancelFact", "newTaskCancelExecution", "applyTaskCancel", "validateDiagnosticTransfer", "resolveDiagnosticClipboard", "resolveDiagnosticExport", "CaptureExport", "WriteBundle", "diagnosticLifetimeCurrent", "releaseDiagnosticLifetime", "ownDiagnosticLifetime", "scheduleDiagnosticPulse", "pulseDiagnosticLifetime", "installDiagnosticPulse", "startDiagnosticSceneRead", "diagnosticReadAuxiliary", "diagnosticReadTaskGuard", "readDiagnosticSnapshot", "diagnosticSnapshotFact", "applyDiagnosticRead", "publishDiagnosticRead", "installDiagnosticReadSnapshot", "resolveDiagnosticRead", "diagnosticReadValid", "resolveDiagnosticConsole", "applyDiagnosticConsole", "installDiagnosticConsole", "resolveCatalogSourceLifecycle", "catalogSourceTaskGuard", "applyCatalogSource", "acceptCatalogSource", "publishCatalogSourceBinding", "prepareCatalogSourcePanel", "installCatalogSource", "coordinateCatalogSource", "catalogSourceChoiceKey", "catalogSourceValid", "prepareCatalogSourceInstallation", "captureSessionReading", "prepareCatalogSourceReading", "prepareObservedCatalogSource", "startCatalogReload", "beginCatalogReloadReading", "coordinateCatalogReload", "resolveCatalogSource", "catalogSourceOwnersValid", "catalogSourcePageKey", "catalogReloadTaskTarget", "trackCatalogReloadTask", "loadDirectoryTree", "catalogWriteTaskGuard", "applyCatalogWrite", "continueCatalogWrite", "catalogReloadTargetValid", "installCatalogReload", "cloneCatalogPageReading", "coordinateCatalogWrite", "settleCatalogReloads", "loadTag", "catalogSourceExecutor", "catalogExecutor", "publishCatalogWrite", "prepareObservedCatalogWrite", "catalogWriteValid", "resolveCatalogWrite", "observeCatalogActivationSteering", "rememberCommandExecution", "prepareCatalogActivation", "resolveCatalogActivation", "catalogActivationValid", "applyCatalogActivation", "installCatalogActivation", "newRepositorySession", "coordinateCatalogActivation", "finishCatalogActivation", "cloneCatalogReading", "captureSessionState", "captureSessions", "prepareCatalogClosingSnapshot", "persistCatalogClosingSnapshot", "installCatalogClosingSnapshot", "releaseCatalogClosedSessions", "resolveCatalogClosure", "validateCatalogClosure", "applyCatalogClosure", "catalogClosureTargets"}, v.Name) {
						restrictedSnapshotUses[v.Name] = true
					}
				case *ast.CaseClause:
					if fn.Name.Name == "applyUICommand" {
						for _, expr := range v.List {
							if slices.Contains([]string{"updates.check", "updates.install", "updates.cancel", "updates.recovery.reveal", "app.restart"}, literal(expr)) {
								r.Violations = append(r.Violations, "retired update check dispatch: "+key)
							}
						}
					}
					for _, expr := range v.List {
						id := literal(expr)
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "diagnosticCommand") && fn.Recv != nil && slices.Contains([]string{"activity.configure", "toolbar.configure", "diagnostics.clean", "diagnostics.cancel", "diagnostics.copy", "diagnostics.export", "diagnostics.open", "diagnostics.refresh", "diagnostics.close", "diagnostics.filter", "diagnostics.filters.clear", "diagnostics.follow", "diagnostics.select", "diagnostics.task", "diagnostics.detail.close", "diagnostics.section", "diagnostics.wrap"}, id) {
							r.Violations = append(r.Violations, "retired log state dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "executeNavigator") && slices.Contains([]string{"repo.source.configure", "repo.source.select"}, id) {
							r.Violations = append(r.Violations, "retired source execution dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "profileCommand" || fn.Name.Name == "validateCatalogCommand") && slices.Contains([]string{"catalog.add", "catalog.edit"}, id) {
							r.Violations = append(r.Violations, "retired catalog write dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "validateCatalogCommand") && id == "catalog.activate" {
							r.Violations = append(r.Violations, "retired catalog activation dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "profileCommand" || fn.Name.Name == "validateProfileCommand") && slices.Contains([]string{"connection.probe", "connection.configure", "connection.remove", "execution.configure", "execution.remove"}, id) {
							r.Violations = append(r.Violations, "retired shared profile dispatch branch: "+key+":"+id)
						}

						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "validateCatalogCommand") && slices.Contains([]string{"catalog.close", "catalog.remove", "catalog.restore"}, id) {
							r.Violations = append(r.Violations, "retired catalog closure dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "profileCommand") && slices.Contains([]string{"catalog.open", "catalog.filter", "catalog.select", "catalog.section", "catalog.profile.select"}, id) {
							r.Violations = append(r.Violations, "retired catalog panel dispatch branch: "+key+":"+id)
						}

						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "diagnosticCommand") && slices.Contains([]string{"git.probe", "git.configure", "settings.apply", "repo.ssh.probe", "commands.open", "repo.ssh.dialog", "settings.open", "operations.open", "app.updates", "app.about", "about.link", "diagnostics.settings", "diagnostics.operations"}, id) || fn.Name.Name == "executeNavigator" && slices.Contains([]string{"settings", "operations", "updates", "diagnostics", "restart"}, id) {
							r.Violations = append(r.Violations, "retired panel dispatch branch: "+key+":"+id)
						}
					}
				case *ast.SelectorExpr:
					if updateTransactionScheduler(key) && slices.Contains([]string{"fileTask", "taskRepo", "taskWithExecutor", "taskWithOptions"}, v.Sel.Name) {
						r.Violations = append(r.Violations, "update transaction leaves its settling task: "+key)
					}
					if v.Sel.Name == "runTask" && expectedTaskPolicy != "" && !validReadTaskCalls[v] {
						r.Violations = append(r.Violations, "read scheduler changes cancellation policy or captures dispatcher: "+key)
					}
					if taskSettlementCapability(v.Sel.Name) {
						taskSettlementUses[v.Sel.Name] = true
					}
					if alias, ok := v.X.(*ast.Ident); ok && updateAliases[alias.Name] && updateAuthorityType(v.Sel.Name) {
						updateCapabilityUses[v.Sel.Name] = true
					}
					if updateWriteCapability(v.Sel.Name) || v.Sel.Name == "backend" {
						processConstructor := false
						if id, ok := v.X.(*ast.Ident); ok && v.Sel.Name == "NewNative" {
							for _, imp := range file.Imports {
								alias := "appexec"
								if imp.Name != nil {
									alias = imp.Name.Name
								}
								if literal(imp.Path) == "xggit/internal/appexec" && id.Name == alias {
									processConstructor = true
								}
							}
						}
						if !processConstructor && !navigationNativeFocusBind(rel, fn, v) && !historyCommandBind(rel, fn, v) && !searchCommandBind(rel, fn, v) {
							updateCapabilityUses[v.Sel.Name] = true
						}
					}
					if v.Sel.Name == "titlebar" || titlebarWriteCapability(v.Sel.Name) {
						titlebarUses[v.Sel.Name] = true
					}
					checkMaintenanceUse(v.Sel.Name)
					checkSceneCapability(v.Sel.Name)
					if snapshotInstaller && slices.Contains([]string{"commandJobRefs", "resolveDiagnosticCancel", "diagnosticCancelValid", "resolveTaskCancel", "resolvePageCancel", "taskCancelGuard", "taskCancelFact", "newTaskCancelExecution", "applyTaskCancel", "cancelTaskFromUI", "cancelJobFromUI", "validateDiagnosticTransfer", "resolveDiagnosticClipboard", "resolveDiagnosticExport", "CaptureExport", "WriteBundle", "diagnosticReadAuxiliary", "diagnosticReadTaskGuard", "readDiagnosticSnapshot", "diagnosticSnapshotFact", "applyDiagnosticRead", "publishDiagnosticRead", "installDiagnosticReadSnapshot", "resolveDiagnosticRead", "diagnosticReadValid", "resolveDiagnosticConsole", "applyDiagnosticConsole", "installDiagnosticConsole", "resolveCatalogSourceLifecycle", "catalogSourceTaskGuard", "applyCatalogSource", "acceptCatalogSource", "publishCatalogSourceBinding", "prepareCatalogSourcePanel", "installCatalogSource", "coordinateCatalogSource", "prepareCatalogSourceInstallation", "prepareObservedCatalogSource", "startCatalogReload", "beginCatalogReloadReading", "installCatalogReload", "resolveCatalogSource", "applyCatalogWrite", "continueCatalogWrite", "installCatalogReload", "publishCatalogWrite", "prepareObservedCatalogWrite", "resolveCatalogWrite", "applyCatalogActivation", "prepareCatalogActivation", "resolveCatalogActivation", "installCatalogActivation"}, v.Sel.Name) {
						r.Violations = append(r.Violations, "snapshot captures execution capability: "+key+":"+v.Sel.Name)
					}
					if slices.Contains([]string{"commandJobRefs", "resolveDiagnosticCancel", "diagnosticCancelValid", "resolveTaskCancel", "resolvePageCancel", "taskCancelGuard", "taskCancelFact", "newTaskCancelExecution", "applyTaskCancel", "validateDiagnosticTransfer", "resolveDiagnosticClipboard", "resolveDiagnosticExport", "CaptureExport", "WriteBundle", "diagnosticLifetimeCurrent", "releaseDiagnosticLifetime", "ownDiagnosticLifetime", "scheduleDiagnosticPulse", "pulseDiagnosticLifetime", "installDiagnosticPulse", "startDiagnosticSceneRead", "diagnosticReadAuxiliary", "diagnosticReadTaskGuard", "readDiagnosticSnapshot", "diagnosticSnapshotFact", "applyDiagnosticRead", "publishDiagnosticRead", "installDiagnosticReadSnapshot", "resolveDiagnosticRead", "diagnosticReadValid", "resolveDiagnosticConsole", "applyDiagnosticConsole", "installDiagnosticConsole", "resolveCatalogSourceLifecycle", "catalogSourceTaskGuard", "applyCatalogSource", "acceptCatalogSource", "publishCatalogSourceBinding", "prepareCatalogSourcePanel", "installCatalogSource", "coordinateCatalogSource", "prepareObservedCatalogSource", "startCatalogReload", "beginCatalogReloadReading", "coordinateCatalogReload", "resolveCatalogSource", "catalogSourceOwnersValid", "catalogSourcePageKey", "catalogReloadTaskTarget", "trackCatalogReloadTask", "loadDirectoryTree", "catalogWriteTaskGuard", "applyCatalogWrite", "continueCatalogWrite", "catalogReloadTargetValid", "installCatalogReload", "cloneCatalogPageReading", "coordinateCatalogWrite", "settleCatalogReloads", "loadTag", "catalogSourceExecutor", "catalogExecutor", "publishCatalogWrite", "prepareObservedCatalogWrite", "catalogWriteValid", "resolveCatalogWrite", "observeCatalogActivationSteering", "rememberCommandExecution", "prepareCatalogActivation", "resolveCatalogActivation", "catalogActivationValid", "applyCatalogActivation", "installCatalogActivation", "newRepositorySession", "coordinateCatalogActivation", "finishCatalogActivation", "cloneCatalogReading", "captureSessionState", "captureSessions", "prepareCatalogClosingSnapshot", "persistCatalogClosingSnapshot", "installCatalogClosingSnapshot", "releaseCatalogClosedSessions", "resolveCatalogClosure", "validateCatalogClosure", "applyCatalogClosure", "catalogClosureTargets"}, v.Sel.Name) {
						restrictedSnapshotUses[v.Sel.Name] = true
					}
					if fn.Name.Name == "workspaceSnapshot" && rendered(fset, v) == "a.keyboard.pending" {
						r.Violations = append(r.Violations, "snapshot saves unconsumed focus request: "+key)
					}
					if alias, ok := v.X.(*ast.Ident); ok && uiAliases[alias.Name] && (v.Sel.Name == "Context" || v.Sel.Name == "Menu" || v.Sel.Name == "InputEvent") {
						boundary = "interaction"
					}
				case *ast.CallExpr:
					called := callName(v.Fun)
					if strings.HasSuffix(called, ".openConfigured") && (len(v.Args) != 3 || v.Ellipsis.IsValid() || nodePublicationText(v.Args[0]) == "nil") {
						r.Violations = append(r.Violations, "retired catalog open mode call: "+key)
					}
					catalogRenderer := slices.Contains([]string{"catalogView", "catalogList", "catalogEditor", "profileList", "profileEditor", "catalogHomeEntries", "catalogEntries", "saveCatalogDraft", "commandFormDefaults", "catalogDraftValue", "profileDraftValue", "initialCatalogDraft", "initialProfileDraft"}, fn.Name.Name)
					if catalogRenderer && slices.Contains([]string{"a.catalogDraftFor", "a.catalogDraftKey", "a.profileDraftFor", "a.catalog.job.Stop"}, called) {
						r.Violations = append(r.Violations, "catalog renderer invokes writable helper: "+key+":"+called)
					}

					if fn.Name.Name == "sshOpenView" && called == "a.stopSSHDialogJobs" {
						r.Violations = append(r.Violations, "SSH paint cancels business task: "+key)
					}
					parts := strings.Split(called, ".")
					if retiredOpeners[parts[len(parts)-1]] {
						r.Violations = append(r.Violations, "retired panel opener call: "+key+":"+called)
					}
					if snapshotInstaller {
						name := callName(v.Fun)
						for _, command := range []string{"ExecuteUICommand", "executeUICommand", "invokeCommand", "invokeRawCommand", "userOperation", "applyUICommand", "publishCatalogWrite", "prepareObservedCatalogWrite", "resolveCatalogWrite", "applyCatalogActivation", "prepareCatalogActivation", "resolveCatalogActivation", "installCatalogActivation"} {
							if strings.HasSuffix(name, "."+command) || name == command {
								r.Violations = append(r.Violations, "snapshot submits command instead of installing state: "+key+":"+name)
							}
						}
					}
					calls[callName(v.Fun)] = true
					if sel, ok := v.Fun.(*ast.SelectorExpr); ok && eventMethods[sel.Sel.Name] {
						boundary = "interaction"
					}
					if fn.Name.Name == "readingFindPanel" || fn.Name.Name == "readingGoToLinePanel" || fn.Name.Name == "readingField" {
						if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
							if receiver, ok := sel.X.(*ast.Ident); ok && (receiver.Name == "f" || receiver.Name == "g") {
								switch sel.Sel.Name {
								case "Next", "Previous", "Close", "QueryInput", "Input", "SelectAll", "Go":
									r.Violations = append(r.Violations, "direct reader action outside command: "+key+":"+sel.Sel.Name)
								}
							}
						}
					}
				case *ast.KeyValueExpr:
					// Native menu callback factories may have no ui.Context
					// argument at all. Keep those in the interaction review too.
					if key, ok := v.Key.(*ast.Ident); ok && (key.Name == "Click" || key.Name == "OnInput" || key.Name == "OnSubmit") {
						boundary = "interaction"
					}
				case *ast.AssignStmt:
					for _, lhs := range v.Lhs {
						expr := rendered(fset, lhs)
						catalogRenderer := slices.Contains([]string{"catalogView", "catalogList", "catalogEditor", "profileList", "profileEditor", "catalogHomeEntries", "catalogEntries", "catalogCall"}, fn.Name.Name)
						if catalogRenderer && !(rel == "internal/app/connection_host.go" && fn.Name.Name == "catalogView" && expr == "a.catalog.readingScene") && expr != "a.catalog.panel.interactionError" && expr != "a.catalog.panel.interactionRequest" && (strings.HasPrefix(expr, "a.catalog.") || strings.HasPrefix(expr, "p.") && !strings.HasPrefix(expr, "p.list.") && !strings.HasPrefix(expr, "p.scroll.")) {
							r.Violations = append(r.Violations, "catalog renderer writes business state: "+key+":"+expr)
						}

						if fn.Name.Name == "versionFilesView" && strings.HasPrefix(expr, "v.") && expr != "v.composing" && expr != "v.focusQuery" && !strings.HasPrefix(expr, "v.list.") {
							r.Violations = append(r.Violations, "version picker renderer writes business state: "+key+":"+expr)
						}
						for _, blocked := range forbiddenViewWrites(fn.Name.Name) {
							if expr == blocked {
								r.Violations = append(r.Violations, "direct semantic write outside command: "+key+":"+expr)
							}
						}
						switch lhs.(type) {
						case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
							writes[rendered(fset, lhs)] = true
						}
					}
				case *ast.IncDecStmt:
					writes[rendered(fset, v.X)] = true
				case *ast.UnaryExpr:
					if v.Op == token.AND {
						expr := rendered(fset, v.X)
						for _, blocked := range forbiddenViewWrites(fn.Name.Name) {
							if expr == blocked {
								r.Violations = append(r.Violations, "live semantic binding outside command: "+key+":"+expr)
							}
						}
					}
				}
				return true
			})
			if boundary == "interaction" {
				for name := range restrictedSnapshotUses {
					r.Violations = append(r.Violations, "UI receives internal snapshot capability: "+key+":"+name)
				}
			}
			if application(rel) && (snapshotInstaller || boundary == "interaction" || !maintenanceExecutionOwner(rel, fn.Name.Name)) {
				for name := range maintenanceUses {
					r.Violations = append(r.Violations, "outside execution captures log maintenance authority: "+key+":"+name)
				}
			}
			if application(rel) && (snapshotInstaller || boundary == "interaction" || !titlebarExecutionOwner(rel, fn.Name.Name)) {
				for name := range titlebarUses {
					r.Violations = append(r.Violations, "outside execution captures titlebar writing authority: "+key+":"+name)
				}
			}
			if application(rel) {
				for name := range taskSettlementUses {
					if snapshotInstaller || boundary == "interaction" || !taskSettlementOwner(rel, fn.Name.Name, key, name) {
						r.Violations = append(r.Violations, "outside task owner captures settlement authority: "+key+":"+name)
					}
				}
			}
			updateAuthorityOwner := updateExecutionOwner(rel, fn.Name.Name)
			if application(rel) {
				for capability := range updateCapabilityUses {
					if updateHealthCapability(capability) {
						if snapshotInstaller || !updateHealthOwner(rel, fn.Name.Name, capability) || boundary == "interaction" && !(rel == "internal/app/app.go" && fn.Name.Name == "Run" && capability == "stopUpdateHealth") {
							r.Violations = append(r.Violations, "UI or restore captures update health authority: "+key+":"+capability)
						}
					} else if snapshotInstaller || boundary == "interaction" || !(updateAuthorityOwner && updateStepOwner(key, capability) || updateAdapter(key, capability)) {
						r.Violations = append(r.Violations, "UI or restore captures update execution authority: "+key+":"+capability)
					}
				}
			}
			if boundary != "" {
				digest, err := Digest(fset, fn)
				if err != nil {
					return r, err
				}
				r.Functions = append(r.Functions, Function{Key: key, Line: fset.Position(fn.Pos()).Line, Digest: digest, Boundary: boundary, Calls: sorted(calls), Writes: sorted(writes)})
			}
			prefix := ""
			if application(rel) {
				// Read the actual local def constructor, including ID prefixes.
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					assign, ok := n.(*ast.AssignStmt)
					if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
						return true
					}
					name, ok := assign.Lhs[0].(*ast.Ident)
					if !ok || name.Name != "def" {
						return true
					}
					ast.Inspect(assign.Rhs[0], func(n ast.Node) bool {
						kv, ok := n.(*ast.KeyValueExpr)
						if !ok {
							return true
						}
						key, ok := kv.Key.(*ast.Ident)
						if ok && key.Name == "ID" {
							if bin, ok := kv.Value.(*ast.BinaryExpr); ok && bin.Op == token.ADD {
								prefix = literal(bin.X)
							}
						}
						return true
					})
					return true
				})
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok || len(call.Args) < 2 {
						return true
					}
					id, ok := call.Fun.(*ast.Ident)
					if !ok || id.Name != "def" || literal(call.Args[0]) == "" {
						return true
					}
					cid := prefix + literal(call.Args[0])
					if ids[cid] {
						err = fmt.Errorf("duplicate literal command %s", cid)
					}
					ids[cid] = true
					binding, title, admission, undo := "", literal(call.Args[1]), "", ""
					availability, state, result := "", "", ""
					if handler, ok := call.Args[1].(*ast.Ident); ok && len(call.Args) > 2 {
						binding, title = handler.Name, literal(call.Args[2])
						if len(call.Args) > 4 {
							admission = declaredName(call.Args[2])
							if value, ok := call.Args[3].(*ast.Ident); ok {
								undo = value.Name
							}
							title = literal(call.Args[4])
							if len(call.Args) > 5 {
								availability, state, result = registeredContract(call.Args[4])
								title = literal(call.Args[5])
							}
						}
					}
					r.Commands = append(r.Commands, Command{ID: cid, Title: title, Handler: binding, Admission: admission, Undo: undo, Availability: availability, State: state, Result: result, File: rel, Line: fset.Position(call.Pos()).Line})
					return true
				})
				if err != nil {
					return r, err
				}
			}
			// Typed command declarations are discovered by syntax, independent of factory names.
			if application(rel) {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					lit, ok := n.(*ast.CompositeLit)
					if !ok {
						return true
					}
					t, ok := lit.Type.(*ast.Ident)
					if !ok || t.Name != "commandDefinition" {
						return true
					}
					cid, title, binding, admission, undo := "", "", "", "", ""
					availability, state, result := "", "", ""
					for _, field := range lit.Elts {
						kv, ok := field.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						key, ok := kv.Key.(*ast.Ident)
						if !ok {
							continue
						}
						if key.Name == "contract" {
							availability, state, result = registeredContract(kv.Value)
						}
						if key.Name == "admission" {
							admission = declaredName(kv.Value)
						}
						if key.Name == "undo" {
							if id, ok := kv.Value.(*ast.Ident); ok {
								undo = id.Name
							}
						}
						if key.Name == "handler" {
							if id, ok := kv.Value.(*ast.Ident); ok {
								binding = id.Name
							}
						}
						if key.Name == "UICommandSpec" {
							ast.Inspect(kv.Value, func(n ast.Node) bool {
								if field, ok := n.(*ast.KeyValueExpr); ok {
									if key, ok := field.Key.(*ast.Ident); ok {
										if key.Name == "ID" {
											cid = literal(field.Value)
										}
										if key.Name == "Title" {
											title = literal(field.Value)
										}
									}
								}
								return true
							})
						}
					}
					if cid != "" {
						if ids[cid] {
							err = fmt.Errorf("duplicate command %s", cid)
						}
						ids[cid] = true
						r.Commands = append(r.Commands, Command{ID: cid, Title: title, Handler: binding, Admission: admission, Undo: undo, Availability: availability, State: state, Result: result, File: rel, Line: fset.Position(lit.Pos()).Line})
					}
					return false
				})
				if err != nil {
					return r, err
				}
			}
		}
	}
	collectRegisteredHandlers(implementedHandlers, &ast.File{Decls: registrationDecls})
	if registeredCatalog {
		for i := range r.Commands {
			c := &r.Commands[i]
			if c.Handler == "" || !implementedHandlers[c.Handler] || handlerValues[c.Handler] == "" {
				r.Violations = append(r.Violations, "command registration lacks an implemented handler: "+c.ID+":"+c.Handler)
			}
			c.Handler = handlerValues[c.Handler]
			if c.Handler == "feature" {
				c.Handler += ":" + c.ID // Each feature command has a route of its own.
			}
			c.Admission = declaredValue(admissionValues, c.File, c.Admission)
			c.Undo = undoValues[c.Undo]
			c.Availability, c.State, c.Result = declaredValue(availabilityValues, c.File, c.Availability), declaredValue(stateValues, c.File, c.State), declaredValue(resultValues, c.File, c.Result)
			if c.Availability == "" || c.State == "" || c.Result == "" {
				r.Violations = append(r.Violations, "command registration lacks availability/state/effect/task/recovery contracts: "+c.ID)
			}
			if !slices.Contains([]string{"foreground", "resolved-target", "explicit-or-foreground"}, c.Admission) || !slices.Contains([]string{"none", "favorite", "filter", "condition", "scope", "close-page"}, c.Undo) {
				r.Violations = append(r.Violations, "command registration lacks target/undo contracts: "+c.ID)
			}
			if strings.HasPrefix(c.Handler, "query:") && (c.State != "observation" || c.Result != "observation") {
				r.Violations = append(r.Violations, "query registration declares business lifecycle: "+c.ID)
			}
			if strings.HasPrefix(c.Handler, "query:") && c.Undo != "none" {
				r.Violations = append(r.Violations, "query registration declares business undo: "+c.ID)
			}
		}
	}
	slices.SortFunc(r.Functions, func(a, b Function) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(r.Commands, func(a, b Command) int { return strings.Compare(a.ID, b.ID) })
	for i := range r.Functions {
		used := map[string]bool{}
		key := r.Functions[i].Key
		// Exact command literals are useful navigation evidence; they do not
		// establish that all branches use a command.
		path, name, _ := strings.Cut(key, ":")
		file, _ := parser.ParseFile(fset, filepath.Join(root, path), nil, 0)
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || !strings.HasSuffix(name, "."+fn.Name.Name) && name != fn.Name.Name {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && ids[literal(lit)] {
					used[literal(lit)] = true
				}
				return true
			})
		}
		r.Functions[i].Commands = sorted(used)
	}
	if hasNavigationImport {
		if err := checkAppRosters(&r, root); err != nil {
			return r, fmt.Errorf("check workspace navigation: %w", err)
		}
	}
	return r, nil
}

func taskSettlementCapability(name string) bool {
	return slices.Contains([]string{"runTask", "completeTask", "applyTaskResult", "taskWithOptions", "taskNamedCancellationCleanup", "SettleCanceledTransaction"}, name)
}
func taskReadScheduler(rel, name string) bool {
	return rel == "internal/app/file_selection_execution.go" && name == "applyFileSelection" || rel == "internal/app/external_observation.go" && name == "maintainExternalReads" || rel == pageReadFile && name == "start" || rel == "internal/app/app.go" && name == "fileTask" ||
		rel == "internal/app/page_restore_read.go" && name == "beginPageRestore" ||
		rel == "internal/app/history_read_result.go" && name == "beginHistoryRead" ||
		rel == "internal/app/detail_read_result.go" && name == "beginDetailRead" ||
		rel == "internal/app/repository_snapshot_read.go" && name == "readRepositorySnapshot" ||
		rel == "internal/app/sidebar_reference_read.go" && name == "maintainSidebarReferenceReads" ||
		rel == "internal/app/directory_derived_read.go" && name == "maintainDirectoryReads" ||
		rel == "internal/app/comparison_history.go" && name == "maintainComparisonHistoryRead" ||
		rel == "internal/app/shared_profile_commands.go" && name == "startSharedProfileVerification" ||
		rel == "internal/app/catalog_reload_commands.go" && name == "startCatalogReload" ||
		rel == "internal/app/catalog_source_execution.go" && name == "applyCatalogSource" ||
		rel == "internal/app/execution_configuration_commands.go" && name == "applyExecutionConfiguration" ||
		rel == "internal/app/catalog_write_commands.go" && name == "applyCatalogWrite"
}
func taskSettlementOwner(rel, name, key, capability string) bool {
	if rel == "internal/app/cli_ui_show.go" && name == "applyCLIShow" {
		return capability == "runTask"
	}
	if rel == "internal/cmdkernel/facts.go" && name == "AllowsTask" {
		return capability == "SettleCanceledTransaction"
	}
	if rel == "internal/app/app.go" {
		return slices.Contains([]string{"runTask", "completeTask", "applyTaskResult", "taskWithOptions", "taskWithExecutor", "fileTask", "taskRepo"}, name)
	}
	if updateTransactionScheduler(key) {
		return capability == "runTask" || capability == "SettleCanceledTransaction"
	}
	if capability != "runTask" {
		return false
	}
	return taskReadScheduler(rel, name)
}

func updateWriteCapability(name string) bool {
	return updateHealthCapability(name) || slices.Contains([]string{"PrepareLocal", "StageOnExit", "CaptureRecovery", "RevealRecovery", "revealer", "RecoveryRevealer", "PrepareReveal", "ValidReveal", "ApplyReveal", "ReleaseReveal", "updateRevealHost", "updateRecovery", "resolveUpdateRecovery", "updateRecoveryValid", "updateRecoveryTaskGuard", "applyUpdateRecovery", "Capture", "Bind", "NewNative", "checker", "UpdateChecker", "PrepareCheck", "ValidCheck", "ApplyCheck", "CurrentCheck", "RequestCheckCancel", "ReleaseCheck", "PrepareInstall", "ValidInstall", "ApplyInstall", "CurrentInstall", "RequestInstallCancel", "LockProgress", "ReleaseInstall", "updateHost", "updateCheckHost", "updateInstallHost", "updateInstallAdmission", "updateRun", "updateCancel", "updateCancelTarget", "prepareUpdateCancelTarget", "resolveUpdateCancel", "updateCancelValid", "updateCancelGuard", "lockUpdateCancellation", "applyUpdateCancelRequest", "releaseUpdateCancel", "updateCheck", "updateInstall", "resolveUpdateInstall", "updateInstallValid", "updateInstallTaskGuard", "applyUpdateInstall", "captureUpdateStateFiles", "updateBackend", "resolveUpdateCheck", "updateCheckValid", "updateCheckTaskGuard", "applyUpdateCheck"}, name)
}
func updateHealthCapability(name string) bool {
	return slices.Contains([]string{"Healthy", "beginTransaction", "health", "healthGeneration", "updateHealthLifetime", "finishWorkspaceStartup", "startUpdateHealth", "updateHealthLifetimeCurrent", "releaseUpdateHealth", "stopUpdateHealth", "installUpdateHealth"}, name)
}
func updateHealthOwner(rel, name, capability string) bool {
	if rel == "internal/app/app.go" && name == "Run" {
		return capability == "stopUpdateHealth"
	}
	if rel == "internal/app/session.go" && name == "nextOpen" {
		return capability == "finishWorkspaceStartup"
	}
	if rel == "internal/app/update_state.go" && name == "updateUIState" {
		return capability == "health"
	}
	return rel == "internal/app/update_health_lifetime.go" && slices.Contains([]string{"finishWorkspaceStartup", "startUpdateHealth", "updateHealthLifetimeCurrent", "releaseUpdateHealth", "stopUpdateHealth", "installUpdateHealth"}, name)
}
func updateExecutionOwner(rel, name string) bool {
	switch rel {
	case "internal/app/command_routes.go":
		return name == "prepareCancelCommand"
	case "internal/app/update_health_lifetime.go":
		return slices.Contains([]string{"finishWorkspaceStartup", "startUpdateHealth", "updateHealthLifetimeCurrent", "releaseUpdateHealth", "stopUpdateHealth", "installUpdateHealth"}, name)
	case "internal/app/update_recovery_commands.go":
		return slices.Contains([]string{"resolveUpdateRecovery", "updateRecoveryValid", "updateRecoveryTaskGuard", "applyUpdateRecovery"}, name)
	case "internal/app/update_commands.go":
		return slices.Contains([]string{"updateProjectionToken", "resolveUpdateCheck", "updateCheckValid", "updateCheckTaskGuard", "applyUpdateCheck"}, name)
	case "internal/app/update_cancel_commands.go":
		return slices.Contains([]string{"updateCancellationPending", "updateCancelToken", "prepareUpdateCancelTarget", "resolveUpdateCancel", "updateCancelValid", "updateCancelGuard", "lockUpdateCancellation", "applyUpdateCancelRequest", "releaseUpdateCancel"}, name)
	case "internal/app/task_cancel_commands.go":
		return slices.Contains([]string{"taskCancelGuard", "newTaskCancelExecution", "applyTaskCancel"}, name)
	case "internal/app/ui_command_execution.go":
		return name == "executeUICommand"
	case "internal/app/update_install_commands.go":
		return slices.Contains([]string{"resolveUpdateInstall", "updateInstallValid", "updateInstallTaskGuard", "applyUpdateInstall"}, name)
	case "internal/app/updates.go":
		return name == "initUpdates" || name == "captureUpdateStateFiles" || name == "updateCommandDisabled"
	case "internal/app/auxiliary_commands.go":
		return slices.Contains([]string{"resolveAuxiliary", "newAuxiliaryExecution", "applyAuxiliary"}, name)
	case "internal/app/history_location_execution.go":
		return name == "typedTaskGuard"
	case "internal/app/command_record.go":
		return name == "beginCommandRecord"
	case "internal/app/execution_binding.go":
		return name == "newExecutionBinding"
	}
	return false
}

func checkUpdateTypes(r *Report, rel string, gen *ast.GenDecl, imports []*ast.ImportSpec) {
	aliases := map[string]string{}
	for _, imp := range imports {
		path := literal(imp.Path)
		if !slices.Contains(updateAuthorityPackages, path) {
			continue
		}
		alias := filepath.Base(path)
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		aliases[alias] = path
		if alias == "." {
			r.Violations = append(r.Violations, "dot import hides update authority: "+rel)
		}
	}
	allowed := map[ast.Node]bool{}
	for _, spec := range gen.Specs {
		t, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		allowed[t.Name] = true
		st, ok := t.Type.(*ast.StructType)
		if !ok {
			continue
		}
		for _, field := range st.Fields.List {
			if id, ok := field.Type.(*ast.Ident); ok && len(field.Names) == 0 && updateAdapterEmbeds(rel+":"+t.Name.Name, id.Name) {
				allowed[id] = true
			}
			if len(field.Names) != 1 {
				continue
			}
			name := field.Names[0].Name
			expected := ""
			if rel == "internal/app/update_commands.go" {
				if t.Name.Name == "updateBackend" && name == "revealer" {
					expected = "Revealer"
				}
				if t.Name.Name == "updateBackend" && name == "checker" {
					expected = "Checker"
				}
				if t.Name.Name == "updateCheckHost" && name == "check" {
					expected = "Check"
				}
			}
			if rel == "internal/app/update_health_lifetime.go" && t.Name.Name == "updateHealthLifetime" && name == "scope" {
				expected = "Scope"
			}
			if rel == "internal/app/update_recovery_commands.go" && t.Name.Name == "updateRevealHost" && name == "reveal" {
				expected = "Reveal"
			}
			if rel == "internal/app/auxiliary_commands.go" && t.Name.Name == "auxiliaryIntent" && name == "updateRecovery" {
				expected = "Reveal"
			}
			if rel == "internal/app/auxiliary_commands.go" && t.Name.Name == "auxiliaryIntent" && name == "updateCheck" {
				expected = "Check"
			}
			if rel == "internal/app/update_cancel_commands.go" && t.Name.Name == "updateCancelTarget" {
				expected = map[string]string{"scope": "Scope", "check": "Check", "install": "Install"}[name]
			}
			if rel == "internal/app/task_cancel_commands.go" && t.Name.Name == "taskCancelIntent" && name == "updateCancel" {
				expected = "updateCancelTarget"
			}
			if rel == "internal/app/update_install_commands.go" && t.Name.Name == "updateInstallHost" && name == "install" {
				expected = "Install"
			}
			if rel == "internal/app/auxiliary_commands.go" && t.Name.Name == "auxiliaryIntent" && name == "updateInstall" {
				expected = "Install"
			}

			if rel == "internal/app/updates.go" && t.Name.Name == "updateState" {
				expected = map[string]string{"backend": "updateBackend", "health": "updateHealthLifetime", "revealControl": "RevealController", "checkControl": "Controller"}[name]
			}
			expr := field.Type
			if star, ok := expr.(*ast.StarExpr); ok {
				expr = star.X
			}
			if sel, ok := expr.(*ast.SelectorExpr); ok && expected == sel.Sel.Name {
				allowed[sel] = true
			}
			if id, ok := expr.(*ast.Ident); ok && expected == id.Name {
				allowed[id] = true
			}
		}
	}
	ast.Inspect(gen, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if alias, ok := sel.X.(*ast.Ident); ok {
				path := aliases[alias.Name]
				if (path == "xggit/internal/selfupdate" && slices.Contains([]string{"Scope", "RecoveryLocation"}, sel.Sel.Name) || path == "xggit/internal/updateexec" && slices.Contains([]string{"Native", "Checker", "Candidate", "Revealer"}, sel.Sel.Name) || path == updateControlPackage && updateControlAuthority(sel.Sel.Name)) && !allowed[sel] {
					r.Violations = append(r.Violations, "app type exposes update execution authority: "+rel+":"+sel.Sel.Name)
				}
			}
		}
		if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"updateBackend", "updateHost", "updateCheckHost", "updateRun", "updateRevealHost", "updateInstallHost", "updateInstallAdmission", "updateCancelTarget", "updateHealthLifetime"}, id.Name) && !allowed[id] {
			r.Violations = append(r.Violations, "app type exposes owned update capability: "+rel+":"+id.Name)
		}
		return true
	})
}

func titlebarWriteCapability(name string) bool {
	return slices.Contains([]string{"titlebarSettingsIntent", "withTitlebarConfiguration", "resolveTitlebarSettings", "applyTitlebarSettings", "coordinateToolbarUse"}, name)
}
func titlebarExecutionOwner(rel, name string) bool {
	return rel == "internal/app/titlebar_commands.go" || rel == "internal/app/auxiliary_commands.go" && slices.Contains([]string{"resolveAuxiliary", "newAuxiliaryExecution", "applyAuxiliary"}, name) || rel == "internal/app/panel_coordination.go" && name == "coordinateCommittedPanels" || rel == "internal/app/reading.go" && name == "readingSettings"
}
func checkTitlebarTypes(r *Report, rel string, gen *ast.GenDecl) {
	for _, spec := range gen.Specs {
		t, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		allowed := map[ast.Node]bool{t.Name: true}
		if rel == "internal/app/auxiliary_commands.go" && t.Name.Name == "auxiliaryIntent" {
			if st, ok := t.Type.(*ast.StructType); ok {
				for _, field := range st.Fields.List {
					if len(field.Names) == 1 && field.Names[0].Name == "titlebar" {
						if star, ok := field.Type.(*ast.StarExpr); ok {
							if id, ok := star.X.(*ast.Ident); ok && id.Name == "titlebarSettingsIntent" {
								allowed[id] = true
							}
						}
					}
				}
			}
		}
		ast.Inspect(t, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "titlebarSettingsIntent" && !allowed[id] {
				r.Violations = append(r.Violations, "app type exposes writable titlebar settings: "+rel+":"+t.Name.Name)
			}
			return true
		})
	}
}

func logMaintenanceCapability(name string) bool {
	return slices.Contains([]string{"CaptureMaintenance", "MaintenanceScope", "MaintenanceLease", "diagnosticMaintenanceIntent", "diagnosticMaintenanceHandoff", "logMaintenance", "resolveDiagnosticMaintenance", "diagnosticMaintenanceSceneCurrent", "diagnosticMaintenanceValid", "diagnosticMaintenanceTaskGuard", "applyDiagnosticMaintenance", "failDiagnosticMaintenance", "commitDiagnosticMaintenance", "installDiagnosticMaintenance", "publishDiagnosticMaintenanceRead"}, name)
}

func maintenanceExecutionOwner(rel, name string) bool {
	return rel == "internal/app/log_maintenance_commands.go" || rel == "internal/app/diagnostic_commands.go" && name == "validateDiagnosticCommand" || rel == "internal/app/auxiliary_commands.go" && slices.Contains([]string{"resolveAuxiliary", "newAuxiliaryExecution", "applyAuxiliary"}, name) || rel == "internal/app/history_location_execution.go" && name == "typedTaskGuard"
}

func checkMaintenanceTypes(r *Report, rel string, gen *ast.GenDecl, aliases map[string]bool) {
	for _, spec := range gen.Specs {
		t, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		allowed := map[ast.Node]bool{t.Name: true}
		if st, ok := t.Type.(*ast.StructType); ok {
			for _, field := range st.Fields.List {
				if len(field.Names) != 1 {
					continue
				}
				name := field.Names[0].Name
				approved := rel == "internal/app/auxiliary_commands.go" && t.Name.Name == "auxiliaryIntent" && name == "logMaintenance" || rel == "internal/app/log_maintenance_commands.go" && (t.Name.Name == "diagnosticMaintenanceIntent" && (name == "scope" || name == "handoff") || t.Name.Name == "diagnosticMaintenanceHandoff" && name == "lease")
				if !approved {
					continue
				}
				expr := field.Type
				if star, ok := expr.(*ast.StarExpr); ok && name != "scope" {
					expr = star.X
				}
				switch x := expr.(type) {
				case *ast.Ident:
					if name == "logMaintenance" && x.Name == "diagnosticMaintenanceIntent" || name == "handoff" && x.Name == "diagnosticMaintenanceHandoff" {
						allowed[x] = true
					}
				case *ast.SelectorExpr:
					if name == "scope" && x.Sel.Name == "MaintenanceScope" || name == "lease" && x.Sel.Name == "MaintenanceLease" {
						allowed[x.Sel] = true
					}
				}
			}
		}
		ast.Inspect(t, func(n ast.Node) bool {
			blocked := false
			if x, ok := n.(*ast.Ident); ok && (x.Name == "diagnosticMaintenanceIntent" || x.Name == "diagnosticMaintenanceHandoff") {
				blocked = !allowed[x]
			}
			if x, ok := n.(*ast.SelectorExpr); ok && (x.Sel.Name == "MaintenanceScope" || x.Sel.Name == "MaintenanceLease") {
				if a, ok := x.X.(*ast.Ident); ok && aliases[a.Name] {
					blocked = !allowed[x.Sel]
				}
			}
			if blocked {
				r.Violations = append(r.Violations, "app type exposes log maintenance authority: "+rel+":"+t.Name.Name)
			}
			return true
		})
	}
}

func LoadPolicy(path string) (Policy, error) {
	var p Policy
	b, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	err = d.Decode(&p)
	if err == nil {
		var extra any
		if trailing := d.Decode(&extra); trailing != io.EOF {
			err = fmt.Errorf("review manifest has trailing JSON")
		}
	}
	return p, err
}

// Check never blesses a new source snapshot. Reviewers must assign a reason and
// update only the affected entry after checking routing and state contracts.
func Check(r Report, p Policy) []string {
	issues := slices.Clone(r.Violations)
	if p.Version != 1 || r.Version != 1 {
		return []string{"unsupported audit version"}
	}
	seen := map[string]bool{}
	kinds := map[string]bool{"command-entry": true, "component": true, "lifecycle": true, "mixed": true, "execution": true}
	for _, f := range r.Functions {
		seen[f.Key] = true
		v, ok := p.Functions[f.Key]
		if !ok || v.Digest != f.Digest || !kinds[v.Kind] || strings.TrimSpace(v.Reason) == "" {
			issues = append(issues, "unreviewed/changed boundary: "+f.Key)
		}
	}
	for key := range p.Functions {
		if !seen[key] {
			issues = append(issues, "stale boundary review: "+key)
		}
	}
	seen = map[string]bool{}
	routes := map[string]bool{"dedicated": true, "compatibility": true, "mixed": true, "query": true}
	for _, c := range r.Commands {
		seen[c.ID] = true
		v, ok := p.Commands[c.ID]
		if !ok || !routes[v.Route] || strings.TrimSpace(v.Reason) == "" || v.Handler != c.Handler || v.Admission != c.Admission || v.Undo != c.Undo || v.Availability != c.Availability || v.State != c.State || v.Result != c.Result {
			issues = append(issues, "unreviewed command route: "+c.ID)
		}
		if c.Handler != "" {
			expected := "dedicated"
			if strings.HasPrefix(c.Handler, "query:") {
				expected = "query"
			}
			if v.Route != expected {
				issues = append(issues, "registered handler and reviewed route disagree: "+c.ID)
			}
		}
	}
	for id := range p.Commands {
		if !seen[id] {
			issues = append(issues, "stale command review: "+id)
		}
	}
	slices.Sort(issues)
	return issues
}

// Structural regressions for the audited B1-B6 seams cannot be approved merely
// by refreshing function hashes. New UI still needs the broader review gate.
func forbiddenViewWrites(name string) []string {
	switch name {
	case "view", "workspace", "detailContentView":
		return []string{"a.prefs.Sidebar", "a.prefs.History", "a.prefs.Files"}
	case "matchesView":
		return []string{"v.split", "p.searchReading.split"}
	case "activityButton", "activityPanel", "activityUpdateRow":
		return []string{"a.activity.open"}
	case "searchRecordsButton":
		return []string{"panel.open", "p.searchRecords.open"}
	case "mermaidViewWithCopier":
		return []string{"state.mode"}
	}
	return nil
}
