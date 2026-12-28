package commandaudit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// These edges are architectural contracts, independent of review digests.
// New adapters may authorize or reject a request, but cannot own a second
// comparison constructor, file list reader, or published path mapping.
var readingEdges = map[string][]string{
	"undo_commands.go:undoReplayGuard":                             {"Recheck", "ReplayCurrent", "historyOwnerGuard", "Matches"},
	"undo_commands.go:prepareUndoMove":                             {"OutputID", "PrepareMove", "Moving", "CheckContext"},
	"favorites_inverse.go:persistUndoFavorite":                     {"OutputID"},
	"workspace_commands.go:applyWorkspace":                         {"Recheck", "Handoff", "Effects", "ForUndo", "Commit", "install"},
	"detail_checkpoint.go:captureUnpublishedFile":                  {"FileCheckpoint", "detailFileBelongsToSelection", "WithoutFile", "writeFileTreeReadingFields", "writeReaderModeFields"},
	"reading_load.go:installReadingList":                           {"ListedTarget", "Visiting", "installTarget", "installFilesState"},
	"pages/load.go:ListedTarget":                                   {"Renamed", "Traits"},
	"task_cancel_commands.go:cancelPageRead":                       {"Stop", "AfterDetailCancellation", "clearCommitDetails"},
	"reading.go:syncReadingSettings":                               {"AppliedReading", "configurePageDiff"},
	"diff_options.go:configurePageDiff":                            {"effectiveReadingOptions", "WithPageContext"},
	"body/state.go:WithPageContext":                                {"EffectiveContext", "Reading"},
	"pages.go:refreshPage":                                         {"RefreshStep", "RepositoryRefresh", "DeferredRefresh", "Refreshed", "installPageMetadata", "restoreCommandPage"},
	"pages.go:refreshDetailPage":                                   {"RefreshDetail", "ReopenFile", "readCommandDetail", "loadFile"},
	"pages.go:prepareHistoryRefresh":                               {"awaitList", "CaptureReading"},
	"pages.go:filePage":                                            {"OpenFile", "WithQuery", "requestReadingVisit", "addReadingPage"},
	"pages.go:codeSearch":                                          {"OpenSearch", "WithDraft", "WithRevision"},
	"pages.go:stashPage":                                           {"StashComparisons", "OpenStash", "WithParts", "addReadingPage"},
	"body/reuse.go:Placement":                                      {"PlanPosition"},
	"reading_target.go:activateReadingTarget":                      {"Reveal", "preparePageOpen", "planReadingPosition", "publishReadLifecycle", "installReadingPosition"},
	"reading_target.go:openPreparedReading":                        {"VerifyReader", "PrepareNew", "whenReadingReady", "matchesReadingContent", "sameReadingTarget"},
	"reading_reuse.go:matchingReadingPage":                         {"MayWaitForReader", "sameReadingTarget", "matchesReadingContent"},
	"pages/reuse.go:MayWaitForReader":                              {"FixedRevision", "document", "pending"},
	"reading_model.go:readingKey":                                  {"pageIdentityFor", "KeyForReading"},
	"navigator/reading.go:ReadingKey":                              {"KeyForReading"},
	"navigator/reading.go:ChooseReader":                            {"SameRepository", "PreferReader"},
	"reading_model.go:matchesReading":                              {"Matches"},
	"reading_reuse.go:chooseReadingPage":                           {"ChooseReader"},
	"cli/object_reading.go:OnSide":                                 {"oldActive", "diffSource"},
	"reading_model.go:target":                                      {"readReadingDestinationFields", "Target"},
	"reading_model.go:saveTarget":                                  {"readReadingDestinationFields", "WithReading", "writeReadingDestinationFields"},
	"reading_model.go:persistentTarget":                            {"PersistentTarget"},
	"reading_model.go:navigationTarget":                            {"persistentTarget", "NavigationTarget"},
	"pages/reading.go:Target":                                      {"ForFile"},
	"reading_load.go:newReadingPage":                               {"newPage", "installReadingLoad"},
	"reading_load.go:readingSources":                               {"ResolveWorkingBase", "ReadFixedEnds", "Select"},
	"query_failure.go:queryRetryContext":                           {"historySourcePending", "listWaiting", "HasSubset", "Context"},
	"page_observation.go:observationKeys":                          {"observations", "Fingerprints"},
	"page_observation.go:observedSelection":                        {"observations", "SelectedIDs"},
	"read_lifecycle.go:readLifecycleGuard":                         {"BeforeReading", "catalogReloadTargetValid", "catalogActivationValid", "fixedFileFence", "matches", "commandJobRefs", "Origin", "liveOpenPageGuard", "Guard", "ReadingGuard", "RepositoryGuard"},
	"reading_fence.go:canActivateDestination":                      {"MayActivate", "current", "focusJobs"},
	"read_lifecycle.go:applyReadLifecycle":                         {"focusJobs", "readingFence"},
	"read_lifecycle.go:beginReadLifecycle":                         {"Target", "SetReadingTarget"},
	"history/resume.go:Resume":                                     {"Resolve"},
	"body/reading_restore.go:RestoredReading":                      {"Mutable", "MutableComparison", "WithSavedDocument", "RestoredPanel"},
	"body_checkpoint.go:restoreReadingPreview":                     {"MayRestore", "RestoredReading", "RestorablePreview", "installPreview", "DropReading"},
	"reader_commands.go:fieldKey":                                  {"ReaderFieldKey"},
	"palette/display.go:FieldKey":                                  {"ReaderFieldKey"},
	"command_sequence_context.go:sequenceLeafOwner":                {"Resolve", "commandNeedsPage", "Contains", "Present"},
	"command_sequence_context.go:captureSequenceContext":           {"Capture", "DestinationOf", "sequenceWorkspace", "catalogSessionMatches", "historyOwnerGuard"},
	"command_sequence_execution.go:executeUserSequence":            {"Prepare", "IssueText", "startSequencePlan"},
	"command_sequence_execution.go:startSequencePlan":              {"NewDriver", "Grouped", "Start", "closeSequencePanels", "Drive", "executionResult", "historyOwnerGuard"},
	"command_sequence_execution.go:newSequenceFrame":               {"New", "BeginTask", "FinishBody", "prepareCommandInvocation", "beginCommandRecord", "captureExecutionReceipts", "rememberCommandExecution"},
	"command_sequence_execution.go:executeSequenceLeaf":            {"checkSequenceInverse", "sequenceLeafOwner", "CheckGroup", "JSON", "dispatchSequenceStep"},
	"command_sequence_execution.go:Await":                          {"Execution", "Running", "Schedule", "prior"},
	"command_sequence_execution.go:CloseFrame":                     {"Running", "Close", "Terminate"},
	"command_sequence_execution.go:CancelChild":                    {"commandJobRefs", "Stop", "Cancel", "executionResult"},
	"command_sequence_execution.go:finishSequenceRun":              {"sealSequenceUndo", "WithFinished"},
	"command_sequence_model.go:sequenceDisabled":                   {"sequenceAdmission", "Disabled", "IssueText"},
	"command_sequence_undo.go:sequenceUndoPlan":                    {"GroupEntries", "InverseSteps"},
	"command_sequence_undo.go:checkSequenceInverse":                {"CheckInverse", "Matches"},
	"paired_preferences.go:markPairedSequenceEffect":               {"MarkPaired"},
	"sequence/admission.go:Prepare":                                {"blocked", "freeze", "Definition", "Inputs"},
	"sequence/driver.go:Capture":                                   {"hasEffects", "markStepEffect", "Committed"},
	"sequence/advance.go:advance":                                  {"Arguments", "Definition", "Inputs", "newFrame", "Invoke", "hasEffects", "Await", "Stop"},
	"sequence/advance.go:Drive":                                    {"Closing", "Stop", "resume", "pop", "advance"},
	"sequence/advance.go:resume":                                   {"Result", "Committed", "hasEffects", "outputs", "Stop"},
	"sequence/finish.go:Stop":                                      {"CancelChild", "hasEffects", "finishFrame", "finish"},
	"sequence/target.go:Resolve":                                   {"pageScoped", "RepositoryMatches", "PageMatches", "Available", "Present", "RepositoryKey", "PageKey", "Current"},
	"keyboard_host.go:prepareNativeKeyboardComponents":             {"VisibleComponents", "Components", "Sidebar", "PageTargets", "registerNativeKeyboard"},
	"keyboard_host.go:observedFocus":                               {"ObserveFocus"},
	"keyboard_host.go:updateKeyboardFocus":                         {"prepareNativeKeyboardComponents", "Checked", "Restorable", "Waiting", "FinishFocus", "Done"},
	"keyboard_pages.go:keyboardPlace":                              {"WithPage", "restorePending", "hasCommitTable", "Ready", "HasSubset"},
	"keyboard_pages.go:workspaceFocusIdentity":                     {"Identity", "fileBodyDocumentIdentity", "Row"},
	"keyboard_pages.go:keyboardSnapshot":                           {"Summary", "keyboardPlace", "observedFocus"},
	"keyboard/observation.go:WithPage":                             {"Traits", "diff", "source"},
	"keyboard/observation.go:Identity":                             {"Key", "body", "search"},
	"keyboard/components.go:PageTargets":                           {"Traits", "PageKey", "bind"},
	"application_preferences.go:keepSearchRecords":                 {"RememberAt"},
	"search/records.go:RememberAt":                                 {"Clone", "Remember"},
	"artifact_pages.go:artifactOrigin":                             {"OriginFor", "Lookup", "Selected"},
	"export/artifact.go:OriginFor":                                 {"Traits", "lookup"},
	"settings_host.go:settingsCLI":                                 {"Describe", "cliInstance", "UsageState", "FeedbackState"},
	"settings/view.go:Describe":                                    {"visible", "preview"},
	"settings_apply.go:Pending":                                    {"Ready", "SubmittedSettings", "write", "initializeSessionReadingOptions", "WithWindow"},
	"connections/submission.go:SubmittedSettings":                  {"Current", "With", "Write", "Form", "Closed", "PrepareReading", "install", "Close"},
	"updates_pages.go:captureUpdateStateFiles":                     {"workspaceSnapshot", "Encode", "Bounds", "IsMaximized", "IsFullScreen", "CaptureBackup", "StateFiles"},
	"updates/backup.go:StateFiles":                                 {"ReadFile", "Window", "Marshal", "Stat", "CollaborationBackup"},
	"app.go:preferenceData":                                        {"Encode", "Persisted"},
	"management_host.go:managementDestination":                     {"Destination", "Shown", "Open"},
	"management_host.go:consumeManagementReport":                   {"Decide", "managementDestination", "clearDraftRestore", "closeManagement", "beginManagementDraftRestore", "submitCollaboration", "invokeCommand"},
	"panels/management_action.go:Decide":                           {"visibleClient"},
	"about_host.go:consumeAboutActions":                            {"ResolveAction", "ExecuteUICommand", "AfterAction"},
	"updates_host.go:consumeUpdatesActions":                        {"ResolveAction", "ExecuteUICommand", "AfterAction", "ActionError"},
	"updates/view.go:ResolveAction":                                {"Resolve"},
	"about/actions.go:ResolveAction":                               {"Token", "EncodeArgs", "Marshal"},
	"palette_host.go:paletteIntent":                                {"Effect", "Guarded", "Check", "Writes", "Persist", "Native", "Apply", "Place", "mountCommandText", "definitionText", "readerMount", "requestReaderFocus"},
	"palette/change.go:Place":                                      {"BindPage", "ShowOutput", "Remove", "Update", "Find"},
	"palette_host.go:Coordinate":                                   {"Opening", "paletteIntent", "finishPanelOpen", "coordinateAuxiliary"},
	"panel_open_commands.go:panelOpenKey":                          {"Key", "OpeningKey", "liveOpenPageGuard", "commandSite"},
	"panel_open_commands.go:Open":                                  {"FillSettings", "Prepared", "Opening", "Unavailable", "finishPanelOpen", "coordinateAuxiliary"},
	"panel_open_commands.go:applyPanelOpen":                        {"panelOpenKey", "valid", "Valid", "Load", "Result", "Stops", "CommitGuard", "Install", "Settle", "StopReading", "Publication"},
	"panels/opening.go:Key":                                        {"Panel", "Diagnostic", "Settings", "SSH", "Commands", "Updates", "Key"},
	"panels/opening.go:Publication":                                {"RequestCancellation", "DeferVersionFocus", "Show", "Yield", "In", "current"},
	"draft_commands.go:draftFormState":                             {"draftSources", "Read"},
	"draft_commands.go:draftFormStates":                            {"draftSources", "All", "Shown", "Profile"},
	"draft_commands.go:EditDraft":                                  {"PrepareDraft", "setCatalogPath", "setSSHForm", "coordinateAuxiliary"},
	"panels/draft_view.go:Read":                                    {"Theme", "Local", "SSH", "Entry", "Profile", "draftForm"},
	"panels/draft_view.go:draftForm":                               {"DraftToken", "Key", "Clone"},
	"panels/draft_view.go:PrepareDraft":                            {"With", "DraftFact", "Set"},
	"panel_coordination.go:preparePanelCoordination":               {"Admit", "observedWindows", "FollowReplay", "BindReplay", "historyOwnerGuard", "Attach", "Detach", "coordinateCommittedPanels"},
	"panel_coordination.go:coordinateCommittedPanels":              {"Next", "DismissNavigator", "OpenedUtility", "DismissSettings", "DismissActivity", "navigationEffectPage", "panelNavigationReady", "ReplayReady", "closeReplayedSearchRecords", "coordinateToolbarUse"},
	"panel_coordination.go:closeReplayedSearchRecords":             {"Match", "liveHistoryGuard", "Matches", "CloseAfterReplay", "CommitGuard"},
	"toolbar_use.go:coordinateToolbarUse":                          {"CheckContext", "UseEffect", "Learn", "RequireEffects", "persistPrefs", "CommitGuard"},
	"panels/follow.go:DismissActivity":                             {"navigationPanelCommand", "ready"},
	"settings/toolbar.go:UseEffect":                                {"OpenerOf", "In"},
	"command_projection.go:projectCommandPanel":                    {"commandPanelObservation", "Describe", "Fill", "formDefinition", "uiStateToken", "panelCommandArguments", "projectCommandBody"},
	"command_projection.go:commandExecutionContext":                {"observeState", "RevisionReaders", "Choices", "ExecutionContext"},
	"palette/panel_display.go:Fill":                                {"Shows", "Suggestions", "Lifetime", "EnumLabel"},
	"command_projection.go:projectCommandBody":                     {"readerMount", "Describe"},
	"command_projection.go:commandProjection":                      {"projectCommandLibrary", "projectCommandPanel", "Labels", "IconNames"},
	"command_projection.go:projectCommandLibrary":                  {"ProjectLibrary", "commandWindow", "commandObservationSpecs", "builtinCommandSpec", "definitionText", "projectCommandBody"},
	"palette/library_display.go:ProjectLibrary":                    {"Match", "Draft", "DraftToken", "describeEditor", "describeUser", "describeBuiltin"},
	"palette/library_display.go:describeEditor":                    {"Check", "RunDisabled", "ShortcutLabel", "DiagnosticOffset", "IssueText"},
	"command_host.go:acceptCommandSource":                          {"SourceFields", "invokeCommand", "SourceResult", "commandFrameValid", "SameDraft", "SourceOutcome"},
	"command_host.go:consumeCommandReport":                         {"Plan", "InputKeys", "commandFrameValid", "acceptCommandSource", "ChangedFolds", "ExecuteUICommand", "executePanelRequest", "UICommandResult"},
	"palette/actions.go:Plan":                                      {"ContainsFunc", "Marshal", "FormToken"},
	"palette/native_report.go:SourceFields":                        {"Marshal"},
	"ui_command_panel.go:commandFormDisabled":                      {"Disabled", "commandOwnerPage", "commandNeedsPage", "panelCommandArguments", "commandTarget"},
	"ui_command_panel.go:panelOwnerContext":                        {"Context", "commandOwnerPage", "sidebarContext"},
	"palette/target.go:Disabled":                                   {"Decode", "NeedsPage", "Page", "PageTarget", "Repository", "Current"},
	"command_component_reading.go:commandBodyBinding":              {"BodyBinding", "readerMount"},
	"command_component_reading.go:installCommandComponentReading":  {"commandBodyBinding", "PlacedReading", "WithReading"},
	"command_component_reading.go:captureCommandLayout":            {"Readings", "CaptureScroll", "captureCommandNativeReading"},
	"palette/component_reading.go:PlacedReading":                   {"ValidateSourceReading", "Placed"},
	"palette/component_reading.go:CaptureScroll":                   {"ValidScroll", "Open"},
	"command_result_observation.go:maintainCommandPanelResult":     {"PollResult", "UICommandResult", "publishCommandPanelObservation"},
	"command_result_observation.go:publishCommandPanelObservation": {"Current", "setCommandPanelResult"},
	"command_output.go:setCommandPanelResult":                      {"RevisionReaders", "WithOutput", "mountCommandText"},
	"palette/publication.go:WithOutput":                            {"WithResult", "NewCodeText", "WithReading"},
	"command_text.go:definitionText":                               {"DefinitionIndex"},
	"copy_targets.go:copyPath":                                     {"VisiblePath", "Listed", "IsFolder"},
	"copy_targets.go:copyHeaderValues":                             {"HeaderOptions", "DiffView", "fileBodyReadingValue", "fileBodyDiffOptions", "fileBodyDocumentIdentity"},
	"clipboard_commands.go:clipboardChoices":                       {"commandOwnerPage", "copyHeaderValues", "historyConditions"},
	"clipboard/suggestions.go:suggestions":                         {"MetadataKind"},
	"clipboard/options.go:HeaderOptions":                           {"Header", "Headers"},
	"history/condition_text.go:ConditionText":                      {"Terms", "Find", "Of", "Format"},
	"command_form_candidates.go:commandSuggestions":                {"Candidates", "SuggestPaths"},
	"command_form_suggestions.go:registerSuggestions":              {"BusyJobNames", "SuggestScope", "SuggestFolds", "RecentLabel"},
	"palette/candidates.go:Candidates":                             {"NewSuggestions", "commits", "Values", "pathSuggestions"},
	"command_form_fields.go:panelCommandArguments":                 {"Arguments", "Shows"},

	"ui_command_persistence.go:restoreCommandPanel":      {"SavedFields", "Restore", "UIState", "RestoredState", "RestoreReading", "RebuildOutput"},
	"palette/publication.go:SavedFields":                 {"FormValues", "lookup", "user", "normalizer"},
	"palette/fields.go:FormValues":                       {"Kind"},
	"command_metadata.go:commandDefinitionInfo":          {"BuiltinInfo", "info", "query"},
	"command_library.go:formDefinition":                  {"FormDefinition", "findCommand", "commandDefinitionInfo"},
	"command_forms.go:lookupCommandSchema":               {"Schema", "commandDefinitionInfo", "commandNeedsPage"},
	"command_forms.go:commandNeedsForm":                  {"NeedsForm"},
	"command_definition_shortcuts.go:userShortcutState":  {"EntryCount", "ShortcutAt", "UserShortcuts"},
	"keyboard/user_shortcuts.go:UserShortcuts":           {"ParseChord", "SortFunc"},
	"palette/specification.go:FormDefinition":            {"Parameters", "entry"},
	"ui_summary_repository.go:navState":                  {"Describe"},
	"navigator/observation.go:Describe":                  {"Index", "Len", "Can", "At", "Stop", "ID"},
	"ui_summary_app.go:summarizeJobs":                    {"JobStates", "Info", "taskCancelRequest", "lifecycleOf"},
	"ui_state.go:observeState":                           {"Collect", "Fill", "observeRevision", "Display"},
	"cli/workspace.go:Collect":                           {"PageCount", "Repository", "Page", "Result", "Fill"},
	"cli/workspace.go:Display":                           {"frame", "Fill"},
	"object_ui.go:readObjectPage":                        {"cliAccess", "cliUIState", "displayedReading", "displayedHistory", "objectHistoryList", "objectFiles", "DescribePage"},
	"object_ui.go:objectFiles":                           {"displayedFiles", "listedTarget", "Options", "Count", "InOrder", "Highlighted", "Row", "FixedAddress"},
	"cli/object_files.go:Items":                          {"ObjectListPage", "InOrder", "Highlighted", "Row", "Address"},
	"cli/object_page.go:links":                           {"FixedAddress", "GitAddress"},
	"cli/object_page.go:DescribePage":                    {"links", "History", "List", "Files", "Body", "Viewport"},
	"cli/object_tabs.go:Route":                           {"commandFor", "position", "read", "submit"},
	"cli/object_tabs.go:commandFor":                      {"File", "Commit", "position"},
	"object_ui.go:selectionToken":                        {"SelectionToken", "fileBodyComponentPose"},
	"object_ui.go:checkObjectView":                       {"CheckObjectView", "cliViewToken", "selectionToken"},
	"object_ui.go:submitObject":                          {"ExecuteUICommand", "Record", "objectResult"},
	"object_ui.go:objectCurrent":                         {"CurrentObject", "displayedFiles"},
	"cli/object_log.go:Result":                           {"Contains", "lookup", "current", "at"},
	"cli/object_command.go:CheckObjectView":              {"view", "selection"},
	"cli/object_body.go:Body":                            {"Selections", "CommentLines", "Snapshot", "rangeLines", "FixedAddress"},
	"cli/object_viewport.go:Viewport":                    {"viewportNumbers", "TextSnapshot", "CommentLines", "visibleLines"},
	"object_ui.go:mountedViewportRows":                   {"fileBodyComponentPose", "ViewportRows"},
	"object_ui.go:objectViewportRows":                    {"mountedViewportRows", "ViewportRows"},
	"cli/object_git.go:PlanGit":                          {"At", "bind", "scope"},
	"cli/object_git.go:FinishGit":                        {"Current", "Remember", "Check", "Submit"},
	"object_git.go:finishObjectGit":                      {"FinishGit", "cliSources", "cliViewToken"},
	"cli/object_reading.go:FixedAddress":                 {"FixedRevision", "FixedDiffAddress", "GitAddress"},
	"object_history.go:objectHistory":                    {"ObjectHistory", "pageReferenceScopeState"},
	"object_history.go:objectHistoryList":                {"HistoryList"},
	"cli/object_history.go:HistoryList":                  {"metadata", "isSelected", "GitAddress"},
	"object.go:queryObject":                              {"automationOnUI", "DecodeObject", "Dispatch", "planObjectGit", "Read", "ObjectAccess", "Describe", "finishObjectGit"},
	"cli/object_dispatch.go:Dispatch":                    {"ObjectAccess", "Check", "objectAddress", "Git"},
	"cli/object_dispatch.go:objectAddress":               {"lookup", "Contains"},
	"cli/object_catalog.go:CatalogRepositories":          {"Snapshot", "CLINames", "Location", "Clone"},
	"cli/object_app.go:Collaboration":                    {"DiscussionRef", "Receipt", "LocalReceipt"},
	"cli/view.go:ProjectSelection":                       {"CanReadSelection", "CanReadTargets", "selection", "regions"},
	"cli/view.go:ProjectReading":                         {"displayed", "highlighted"},
	"cli/view.go:ResolvePage":                            {"Allowed", "ID", "Current", "Count"},
	"cli/view.go:Token":                                  {"Key"},
	"cli_ui_state.go:cliUIPage":                          {"ResolvePage", "cliUIRepository"},
	"cli_ui_state.go:cliViewSearch":                      {"ProjectSearch", "cliUIFindView", "cliHistorySearch"},
	"cli/view_sections.go:ProjectSearch":                 {"CanWrite", "observe", "describe"},
	"cli_ui_state.go:cliViewJobs":                        {"ProjectJobs", "displayedHistory", "historyWindow", "jobRefs"},
	"cli_commands.go:show":                               {"owner", "ShowCommand", "prepareShowIntent"},
	"cli_commands.go:Coordinate":                         {"Auxiliary", "Apply", "coordinateAuxiliary"},
	"cli/handoff.go:ShowCommand":                         {"CheckShow", "View"},
	"automation_projection.go:publicResult":              {"PublicResult", "Execution", "executionResult"},
	"cli/projection.go:PublicResult":                     {"lookup", "ProjectResult"},
	"cli/binding.go:forRef":                              {"IsGitRef", "Default", "Reference"},
	"cli/source_read.go:Prepare":                         {"Target", "forRef", "bind"},
	"cli_ui_show.go:prepareShowIntent":                   {"handoffCollaborationInput", "Executor", "newExecutionBinding"},
	"cli_ui_show.go:applyCLIShow":                        {"Begin", "cliShowCurrent", "openTodoPageDestination", "revealCLILine", "runTask", "readCLIShow", "handoffCollaborationInput", "installCLIShow", "SettleShow", "WithView", "Rejected"},
	"cli_ui_show.go:cliShowResult":                       {"Result", "objectCurrent", "objectViewportRows", "Execution", "lifecycleOf"},
	"cli/show_plan.go:PlanShow":                          {"ShowAvailability", "CompositeReference", "prepareItem", "Object", "Target", "RequiresDiffLine", "forRef"},
	"cli/show_plan.go:prepareItem":                       {"DescribeTodoItem", "Default", "SavedTodoTarget"},
	"cli/show_plan.go:Current":                           {"live", "current", "check"},
	"cli/show_log.go:Result":                             {"SameActor", "CanWrite", "allowed", "lookup", "Contains", "ticket"},
	"todo_item_navigation.go:resolveTodoItemOpen":        {"Item", "LocalItem", "prepareShowIntent"},
	"todo_item_navigation.go:todoItemDestinationCurrent": {"Published", "ItemCurrent"},
	"cli/show_read.go:ReadShow":                          {"ForFile", "WithComparison", "Read", "Open", "Commit", "prepare", "validate"},
	"cli/show_read.go:validate":                          {"RequiresDiffLine", "DiffRow", "ValidateReading"},
	"cli_ui_find.go:cliUIFindResult":                     {"Accepts", "Result", "cliSearchResponse", "cliUIPage"},
	"cli_ui_find.go:cliListSearchInputPending":           {"InputPending", "pendingDiscussionSearch", "QueryPending"},
	"cli/find_command.go:PlanFind":                       {"pending", "history", "EncodeArgs", "Marshal"},
	"cli/find_view.go:FindAvailability":                  {"CanWrite", "Editable", "Index"},
	"cli/find_view.go:WithPosition":                      {"table", "list", "Ref"},
	"cli/find_summary.go:SearchResponse":                 {"Response", "background", "filterView", "locate"},
	"cli/find_guard.go:TodoToken":                        {"Key"},
	"cli/find_guard.go:CompareToken":                     {"Key"},
	"cli/find_guard.go:Token":                            {"Key"},
	"cli/find_summary.go:DescribeFilter":                 {"FilterDescription", "Progress"},
	"cli/find_command.go:HistoryCommand":                 {"action", "cancel"},
	"cli_marks.go:submitCLIMark":                         {"ExecuteUICommand", "Arguments", "Result"},
	"cli/mark_target.go:MarkTarget":                      {"Reference", "Current", "FixedSource", "LineHash", "SameLine"},
	"cli/mark_plan.go:PlanMark":                          {"SameActor", "Allowed", "Matches", "BuildGroup"},
	"cli_marks.go:cliMark":                               {"PlanMark", "ReserveMarkNumbers", "submitCLIMark"},
	"readtarget/target.go:LoadedDiffSource":              {"DiffSource", "FixedRevision"},
	"cli/selection.go:SelectionReference":                {"AnchorTarget", "FixedSource", "CLISourcePath", "LineHash", "ReadingDigests"},
	"cli/selection.go:diffSpan":                          {"CommentLines"},
	"cli/selection.go:SelectedTargets":                   {"Selection"},
	"cli/selection.go:Snapshot":                          {"TextSnapshot"},
	"filereading/model.go:TextSnapshot":                  {"buffer", "Snapshot"},
	"cli_ui_state.go:cliUISelection":                     {"fileBodyComponentPose", "Selections", "SelectedTargets", "cliSelectionReference"},
	"history_filter.go:historyFilter":                    {"historySourcePending", "retryQueryDisabled"},
	"query_failure.go:retryQueryDisabled":                {"queryRetryContext", "RetryDisabled"},
	"history_search_bar.go:historySearchBar":             {"historyFilter"},
	"shell_progress.go:shellProgress":                    {"historyFilter"},
	"history_background.go:backgroundPlan":               {"historyFilter"},
	"cli_ui_find.go:cliUIFindAvailability":               {"historyFilter", "FindAvailability", "todoFindProjection"},
	"cli_history_search.go:cliHistoryCommand":            {"historyFilter", "HistoryCommand", "cancelArguments"},
	"cli_history_search.go:cliBackground":                {"historyFilter", "Describe", "backgroundStatus"},
	"reading_model.go:displayedReading":                  {"readingOnSide"},
	"reading_model.go:readingOnSide":                     {"automationDiffSource", "OnSide", "fileBodyReadingValue"},
	"cli_marks.go:cliMarkTarget":                         {"MarkTarget", "readingOnSide", "collaborationLineAnchor", "SameAnchor", "Current"},
	"cli_ui_state.go:cliSelectionReference":              {"readingOnSide", "SelectionReference", "collaborationLineAnchor"},
	"object_ui.go:objectUI":                              {"Route", "displayedHistory", "adjacent", "displayedFiles", "Adjacent", "submitObject", "readObjectPage"},
	"object_ui.go:objectBody":                            {"readingOnSide", "Body", "fileBodyComponentPose"},
	"object_ui.go:objectViewport":                        {"readingOnSide", "Viewport"},
	"history_table.go:displayedHistory":                  {"historyListProjection", "findInHistoryList", "filteredHistoryList", "historyGraphCursor"},
	"history_projection.go:projectHistory":               {"historyFilter", "displayedHistory", "DeferHighlights", "Highlight", "WithLocate", "historyLocate", "Position", "canStep"},
	"history_scan.go:advanceHistoryScan":                 {"Reconcile", "Advance", "Scan", "Read", "Delivered", "PreviewCurrent", "ownsLocateScan", "checkAction", "planLocateMove", "applyLocateMove"},
	"history/move.go:Plan":                               {"Position", "Offset", "Step"},
	"history/move.go:At":                                 {"Lookup", "NeedsPreview"},
	"history/move.go:PreviewCurrent":                     {"CheckCurrent", "Lookup", "NeedsPreview", "Position"},
	"history_locate.go:locateSteps":                      {"FindSteps", "NeedsLocal", "WithLocal"},
	"history/scan.go:Read":                               {"Resolve", "MatchTerms", "Membership"},
	"history/location.go:Read":                           {"Refreshed", "prepareHistoryLocation"},
	"history/read.go:Load":                               {"ReadWindow", "Advance", "RememberLoadedFilter"},
	"history/range.go:Refreshed":                         {"ReadMetadata", "Resolve"},
	"history_scan.go:readFindTarget":                     {"Jump", "Extend", "ownsLocateScan", "revealFindHit"},
	"history_scan.go:readFindPreview":                    {"ownsLocateScan"},
	"history_locate.go:historyLocate":                    {"historyFilter", "resolveLocate", "completeLocate", "CanceledFor", "scanMatches", "Status"},
	"history_locate.go:completeLocate":                   {"Complete"},
	"history_locate.go:historyLocateAction":              {"historyLocate", "checkAction", "planLocateMove", "After", "applyLocateMove"},
	"history_locate.go:planLocateMove":                   {"locateSteps", "Plan", "At"},
	"history_locate.go:applyLocateMove":                  {"ensureLocateScan", "revealFindHit"},
	"history_locate.go:canStepHistoryFind":               {"historyLocate", "locateSteps", "canStep"},
	"history_search_bar.go:historySearchState":           {"historyFilter", "historyLocate", "incomplete"},
	"history_read_result.go:beginHistoryRead":            {"PrepareRead", "Load", "invalidateLocateIndex"},
	"keyboard_pages.go:Step":                             {"canStepHistoryFind"},

	"history_commands.go:Coordinate":                 {"CheckSearch", "resolveSearchLocation", "prepareHistoryCommand", "coordinateRead"},
	"history_read_commands.go:prepareHistoryCommand": {"readingOrigin", "guardPageRead", "finishReadPreparation", "prepareHistoryInputs"},
	"command_form_fields.go:registerFormFields":      {"TermField", "ByMode"},
	"history/find.go:PrepareFind":                    {"EditEffectiveTerms", "Resolve", "Change", "MoveEditing", "FindSummary"},
	"history/local.go:Search":                        {"NewFindMatcher", "Index", "localHits"},
	"history/tracker.go:Reconcile":                   {"CanceledFor"},
	"history/tracker.go:Owns":                        {"Matches"},
	"history/enrichment.go:Starting":                 {"Generation", "CompleteMessages"},
	"history/enrichment.go:Failed":                   {"Retry"},
	"history/terms.go:TermField":                     {"fieldsForTermEdit"},
	"history/inputs.go:PrepareInputs":                {"filterTermChange", "PrepareInputs", "inputsFor"},
	"history_commands.go:historyConditionsFor":       {"historyFilter", "dynamicReferences", "restoreUnfinished"},
	"history/scan.go:Extend":                         {"Resolve", "ReadFindWindow"},
	"history/requests.go:prepareHistorySearch":       {"ValidateEdit", "Coordinate"},
	"history/terms.go:ValidateEdit":                  {"fieldsForTermEdit"},
	"history_input_commands.go:prepareHistoryInputs": {"historyConditionsFor", "PrepareInputs", "conditionBase"},
	"list_find.go:historyFindPlan":                   {"historyFilter", "checkEdit", "historyLocateAction", "dropLocateMove", "ValidateEdit", "PrepareFind"},
	"history/terms.go:filterTermChange":              {"EditEffectiveTerms", "Change", "Resolve", "Append"},
	"history/terms.go:EditEffectiveTerms":            {"applyTermEdit"},
	"history/terms.go:applyTermEdit":                 {"Parse", "Append", "Change"},
	"searchterm/edit.go:Change":                      {"Index", "Append", "replacementTerm", "changeGroup", "deleteTerms", "ValidateTerms"},
	"searchterm/find.go:draftTerms":                  {"replacementTerm", "Append"},

	"list_find.go:findInHistoryList":                        {"completeLocate", "ResolvedResult", "Search"},
	"cli_local.go:prepareLocalRequest":                      {"cliAccess", "cliFindGuard", "cliViewToken"},
	"cli_find_guard.go:cliFindGuard":                        {"cliUIFindAvailability", "historyOwner", "pageMountScene", "historyListProjection", "activeHistoryFind", "historyLocate", "cliHistoryFindToken", "todoFindProjection", "TodoToken", "CompareToken"},
	"cli_find_guard.go:cliHistoryFindToken":                 {"historyInputSnapshot", "historyFilter", "historyBackgroundGeneration", "Token", "NavigationQueryToken", "observations"},
	"cli_ui_find.go:cliUIFindView":                          {"cliFindGuard", "findInHistoryList", "Position", "WithPosition", "todoFindResults"},
	"cli_ui_find.go:cliUIFind":                              {"cliFindGuard", "cliListSearchInputPending", "ExecuteUICommand", "PlanFind", "AcceptedSearch", "FindFailure", "cliUIPage"},
	"history_background.go:advanceHistoryWorkers":           {"Starting", "Advance", "Current", "Batch", "Extended"},
	"cli_ui_find.go:cliSearchResponse":                      {"historyFilter", "historyLocate", "SearchResponse"},
	"cli_history_search.go:cliHistorySearch":                {"historyFilter", "historyLocate", "cliFilter", "cliLocate", "Describe"},
	"comparison_pages.go:comparisonListCommit":              {"displayedHistory"},
	"cli_ui_show.go:cliShow":                                {"PlanShow", "cliMarkTarget", "ExecuteUICommand", "Record", "cliShowResult", "cliUIPage"},
	"detail/request.go:ForSide":                             {"WithSide"},
	"detail_read_result.go:readFileSide":                    {"ForSide", "beginDetailRead"},
	"pages/load.go:SelectSide":                              {"WithSide"},
	"cli_ui_show.go:readCLIShow":                            {"ReadShow", "SelectSide", "Prepare", "readingSources"},
	"reading_target.go:planReadingPosition":                 {"Placement", "fileBodyReadingValue", "fileBodyDiffOptions"},
	"filereading/position.go:PlanPosition":                  {"DiffRow", "PlanReader"},
	"filereading/position.go:DiffRow":                       {"CommentLines"},
	"reading_reuse.go:matchesReadingContent":                {"SameDocument", "MatchesContent"},
	"navigator/reading.go:KeyForReading":                    {"ReadingLocator"},
	"reading_model.go:configureReading":                     {"Configured", "installTarget"},
	"reading_model.go:installTarget":                        {"FileTitle", "WithTarget"},
	"page_restore_read.go:restoreDetailPage":                {"StandaloneWorktreeFile", "readRestoredDetail"},
	"pages/refresh.go:RefreshesSingleFile":                  {"StandaloneWorktreeFile"},
	"external_pages.go:readExternalPage":                    {"StandaloneWorktreeFile", "prepareDetailRead"},
	"cli_ui_show.go:installCLIShow":                         {"newReadingPage", "openPreparedReading"},
	"cli_ui_state.go:cliDisplayedTarget":                    {"displayedReading"},
	"cli_ui_state.go:cliViewToken":                          {"displayedReading", "ComparisonRows", "historyReadingRowsToken", "Token", "ViewRows"},
	"result_navigation.go:openMatchedFile":                  {"newReadingPage", "openPreparedReading", "Prepare", "readingSources"},
	"page_destination.go:Pin":                               {"newReadingPage", "addReadingPage", "Pinned"},
	"page_creation_commands.go:openSubmodulePage":           {"newReadingPage", "addReadingPage"},
	"navigator_recent_typed.go:reopenComparison":            {"Prepare", "readingSources", "installReadingLoad"},
	"navigator_recent_typed.go:rebuildRecentTypedPage":      {"readingStillCurrent", "matchesReading", "ReadingKey"},
	"navigator_recent.go:recentPageMatch":                   {"chooseReadingPage", "ReadingKey", "matchesReading"},
	"navigator_page_identity.go:recentPageIndex":            {"readingKey", "PreferReader"},
	"reading_reuse.go:sameReadingTarget":                    {"readingKey", "matchesReading", "SameReader", "ReusableFile", "Explicit"},
	"reading_reuse.go:whenReadingReady":                     {"readingStillCurrent", "InspectReader", "WaitForReader", "AlsoObserve", "Matches"},
	"pages/load.go:Prepare":                                 {"ListRequest", "Select", "FileRequest", "ResolveWorkingBase", "CheckReadHead", "ReadFixedEnds"},
	"reading_load.go:installReadingLoad":                    {"installTarget", "installComparisonEnds", "installReadingList"},
	"detail_read_result.go:prepareDetailRead":               {"ForList", "ForTree"},
	"detail/request.go:ForList":                             {"ListRequest"},
	"detail_read_result.go:beginDetailRead":                 {"Load", "Verified"},
	"detail/read.go:Load":                                   {"FileRequest", "Select", "ResolveWorkingBase", "CheckWorkingFileBase"},
	"detail/read.go:Verified":                               {"CheckReadHead"},
	"detail_read_result.go:installDetailResult":             {"installComparisonEnds", "installReadingList", "installTarget"},
	"page_checkpoint.go:captureReadingDestination":          {"persistentTarget", "saveTarget"},
	"page_checkpoint.go:installReadingDestination":          {"target", "installTarget"},
	"page_visits.go:currentVisit":                           {"persistentTarget"},
	"page_visits.go:applyVisit":                             {"installTarget"},
	"navigation.go:sameVisit":                               {"Stop", "Same"},
	"navigation.go:sameVisitTarget":                         {"Stop", "SameTarget"},
	"navigator/trail.go:Same":                               {"SameTarget", "FilterQuery"},
	"navigator/trail.go:SameTarget":                         {"SameHeadScopedTarget"},
	"navigator/trail.go:Push":                               {"Stop", "Same", "FilledBy", "Replaced"},
	"navigator/trail.go:Reconciles":                         {"Same", "FilledBy", "SameTarget"},
	"navigator/state.go:Presentation":                       {"Capture", "Refresh"},
	"navigation_host.go:prepareNavigatorPresentation":       {"Presentation", "Context"},
	"sidebar_reference_read.go:sidebarReferenceReadCurrent": {"Reading", "sidebarReferenceKey"},
	"sidebar_reference_read.go:installSidebarReferenceRead": {"sidebarReferenceReadCurrent", "Delivered"},
	"sidebar_commands.go:resolveSidebarInteraction":         {"Prepare", "Targets", "sidebarPageToken"},
	"sidebar_commands.go:applySidebarInteraction":           {"sidebarInteractionGuard", "Effects", "Install", "Commit"},
	"sidebar/interaction.go:Prepare":                        {"Prepare", "snapshotRows", "KeyMatches", "describeInteraction"},
	"sidebar/interaction.go:snapshotRows":                   {"RowKey"},
	"sidebar/cursor.go:EffectiveCursor":                     {"CursorIndex", "RowKey"},
	"sidebar/cursor.go:CursorIndex":                         {"KeyMatches"},
	"navigation_input_commands.go:Panel":                    {"Prepare", "Set"},
	"page_visits.go:visitAlreadyObserved":                   {"sameVisitTarget"},
	"navigation.go:pushVisit":                               {"freezeVisit", "shareWindow", "Push"},
	"navigation_receipts.go:reconcileNavigationPage":        {"Stop", "Reconciles", "replaceVisit"},
	"navigation_receipts.go:updateNavigationReading":        {"sameVisit", "currentVisit", "replaceVisit"},
	"navigation_receipts.go:consumeNavigationReceipt":       {"updateNavigationReading"},
	"navigator_checkpoint.go:captureTrail":                  {"saveTarget"},
	"file_selection_execution.go:FilePage":                  {"captureReadingSelection"},
	"body/selection.go:live":                                {"matches", "SameComparison"},
	"file_selection_execution.go:BeginFile":                 {"SelectionRead", "runTask"},
	"body/selection.go:SelectionRead":                       {"FileRequest", "Select", "CheckWorkingFileBase"},
	"reading_fence.go:readingFence":                         {"captureReadingSelection"},
	"reading_fence.go:current":                              {"Matches", "resultSelectionToken"},
	"comparison_pages.go:ShowConfigured":                    {"configureReading"},
	"comparison_pages.go:ShowCompared":                      {"installTarget"},
	"fixed_file_commands.go:fixedFileFence":                 {"current"},
	"cli_ui_show.go:cliShowCurrent":                         {"current", "Current", "cliSources"},
	"automation_context.go:automationDiffSource":            {"LoadedDiffSource"},

	// File rows and the applied history range must agree across adapters.
	"file_list.go:displayedFiles":                          {"filesPage", "fileRequestState", "detailTargetPending"},
	"file_list.go:listedTarget":                            {"FileSource"},
	"files/observe.go:Adjacent":                            {"InOrder"},
	"filetree_projection.go:projectFileTree":               {"displayedFiles", "Rows", "View"},
	"files/view.go:Rows":                                   {"Row"},
	"cli_ui_state.go:cliUIState":                           {"cliUIPage", "Fill"},
	"cli_ui_state.go:cliViewReading":                       {"displayedFiles", "ProjectReading", "cliDisplayedTarget"},
	"cli_ui_state.go:cliViewStatus":                        {"sourceRefreshing", "restoreUnfinished", "ProjectStatus", "PlacePending"},
	"cli_ui_state.go:cliViewActions":                       {"historyFilter", "ProjectActions"},
	"cli_ui_state.go:cliViewSelection":                     {"ProjectSelection", "cliUISelection", "cliUIRegions"},
	"object_git.go:planObjectGit":                          {"appliedHistoryRange", "PlanGit", "newExecutionBinding"},
	"cli/git.go:Read":                                      {"Refreshed"},
	"history_location_execution.go:applyHistoryLocation":   {"appliedHistoryRange", "Starting", "Read"},
	"history_location_execution.go:publishHistoryLocation": {"historyRefsVersion", "SameRepository", "installPageMetadata", "installHistoryRange"},
	"history_read_result.go:installHistoryResult":          {"installHistoryRange"},
	"history_checkpoint.go:restoreHistoryQuery":            {"savedHistoryRange", "Resume"},
}

func auditReadingFunc(name string, fn *ast.FuncDecl) []string {
	key := name + ":" + fn.Name.Name
	var bad []string
	seen := map[string]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if key == "reading_load.go:readingSources" && slices.Contains([]string{"detail.ResolveWorkingBase", "compare.ReadFixedEnds", "reader.Select"}, nodePublicationText(x)) {
				seen[x.Sel.Name] = true
			}
			if key == "object_ui.go:objectFiles" {
				switch nodePublicationText(x) {
				case "p.files.InOrder", "list.Highlighted", "list.Row":
					seen[x.Sel.Name] = true
				}
			}
			if name == "cli_find_guard.go" || name == "cli_ui_find.go" || strings.HasPrefix(name, "cli/find_") {
				switch x.Sel.Name {
				case "cliViewToken", "fileBodyScene", "fileBodyDocumentIdentity", "displayedReading", "detailJob", "fileJob", "detail", "currentPath", "preview", "treeProjection":
					bad = append(bad, "list search depends on reader state: "+x.Sel.Name)
				}
			}
			if x.Sel.Name == "filterRunning" && name != "history_filter.go" && key != "history_read_result.go:beginHistoryRead" {
				bad = append(bad, "derives filter readiness outside the history filter model")
			}
			if x.Sel.Name == "primaryJob" && (name == "cli_ui_find.go" || name == "cli_history_search.go" || name == "history_search_bar.go" || strings.HasPrefix(name, "cli/find_")) {
				bad = append(bad, "reads raw history job instead of filter state")
			}
			if x.Sel.Name == "scan" && name != "history_locate.go" && name != "history_scan.go" && key != "history_background.go:stopHistoryWorkers" {
				bad = append(bad, "reads or changes the history scan outside its owner")
			}
			switch key {
			case "object_git.go:planObjectGit", "cli/object_git.go:PlanGit", "history_location_execution.go:applyHistoryLocation":
				if slices.Contains([]string{"included", "hidden", "referenceMode", "Included", "Hidden", "ReferenceMode", "Includes", "Excludes"}, x.Sel.Name) {
					bad = append(bad, "inherits uncommitted reference inputs")
				}
			case "file_list.go:listedTarget":
				switch x.Sel.Name {
				case "currentPath", "preview", "sourcePath", "sourceRev", "selected", "displayedReading":
					bad = append(bad, "file identity depends on the active reader or selection")
				}
			case "object_ui.go:objectUI", "object_ui.go:readObjectPage", "object_ui.go:objectFiles", "cli/object_page.go:DescribePage", "cli/object_files.go:Items", "cli_ui_state.go:cliUIState", "cli_ui_state.go:cliViewReading", "filetree_projection.go:projectFileTree":
				if callName(x.X) == "p" && x.Sel.Name == "currentPath" {
					bad = append(bad, "reads installed file instead of the current list highlight")
				}
			}
			if key == "object_ui.go:objectUI" || key == "object_ui.go:readObjectPage" || name == "cli/object_page.go" || name == "cli/object_tabs.go" || name == "object_history.go" || name == "cli/object_history.go" {
				switch x.Sel.Name {
				case "graph", "row", "selected":
					if callName(x.X) == "p" {
						bad = append(bad, "reads raw history instead of the displayed table")
					}
				}
			}
		case *ast.CompositeLit:
			if key == "body/selection.go:SelectionRead" && callName(x.Type) == "detailread.FileRequest" {
				bad = append(bad, "constructs file request outside the reading target")
			}
		case *ast.AssignStmt:
			for _, v := range x.Lhs {
				sel, ok := v.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				switch sel.Sel.Name {
				case "Or", "Exclude", "Open", "Close":
					if name == "cli_history_search.go" || name == "cli_ui_find.go" || strings.HasPrefix(name, "cli/find_") {
						bad = append(bad, "changes a term in the CLI adapter")
					}
				case "ReadingTarget", "SinglePath":
					// The codec fills snapshot values, which spell the field the same way.
					codec := (key == "page_checkpoint.go:writeReadingDestinationFields" && nodePublicationText(x) == "v.Side, v.SinglePath = s.Side, s.SinglePath") ||
						((key == "pages/checkpoint.go:EncodeReadingDestination" || key == "pages/checkpoint.go:DecodeReadingDestination") && nodePublicationText(x) == "out.SinglePath = v.SinglePath")
					side := key == "detail/request.go:ForSide" && nodePublicationText(x) == "plan.ReadingTarget = plan.ReadingTarget.WithSide(side)"
					path := key == "pages/state.go:WithSinglePath" && nodePublicationText(x) == "s.target.SinglePath = path"
					load := key == "pages/load.go:SelectSide" && nodePublicationText(x) == "l.ReadingTarget = l.ReadingTarget.WithSide(side)" ||
						key == "pages/load.go:Prepare" && slices.Contains([]string{"l.ReadingTarget, l.Commit = base.Target, base.Commit", "l.ReadingTarget = readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: policy.SourceVersion, New: policy.SourceVersion}, SinglePath: l.SinglePath}", "l.SinglePath = l.SelectedFile.Path"}, nodePublicationText(x))
					navigation := key == "pages/reading.go:NavigationTarget" && slices.Contains([]string{"t.SinglePath = s.currentPath", "t.SinglePath = first()"}, nodePublicationText(x))
					if !codec && !side && !path && !load && !navigation && name != "reading_model.go" {
						bad = append(bad, "writes reading scope outside model")
					}
				}
			}
		case *ast.CallExpr:
			callee := x.Fun
			switch v := callee.(type) {
			case *ast.IndexExpr:
				callee = v.X
			case *ast.IndexListExpr:
				callee = v.X
			}
			call := callName(callee)
			method := call[strings.LastIndex(call, ".")+1:]
			seen[method] = true
			tracker := key == "history_locate.go:applyLocateMove" && nodePublicationText(x) == "p.scan.tracking.WithTarget(hit.ID)" ||
				name == "history_scan.go" && nodePublicationText(x) == `v.tracking.WithTarget("")`
			if (method == "withTarget" || method == "WithTarget") && !tracker && name != "reading_model.go" {
				bad = append(bad, "writes reading scope outside model")
			}
			if method == "newPage" && len(x.Args) > 2 && callName(x.Args[2]) == "pagekind.Compare" && key != "reading_load.go:newReadingPage" {
				bad = append(bad, "constructs comparison outside model")
			}
			switch key {
			case "cli_history_search.go:cliHistoryCommand", "cli/find_command.go:HistoryCommand", "cli/find_command.go:PlanFind":
				if strings.HasPrefix(call, "searchterm.") {
					bad = append(bad, "edits or serializes terms before command admission")
				}
				switch method {
				case "historyLocate", "checkAction":
					bad = append(bad, "duplicates history.find admission in the CLI adapter")
				case "Terms", "EditEffectiveTerms":
					bad = append(bad, "edits or serializes terms before command admission")
				}
			case "cli_ui_show.go:readCLIShow", "cli/show_read.go:ReadShow", "cli/show_read.go:validate", "navigator_recent_typed.go:reopenComparison", "result_navigation.go:openMatchedFile":
				if method == "SelectMerge" || method == "Read" && call != "sourceread.Read" && call != "d.binding.Read" {
					bad = append(bad, "reads a file outside the reading model")
				}
				switch method {
				case "Changes", "ChangedPaths", "FileEntry", "Select", "readFixedEndpoints", "buildTree", "setFileIdentity":
					bad = append(bad, "duplicates comparison loading: "+method)
				}
			}
		case *ast.CaseClause:
			if key == "navigation_receipts.go:consumeNavigationReceipt" && len(x.List) == 1 && literal(x.List[0]) == "reading.applied" {
				for _, stmt := range x.Body {
					es, ok := stmt.(*ast.ExprStmt)
					if !ok {
						continue
					}
					if call, ok := es.X.(*ast.CallExpr); ok && strings.HasSuffix(callName(call.Fun), ".updateNavigationReading") {
						seen["reading.applied updates current visit"] = true
					}
				}
			}
		}
		return true
	})
	for _, need := range readingEdges[key] {
		if !seen[need] {
			bad = append(bad, "missing "+need)
		}
	}
	if key == "navigation_receipts.go:consumeNavigationReceipt" && !seen["reading.applied updates current visit"] {
		bad = append(bad, "successful reading receipt has no in-place navigation update")
	}
	return bad
}
func TestReadingArchitecture(t *testing.T) {
	root, err := FindRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	files, err := filepath.Glob(filepath.Join(root, "internal", "app", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	terms, err := filepath.Glob(filepath.Join(root, "internal", "searchterm", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	lists, err := filepath.Glob(filepath.Join(root, "internal", "feature", "files", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	historyFiles, err := filepath.Glob(filepath.Join(root, "internal", "feature", "history", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	lists = append(lists, historyFiles...)
	for _, group := range []string{"navigator", "sidebar", "cli", "palette", "keyboard", "clipboard", "panels", "settings", "sequence", "about", "updates", "connections", "search", "export", "pages", "body"} {
		extra, err := filepath.Glob(filepath.Join(root, "internal", "feature", group, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		lists = append(lists, extra...)
	}
	lists = append(lists, filepath.Join(root, "internal", "readtarget", "target.go"), filepath.Join(root, "internal", "filereading", "model.go"), filepath.Join(root, "internal", "filereading", "position.go"), filepath.Join(root, "internal", "feature", "detail", "request.go"), filepath.Join(root, "internal", "feature", "detail", "read.go"))
	for _, path := range append(append(files, terms...), lists...) {
		name := filepath.Base(path)
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if dir := filepath.Base(filepath.Dir(path)); dir == "readtarget" || dir == "filereading" || dir == "searchterm" || dir == "files" || dir == "body" || dir == "detail" || dir == "history" || dir == "navigator" || dir == "sidebar" || dir == "cli" || dir == "palette" || dir == "keyboard" || dir == "clipboard" || dir == "panels" || dir == "settings" || dir == "sequence" || dir == "about" || dir == "updates" || dir == "connections" || dir == "search" || dir == "export" || dir == "pages" {
			name = dir + "/" + name
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			key := name + ":" + fn.Name.Name
			seen[key] = true
			for _, why := range auditReadingFunc(name, fn) {
				t.Errorf("%s: %s", key, why)
			}
		}
	}
	for key := range readingEdges {
		if !seen[key] {
			t.Errorf("missing covered entry %s", key)
		}
	}
}
func TestReadingArchitectureRejectsBypasses(t *testing.T) {
	for _, c := range []struct{ file, source string }{
		{"undo_commands.go", `func prepareUndoMove(){PrepareMove();Moving();CheckContext()}`},
		{"workspace_commands.go", `func applyWorkspace(){Recheck();Effects();ForUndo();Commit();install()}`},
		{"favorites_inverse.go", `func persistUndoFavorite(){operation.Token()}`},
		{"pages/load.go", `func ListedTarget(){return t.Renamed(files)}`},
		{"detail_checkpoint.go", `func captureUnpublishedFile(){v.Reading=nil}`},
		{"task_cancel_commands.go", `func cancelPageRead(){clearCommitDetails()}`},
		{"pages/refresh.go", `func RefreshesSingleFile(){return true}`},
		{"pages.go", `func prepareHistoryRefresh(){p.awaitList(saved)}`},
		{"body/reuse.go", `func Placement(){m.PlanReader()}`},
		{"pages/reuse.go", `func MayWaitForReader(){pending();document()}`},
		{"reading_target.go", `func activateReadingTarget(){v.Reveal();preparePageOpen();planReadingPosition();installReadingPosition()}`},
		{"reading_model.go", `func readingKey(){return saved}`},
		{"reading_model.go", `func readingOnSide(){v.OnSide();p.fileBodyReadingValue()}`},
		{"navigator/reading.go", `func ChooseReader(){PreferReader()}`},
		{"pages/reading.go", `func NavigationTarget(){t.SinglePath=other}`},
		{"cli/object_reading.go", `func OnSide(){oldActive()}`},
		{"pages/load.go", `func SelectSide(){l.ReadingTarget=q.WithSide(side)}`},
		{"pages/load.go", `func Prepare(){l.ListRequest();reader.Select();l.FileRequest();reader.ResolveWorkingBase();repo.CheckReadHead();reader.ReadFixedEnds();l.SinglePath=p.other}`},
		{"reading_load.go", `func readingSources(){_=detail.ResolveWorkingBase;_=compare.ReadFixedEnds;_=other.Select}`},
		{"reading_load.go", `func spare(){l.SinglePath=p.other}`},
		{"query_failure.go", `func queryRetryContext(){p.listWaiting();p.search.HasSubset();r.Context()}`},
		{"page_observation.go", `func observationKeys(){p.timeline.Fingerprints(c,ids)}`},
		{"history_locate.go", `func applyLocateMove(){p.WithTarget(hit.ID)}`},
		{"history_scan.go", `func run(){p.WithTarget(t)}`},
		{"pages/state.go", `func WithSinglePath(){s.target.SinglePath=foreign}`},
		{"other.go", `func alter(){p.WithTarget(next)}`},
		{"read_lifecycle.go", `func (a *App) readLifecycleGuard(){a.commandJobRefs();a.liveOpenPageGuard(s,p)}`},
		{"history/resume.go", `func Resume(){q.Limit=limit}`},
		{"history_checkpoint.go", `func restoreHistoryQuery(){savedHistoryRange()}`},
		{"body/reading_restore.go", `func RestoredReading(){WithSavedDocument(SavedDocument{});RestoredPanel()}`},
		{"body_checkpoint.go", `func restoreReadingPreview(){dropReading();RestoredReading();installPreview(1)}`},
		{"page_checkpoint.go", `func writeReadingDestinationFields(){v.Side,v.SinglePath=s.Side,s.Scope}`},
		{"pages/checkpoint.go", `func EncodeReadingDestination(){out.SinglePath=v.Scope}`},
		{"pages/checkpoint.go", `func DecodeReadingDestination(){out.SinglePath=v.Path}`},
		{"page_checkpoint.go", `func decodeReadingDestination(){out.SinglePath=v.SinglePath}`},
		{"reader_commands.go", `func fieldKey(){Key()}`},
		{"palette/display.go", `func FieldKey(){Key()}`},
		{"command_sequence_context.go", `func sequenceLeafOwner(){commandNeedsPage();Contains();Present()}`},
		{"command_sequence_execution.go", `func executeSequenceLeaf(){sequenceLeafOwner();dispatchSequenceStep()}`},
		{"command_sequence_execution.go", `func Await(){Execution();Running();Schedule()}`},
		{"sequence/driver.go", `func Capture(){markStepEffect();Committed()}`},
		{"sequence/advance.go", `func advance(){Arguments();Inputs();Invoke();Stop()}`},
		{"sequence/finish.go", `func Stop(){finishFrame();finish()}`},
		{"sequence/target.go", `func Resolve(){pageScoped();PageMatches();Current()}`},
		{"keyboard_host.go", `func prepareNativeKeyboardComponents(){Components();registerNativeKeyboard()}`},
		{"keyboard_pages.go", `func workspaceFocusIdentity(){Identity()}`},
		{"keyboard/observation.go", `func Identity(){Key();body()}`},
		{"settings_apply.go", `func Pending(){Ready();write();WithWindow()}`},
		{"connections/submission.go", `func SubmittedSettings(){Current();With();install();Close()}`},
		{"settings/view.go", `func Describe(){preview()}`},
		{"artifact_pages.go", `func artifactOrigin(){Lookup();Selected()}`},
		{"updates_pages.go", `func captureUpdateStateFiles(){Files();Encode()}`},
		{"updates/backup.go", `func StateFiles(){ReadFile();Window();Marshal()}`},
		{"management_host.go", `func consumeManagementReport(){clearDraftRestore();submitCollaboration();invokeCommand()}`},
		{"about_host.go", `func consumeAboutActions(){ExecuteUICommand();AfterAction()}`},
		{"updates_host.go", `func consumeUpdatesActions(){ResolveAction();AfterAction()}`},
		{"palette_host.go", `func paletteIntent(){Native();Place();Apply()}`},
		{"palette/change.go", `func Place(){BindPage();Remove();Update()}`},
		{"panel_open_commands.go", `func applyPanelOpen(){Effects();CommitGuard();Install();Settle()}`},
		{"panels/opening.go", `func Publication(){RequestCancellation();Show();Yield()}`},
		{"draft_commands.go", `func EditDraft(){setSSHForm();setCatalogPath();coordinateAuxiliary()}`},
		{"panels/draft_view.go", `func draftForm(){Key();Clone()}`},
		{"panel_coordination.go", `func coordinateCommittedPanels(){Next();DismissNavigator();DismissSettings();DismissActivity();coordinateToolbarUse()}`},
		{"panels/follow.go", `func DismissActivity(){navigationPanelCommand()}`},
		{"toolbar_use.go", `func coordinateToolbarUse(){Learn();persistPrefs();CommitGuard()}`},
		{"command_projection.go", `func commandExecutionContext(){observeState();Choices();ExecutionContext()}`},
		{"palette/panel_display.go", `func Fill(){Lifetime();Suggestions();EnumLabel()}`},
		{"command_projection.go", `func projectCommandLibrary(){commandWindow();commandObservationSpecs();builtinCommandSpec();definitionText();projectCommandBody()}`},
		{"palette/library_display.go", `func describeEditor(){Check();RunDisabled();ShortcutLabel();IssueText()}`},
		{"command_host.go", `func consumeCommandReport(){InputKeys();commandFrameValid();acceptCommandSource();ChangedFolds();ExecuteUICommand();executePanelRequest();UICommandResult()}`},
		{"palette/actions.go", `func Plan(){ContainsFunc();Marshal()}`},
		{"ui_command_persistence.go", `func restoreCommandPanel(){SavedFields();Restore();UIState();RestoredState();RebuildOutput()}`},
		{"palette/publication.go", `func SavedFields(){lookup();normalizer();user()}`},
		{"palette/target.go", `func Disabled(){Decode();NeedsPage();Page();Current();Repository()}`},
		{"command_component_reading.go", `func commandBodyBinding(){readerMount()}`},
		{"palette/component_reading.go", `func PlacedReading(){Placed()}`},
		{"palette/component_reading.go", `func CaptureScroll(){Open();WithScroll()}`},
		{"command_result_observation.go", `func maintainCommandPanelResult(){UICommandResult();publishCommandPanelObservation()}`},
		{"command_result_observation.go", `func publishCommandPanelObservation(){setCommandPanelResult()}`},
		{"command_output.go", `func setCommandPanelResult(){WithOutput();mountCommandText()}`},
		{"copy_targets.go", `func copyPath(){VisiblePath();IsFolder()}`},
		{"copy_targets.go", `func copyHeaderValues(){HeaderOptions();DiffView();fileBodyReadingValue();fileBodyDiffOptions()}`},
		{"clipboard_commands.go", `func clipboardChoices(){copyHeaderValues();historyConditions()}`},
		{"history/condition_text.go", `func ConditionText(){Terms();Find();Format()}`},
		{"command_form_candidates.go", `func commandSuggestions(){Candidates();page.files.Files()}`},
		{"command_form_suggestions.go", `func registerSuggestions(){SuggestScope();BusyJobNames();RecentLabel()}`},
		{"command_form_fields.go", `func panelCommandArguments(){p.Arguments()}`},

		{"command_metadata.go", `func commandDefinitionInfo(){d.contract.info();d.handler.query()}`},
		{"command_forms.go", `func lookupCommandSchema(){commandDefinitionInfo();Schema()}`},
		{"command_library.go", `func formDefinition(){findCommand();commandDefinitionInfo()}`},
		{"keyboard/user_shortcuts.go", `func UserShortcuts(){SortFunc()}`},
		{"ui_summary_repository.go", `func navState(){n.Can(-1);n.At(1)}`},
		{"navigator/observation.go", `func Describe(){n.Index();n.Len();n.At(0);n.Stop();ID()}`},
		{"cli_ui_find.go", `func cliUIFindResult(){Accepts();Result();cliSearchResponse()}`},
		{"cli_ui_state.go", `func cliViewToken(){displayedReading();ComparisonRows();historyReadingRowsToken();Token()}`},
		{"ui_summary_app.go", `func summarizeJobs(){JobStates();taskCancelRequest();lifecycleOf()}`},
		{"ui_state.go", `func observeState(){Fill();Collect();Display()}`},
		{"cli/workspace.go", `func Collect(){PageCount();Repository();Page();Result()}`},
		{"object_ui.go", `func readObjectPage(){cliAccess(); cliUIState(); displayedReading(); displayedHistory(); objectHistoryList(); objectFiles(); DescribePage();_=p.currentPath}`},
		{"object_ui.go", `func objectFiles(){displayedFiles();listedTarget();FixedAddress();Options();Count();_=p.files.InOrder;_=list.Highlighted}`},
		{"cli/object_files.go", `func Items(){ObjectListPage();InOrder();Row();Address()}`},
		{"cli/object_tabs.go", `func commandFor(){Commit();File()}`},
		{"cli/object_log.go", `func Result(){lookup();current();at()}`},
		{"cli/object_command.go", `func CheckObjectView(){view()}`},
		{"cli/object_body.go", `func Body(){Selections();CommentLines();Snapshot();rangeLines()}`},
		{"object_ui.go", `func mountedViewportRows(){ViewportRows()}`},
		{"cli/object_git.go", `func PlanGit(){At();bind();scope();_=p.Included}`},
		{"cli/object_reading.go", `func FixedAddress(){FixedRevision();GitAddress()}`},
		{"cli/object_history.go", `func HistoryList(){metadata();isSelected();GitAddress();_=p.row}`},
		{"cli/object_dispatch.go", `func Dispatch(){Check();objectAddress();Git()}`},
		{"object.go", `func queryObject(){automationOnUI(); DecodeObject(); Dispatch(); planObjectGit(); Read(); Describe(); finishObjectGit()}`},
		{"cli/view.go", `func ResolvePage(){ID();Current();Count()}`},
		{"cli/view.go", `func ProjectSelection(){CanReadTargets();selection();regions()}`},
		{"cli/view.go", `func ResolvePage(){pages();Current()}`},
		{"cli/view_sections.go", `func ProjectSearch(){observe();describe()}`},
		{"cli/handoff.go", `func ShowCommand(){View()}`},
		{"automation_projection.go", `func publicResult(){Execution();executionResult()}`},
		{"cli/show_log.go", `func Result(){Contains();ticket();CanWrite();allowed();lookup()}`},
		{"cli_ui_show.go", `func cliShowResult(){Result();Execution();objectCurrent();objectViewportRows()}`},
		{"cli/binding.go", `func forRef(){IsGitRef();Default()}`},
		{"cli/show_plan.go", `func PlanShow(){ShowAvailability();CompositeReference();prepareItem();Object();Target();forRef()}`},
		{"cli/show_plan.go", `func PlanShow(){ShowAvailability();CompositeReference();prepareItem();Object();Target();Reference();Default()}`},
		{"cli/show_log.go", `func Result(){CanWrite();allowed();lookup()}`},
		{"cli_ui_show.go", `func cliShowCurrent(){v.fence.current();d.Current()}`},
		{"cli/show_read.go", `func ReadShow(){ForFile(); WithComparison(); other.Read(); Open(); Commit(); prepare(); validate()}`},
		{"cli/show_read.go", `func validate(){RequiresDiffLine();DiffRow();ValidateReading();repo.ChangedPaths(ctx,c)}`},
		{"cli_ui_show.go", `func readCLIShow(){d.ReadShow();v.SelectSide(1);v.Prepare(readingSources(reader));other.Read()}`},
		{"cli/find_view.go", `func FindAvailability(){CanWrite();Editable();Index();_=p.fileJob}`},
		{"cli/find_command.go", `func PlanFind(){pending();history();EncodeArgs();Marshal();p.checkAction()}`},
		{"cli_ui_find.go", `func cliUIFindResult(){Accepts();cliSearchResponse()}`},
		{"cli/find_guard.go", `func TodoToken(){Key();_=p.detailJob}`},
		{"cli/find_command.go", `func HistoryCommand(){action();cancel();searchterm.Format(x)}`},
		{"cli/find_command.go", `func HistoryCommand(){action();cancel();p.historyLocate()}`},
		{"cli/find_summary.go", `func DescribeFilter(){FilterDescription();Progress();_=p.primaryJob}`},
		{"cli/find_command.go", `func edit(){x.Exclude=true}`},
		{"cli_marks.go", `func submitCLIMark(){Arguments();Result()}`},
		{"cli/mark_plan.go", `func PlanMark(){Allowed(); Matches(); BuildGroup()}`},
		{"cli/mark_target.go", `func MarkTarget(){Reference();Current();FixedSource();LineHash()}`},
		{"readtarget/target.go", `func LoadedDiffSource(){FixedRevision()}`},
		{"cli/selection.go", `func diffSpan(){_ = lines}`},
		{"cli/selection.go", `func Snapshot(){editor.NewBuffer(text)}`},
		{"object_history.go", `func objectHistory(){ _ = p.graph.Rows }`},
		{"object_ui.go", `func objectBody(){p.readingOnSide("old")}`},
		{"cli/object_reading.go", `func FixedAddress(){FixedRevision();FixedDiffAddress();fixedDiffAddress()}`},
		{"cli/git.go", `func Read(){repo.Refs()}`},
		{"cli_ui_state.go", `func cliViewActions(){p.historyLocate()}`},
		{"cli_ui_state.go", `func cliViewReading(){a.displayedFiles(s,p);_ = p.currentPath}`},
		{"cli_ui_state.go", `func cliViewStatus(){p.sourceRefreshing();p.placePending()}`},
		{"cli_ui_state.go", `func cliViewSelection(){v.CanReadTargets(r.Include)}`},
		{"object_git.go", `func planObjectGit(){main.appliedHistoryRange().detached();_ = main.included}`},
		{"files/observe.go", `func Adjacent(){_ = p.State.Files()}`},
		{"files/view.go", `func Rows(){_ = p.State.Tree()}`},
		{"file_list.go", `func listedTarget(){detailread.FileSource();_ = p.preview}`},
		{"cli_ui_state.go", `func cliUIState(){p.historyFilter(); p.sourceRefreshing(); p.restoreUnfinished(); a.displayedFiles(s,p);_ = p.currentPath}`},
		{"cli_ui_state.go", `func cliUIState(){p.historyFilter(); p.sourceRefreshing(); a.displayedFiles(s,p)}`},
		{"cli_ui_find.go", `func cliUIFindView(){a.cliFindGuard();p.findInHistoryList();r.position(id);_ = p.scan.failure}`},
		{"cli_ui_find.go", `func cliUIFind(){a.cliFindGuard();a.cliListSearchInputPending();a.ExecuteUICommand();a.cliViewToken(s,p)}`},
		{"history_search_bar.go", `func historySearchBar(){p.historyFilter(); _ = p.filterRunning}`},
		{"cli_ui_find.go", `func cliUIFindAvailability(){p.historyFilter(); _ = p.primaryJob.Busy}`},
		{"cli_history_search.go", `func cliHistoryCommand(){p.historyFilter(); _ = p.primaryJob.Busy}`},
		{"cli_find_guard.go", `func token(){_ = p.detailJob.Busy}`},
		{"cli_local.go", `func prepareLocalRequest(){a.cliAccess();a.cliViewToken(s,p);a.cliUIFindView()}`},
		{"history_search_bar.go", `func historySearchBar(){p.historyFilter(); _ = f.page.scan.stopped}`},
		{"cli_history_search.go", `func cliHistoryCommand(){p.historyFilter(); if p.historyLocate().action != "retry" { return }}`},
		{"cli_history_search.go", `func cliHistoryCommand(){p.historyFilter(); args.Query = cmdexec.Text(searchterm.Format(p.query.Terms()))}`},
		{"cli_history_search.go", `func cliHistoryCommand(){p.historyFilter(); history.EditEffectiveTerms(terms,request)}`},
		{"cli_history_search.go", `func editTerms(){ts[i].Or = true}`},
		{"history/find.go", `func PrepareFind(){EditEffectiveTerms();Resolve();Change();FindSummary()}`},
		{"history/move.go", `func Plan(){Position(); Step()}`},
		{"history/move.go", `func PreviewCurrent(){Lookup();NeedsPreview()}`},
		{"history/tracker.go", `func Reconcile(){start()}`},
		{"history/enrichment.go", `func Starting(){CompleteMessages()}`},
		{"history/terms.go", `func applyTermEdit(){searchterm.Parse(); searchterm.Append(); terms[i].Or = true}`},
		{"history_scan.go", `func advanceHistoryScan(){Scan();Read();ownsLocateScan();checkAction();listFindStep();applyLocateMove()}`},
		{"another.go", `func other(){newPage(r,title,pagekind.Compare)}`},
		{"another.go", `func other(){p.SinglePath,p.Side=name,1}`},
		{"another.go", `func other(){p.ReadingTarget=next}`},
		{"detail/request.go", `func ForSide(){plan.ReadingTarget=other.WithSide(side)}`},
		{"cli_ui_show.go", `func readCLIShow(){v.Prepare(readingSources(reader));repo.ChangedPaths(ctx,c)}`},
		{"cli_ui_show.go", `func readCLIShow(){d.binding.Read();v.Prepare(readingSources(reader));p.RequiresDiffLine();DiffRow();v.ValidateReading();reader.Read(ctx,repo,request)}`},
		{"cli_ui_show.go", `func readCLIShow(){d.binding.Read();v.Prepare(readingSources(reader));p.RequiresDiffLine();DiffRow();v.ValidateReading();other.Read(ctx,repo,request)}`},
		{"navigator_recent_typed.go", `func reopenComparison(){load.Prepare(readingSources(reader));p.installReadingLoad(load);a.fileReader().Read(ctx,repo,request)}`},
		{"navigator_recent_typed.go", `func reopenComparison(){load.Prepare(readingSources(reader));p.installReadingLoad(load);reader.SelectMerge(ctx)}`},
		{"filereading/position.go", `func PlanPosition(){m.PlanReader()}`},
		{"filereading/position.go", `func DiffRow(){return 1}`},
		{"reading_target.go", `func planReadingPosition(){m.PlanReader()}`},
		{"reading_reuse.go", `func matchesReadingContent(){_ = s.Raw()}`},
		{"navigator/reading.go", `func KeyForReading(){return saved}`},
		{"reading_model.go", `func configureReading(){p.installTarget(t)}`},
		{"reading_model.go", `func installTarget(){p.withTarget(t)}`},
		{"reading_reuse.go", `func whenReadingReady(){ready()}`},
		{"navigation.go", `func sameVisit(){ _ = a.Comparison == b.Comparison }`},
		{"navigator/trail.go", `func Push(){ if a.Same(b){n.Replaced(i,b)} }`},
		{"navigator/trail.go", `func SameTarget(){ _=a.Target==b.Target }`},
		{"navigator/state.go", `func Presentation(){ n.Refresh() }`},
		{"sidebar/interaction.go", `func Prepare(){ _=state.Prepare(snapshot,request) }`},
		{"sidebar/interaction.go", `func Prepare(){CursorIndex();KeyMatches();describeInteraction();_ =state.Prepare(snapshot,request)}`},
		{"sidebar/interaction.go", `func snapshotRows(){_ = row.Target}`},
		{"sidebar/cursor.go", `func EffectiveCursor(){RowKey(first)}`},
		{"sidebar/cursor.go", `func CursorIndex(){_ = row.Target==key}`},
		{"sidebar_commands.go", `func applySidebarInteraction(){e.Kernel.Commit(g,effects,install)}`},
		{"navigation_receipts.go", `func consumeNavigationReceipt(){ switch fact.Kind { case "reading.failed": a.updateNavigationReading(n,s,p) } }`},
		{"body/selection.go", `func SelectionRead(){v.FileRequest();reader.Select();_ = detailread.FileRequest{}}`},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), c.file, "package app\n"+c.source, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(auditReadingFunc(c.file, f.Decls[0].(*ast.FuncDecl))) == 0 {
			t.Error("accepted", c.source)
		}
	}
}
