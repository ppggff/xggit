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
	"ui_command_execution.go:executeUICommand":                        {"AppliedAction", "awaitActivityArrival", "CompleteAction"},
	"catalog_activation_commands.go:coordinateCatalogActivation":      {"ReadingDelivered", "panelNavigationReady", "finishCatalogActivation"},
	"fixed_file_commands.go:coordinateFixedFileRestore":               {"PublishedPage", "ReadingFor", "primaryPageReady", "publishFixedFileNavigation"},
	"catalog_activation_commands.go:observeCatalogActivationSteering": {"PublishedPage", "navigationEffectPage", "navigationReadVisible"},

	"page_read.go:newPageRead":                                     {"liveOpenPageGuard"},
	"page_read.go:authorized":                                      {"ReadAuthority", "Matches", "liveOpenPageGuard"},
	"page_read.go:bindCommand":                                     {"repositoryTaskResources"},
	"page_read.go:start":                                           {"runTask"},
	"page_read.go:current":                                         {"ownsPage", "bound"},
	"page_restore_read.go:beginPageRestore":                        {"applyPageInputs", "newPageRead", "start", "beginBlameRead"},
	"operations_host.go:consumeOperations":                         {"CheckInput", "CheckSource", "Check", "Install", "Resolve", "ExecuteUICommand"},
	"logs_host.go:consumeLogs":                                     {"CheckInput", "CheckSource", "Check", "Install", "Resolve", "ExecuteUICommand"},
	"message_host.go:consumeMessageReport":                         {"CheckMessageControl", "ExecuteUICommand"},
	"discussion/display.go:DisplayedWorkingLine":                   {"Patch", "Line", "read"},
	"discussion/destination.go:AtReading":                          {"ThreadID", "View", "WithView", "AnchorEditor"},
	"discussion/working_destination.go:AtWorking":                  {"OpenView", "View", "WithComment", "WithView"},
	"working_comment_locations.go:openWorkingCommentLocation":      {"ThreadID", "LocateWorking", "AtWorking", "installDiscussionState"},
	"collaboration_index.go:installReadingComment":                 {"AtReading", "installDiscussionState"},
	"history/window_install.go:ReceiveRows":                        {"RestoredSelection", "VisibleRow", "WithRow", "InitialCommit", "Adding"},
	"catalog_source_execution.go:acceptCatalogSource":              {"WithoutLegacySessions", "publishCatalogSourceBinding", "installCatalogSource"},
	"catalog_closing_snapshot.go:persistCatalogClosingSnapshot":    {"WithoutLegacySessions", "checkpoint", "persistPrefs", "Save", "confirmWorkspaceSave"},
	"pages/header.go:Addressed":                                    {"AddressFields"},
	"body/menu.go:Addressed":                                       {"AddressFields"},
	"detail_host.go:projectDetail":                                 {"AddressFields", "commandTargetPolicy", "EncodeControlArgs"},
	"page_header_host.go:headerSnapshot":                           {"TabIdentity", "HeaderIdentity", "tabFileTarget", "activeCLIMarks", "Key"},
	"body/surface.go:Observe":                                      {"HasPatch", "Roots", "Pose", "Compared", "Page", "DiffTokenAt", "EffectiveContext"},
	"text_controls.go:textPage":                                    {"FieldOwner", "FieldTarget", "All", "Input", "Instance"},
	"text_controls.go:textLifetime":                                {"FieldOwner", "Lifetime"},
	"catalog_source_commands.go:catalogSourceView":                 {"catalogSessions", "All", "At", "Len"},
	"catalog/source_owners.go:samePages":                           {"PageAt", "PageCount", "WorkPages"},
	"result_projection.go:resultProjection":                        {"Observe", "Identity", "Marked", "commandIdentity"},
	"pages/results.go:Observe":                                     {"Versions", "summarize"},
	"automation_context.go:cliReading":                             {"Model", "TextBlocked", "SourcePath", "SourceRevision"},
	"detail_host.go:consumeDetailReport":                           {"detailFrameValid", "ReportTarget", "AcceptReport", "AcceptAction", "ResizeControl", "ExecuteUICommand"},
	"file_selection_execution.go:commitFileSelection":              {"WithSelectedFolders", "KeepExpansion", "CheckSelection", "installFileContent", "installFilesState"},
	"files/state.go:WithSelectedFolders":                           {"WithFound", "WithDirectory", "displayed"},
	"compare/page.go:ExplicitCommits":                              {"Commits", "Explicit"},
	"connections_pages.go:findSSHPage":                             {"OpenedPage", "OpenedTargets", "historyOwnerGuard"},
	"search_read_result.go:searchText":                             {"StartQuery", "WithRecording", "beginSearchRead", "TrackedQuery", "trackQuery"},
	"search/preparation.go:WithRecording":                          {"NewRecord", "RecordQuery"},
	"search_read_result.go:publishSearchResult":                    {"searchReadCurrent", "Delivery", "publish", "rememberSearch", "nextPageRead", "readNearby"},
	"collaboration_host.go:collaborationModel":                     {"Panel", "SelectAnchor", "MentionAuthors", "Render", "NeedsLocations", "NeedsIndex"},
	"result_navigation.go:resultNavigationState":                   {"State", "LoadStatus", "NavigationState", "HistoryNavigation"},
	"cli/page.go:Loads":                                            {"State"},
	"avatars_host.go:requestAvatars":                               {"Request", "Visible", "historyViewportPosition", "Next", "taskRepo"},
	"navigator/trail.go:Can":                                       {"IndexAt"},
	"history/pose.go:AcceptFrame":                                  {"ReadingIdentity", "ReadingRowsToken", "Accept", "Count"},
	"history/pose.go:WithLivePose":                                 {"WithPosition", "WithGraphX", "WithConditionX", "WithConditionY"},
	"history/move.go:Pending":                                      {"WithStep", "WithTarget"},
	"history_scan.go:revealFindHit":                                {"WithFindHit", "Published", "revealHistoryRow"},
	"history_requests.go:applyHistoryInputs":                       {"Matches", "Route", "Targets", "Converted", "RecordSearch", "EditedInputs", "publishReadModel"},
	"history_read_result.go:prepareHistoryRead":                    {"TakeSearch", "StopLocation", "PrepareWindow", "newPageRead", "ReadFilters", "TakeTarget"},
	"history_search.go:selectedHistoryTab":                         {"SelectionTab", "Opened", "addPage"},
	"history_search.go:stepHistory":                                {"Navigate", "Advance", "applyHistorySelection"},
	"history_requests.go:retryQuery":                               {"Retry", "CodeSearch", "searchText", "historyMode"},
	"history_requests.go:requestSearchRecord":                      {"RecordSearch"},
	"history_display.go:display":                                   {"historyFindPlan", "backgroundPlan", "ColumnChange", "prepareDisplay"},
	"history_location.go:resolveSearchLocation":                    {"MayLocate", "commandOwnerPage", "SearchLocation", "resolveHistoryLocation"},
	"identity_search.go:prepareIdentitySearch":                     {"IdentityTab", "IdentityInputs", "ForIdentity", "WithDraft", "requestSearchRecord"},
	"history/identity.go:IdentityInputs":                           {"Show", "IdentityQuery"},
	"command_form_fields.go:offer":                                 {"For"},
	"command_form_fields.go:ranked":                                {"Ranked"},
	"command_form_candidates.go:commandSuggestionLabel":            {"SuggestionLabel"},
	"command_component_reading.go:commandNativeBody":               {"commandBodyBinding", "BodyReading", "MatchesBody"},
	"palette/reader_access.go:ResolveReader":                       {"DefinitionReader", "OutputReader", "ReadingValue", "Draft", "HasDraft"},
	"palette/reader_access.go:LiveBodies":                          {"TextLifetime", "HasDraft"},
	"body/reader_target.go:TextIdentity":                           {"TextLifetime", "Key"},
	"palette/component_reading.go:EditOutcome":                     {"ReaderEpoch", "RejectSerial"},
	"blame/content.go:TakeFixed":                                   {"Location", "ownedContent"},
	"collaboration_index.go:openCollaborationLocation":             {"Locate", "ThreadView", "CommitPage", "AtCommit", "OpenView", "installDiscussionState"},
	"discussion/destination.go:AtCommit":                           {"WithComment", "WithLine"},
	"session.go:nextOpen":                                          {"Next", "FocusTarget", "selectRepository", "AfterOpen", "finishWorkspaceStartup"},
	"task_cancel_commands.go:namedTask":                            {"Named", "scanCommandJobs", "Match"},
	"task_cancel_commands.go:taskRuns":                             {"FindJob", "scanCommandJobs", "Match"},
	"external/refresh.go:Retarget":                                 {"NeedsRestart", "Watching"},
	"external/refresh.go:Follow":                                   {"At"},
	"activity_pages.go:Tasks":                                      {"PageTitle", "OnPage", "ShowEnrichment", "Enrichment"},
	"undo.go:pushUndo":                                             {"Busy", "Pushed", "Push"},
	"undo_commands.go:applyUndoReplay":                             {"Begin", "Generation", "undoReplayGuard", "applyInverse"},
	"undo_commands.go:release":                                     {"Finished"},
	"cli/interaction.go:AcceptFind":                                {"AcceptedSearch"},
	"cli/interaction.go:RecordShow":                                {"Record"},
	"automation_context.go:readAutomationContext":                  {"CheckContext", "cliPageDirectory", "ContextPage", "ProjectContext"},
	"cli_source.go:cliSourceIdentity":                              {"SourceIdentity"},
	"cli/connection.go:SourceIdentity":                             {"Connected"},
	"cli/view.go:ContextPage":                                      {"Allowed", "Count", "ID"},
	"catalog_closure_commands.go:applyCatalogClosure":              {"checkpoint", "Save", "persistCatalogClosingSnapshot", "ClosingEffects", "AfterSave", "AfterClosing", "Commit"},
	"catalog/closure.go:ClosingEffects":                            {"Reference", "Closed", "Activated"},
	"catalog_source_execution.go:installCatalogSource":             {"EmptyOnRestore", "Install", "Transition", "installRepositoryOrder", "beginCatalogReloadReading"},
	"catalog_reload_commands.go:coordinateCatalogReload":           {"Watching", "catalogReloadTargetValid", "Observe"},
	"catalog_reload_commands.go:installCatalogReload":              {"catalogReloadTargetValid", "cloneCatalogPageReading", "EmptyOnRestore", "Install", "beginCatalogReloadReading"},
	"catalog_reload_commands.go:settleCatalogReloads":              {"WaitingForTasks", "catalogReloadTargetValid", "panelNavigationReady", "Settle"},
	"catalog/reload.go:Settle":                                     {"WaitingForTasks", "ReloadFinished"},
	"catalog/reload.go:Observe":                                    {"Watching", "ReadingDelivered"},
	"catalog/reload.go:ReadingDelivered":                           {"PublishedPage", "ReadingFor"},
	"search/saved.go:EmptyOnRestore":                               {"ShouldRestore"},
	"task_cancel_commands.go:commandJobRefs":                       {"SnapshotJobs", "scanCommandJobs", "TakeSnapshot"},
	"task_cancel_commands.go:commandJobFor":                        {"FindSlot", "scanCommandJobs", "Match"},
	"task_cancel_commands.go:scanCommandJobs":                      {"Slots", "Add", "jobRefs", "repositoryOpenSlot", "chooserSlot", "moduleReadSlot"},
	"updates/engine.go:ReadTransaction":                            {"Load", "Key"},
	"auxiliary_commands.go:resolvePanelClose":                      {"panelStep", "CloseConsole", "Close", "Prepare"},
	"auxiliary_commands.go:panelStep":                              {"NewStep"},
	"auxiliary_commands.go:panelAux":                               {"WindowFact", "NoticeSummary", "ExportSummary"},
	"detail/delivery.go:ContentUpdate":                             {"Notice"},
	"history/window_install.go:DetailSource":                       {"Follow"},
	"discussion_commands.go:todoPosition":                          {"Position", "todoListValue"},
	"discussion/rows.go:Position":                                  {"FindRows", "Count", "Row"},
	"history/scan_delivery.go:JumpRow":                             {"Failed", "Lookup"},
	"history/window_install.go:WithReading":                        {"Equal"},
	"history/publication.go:FilterChange":                          {"ForUndo", "ChangedFilter"},
	"body/events.go:Passive":                                       {"FoldsChanged"},
	"body/events.go:SplitValue":                                    {"FormatFloat"},
	"app.go:openConfigured":                                        {"CaptureOpening", "ClosedReading", "RequestedReading", "ExpectedIdentity", "Discover", "Failure", "Check", "CommandFocus", "MergedFocus", "ArrivalFor", "allowCommentPublication", "publishReadLifecycle"},
	"repository_snapshot_read.go:readRepositorySnapshot":           {"StartupTarget", "StartupReading", "snapshotReadResources", "Ready", "runTask", "Discover", "publishRepositorySnapshotRead", "Observe"},
	"repository_snapshot_read.go:publishRepositorySnapshotRead":    {"repositorySnapshotReadCurrent", "StartupFocus", "Accept", "ArrivalFor", "MergedFocus", "installSessionState", "readRepositoryHistory"},
	"repository_snapshot_read.go:repositorySnapshotReadCurrent":    {"Current"},
	"session_references.go:referenceLookup":                        {"Refresh"},
	"sidebar/references.go:Refresh":                                {"Matches", "NewIndex", "Key", "GroupID", "Group"},
	"sidebar/references.go:Order":                                  {"ReferenceOrder"},
	"collaboration_handoff.go:lifecycleCommentHandoffPage":         {"TodoHandoff", "recentPageMatch", "LeavesOrigin"},
	"collaboration_handoff.go:allowCommentPublication":             {"handoffCollaborationInput", "PublicationFailure", "Invalidate", "Fail"},
	"collaboration_commands.go:applyCollaboration":                 {"collaborationOwner", "Verification", "taskRepo", "Read", "Accept", "applyCollaboration", "CheckView", "liveOpenPageGuard", "Matches", "Commit", "CommitGuard", "PendingDraft", "Applied", "Resumed"},
	"collaboration_management.go:applyPagelessCollaboration":       {"Running", "Commit", "CommitGuard", "AppliedWithoutPage", "Discarded"},
	"discussion/navigation.go:ResolveItem":                         {"Published", "Item"},
	"discussion/navigation.go:Visit":                               {"CheckOpen", "VisitKind"},
	"discussion_read.go:prepareDiscussionRead":                     {"resolveTodoItemOpen", "readingOrigin", "Visit", "guardPageRead", "prepareCommentLocation", "liveOpenPageGuard", "finishReadPreparation", "VisitKind"},
	"discussion/display.go:WorkingLine":                            {"DisplayedWorkingLine"},
	"collaboration_anchors.go:displayedLineDiscussion":             {"ShownLine", "CurrentLine", "HasLine", "retainWorkingDraftAnchor"},
	"pages/pending_detail.go:FailedRequest":                        {"ClearSide", "Clear", "Retarget", "ExpectSelection"},
	"pages/pending_detail.go:ReceivedDetail":                       {"Clear", "KeepReading", "KeepPath"},
	"files/delivery.go:LoadedTree":                                 {"WithOptions", "WithWhole", "WithDirectory"},
	"detail_read_result.go:publishCommandDetailResult":             {"detailReadCurrent", "detailResultMatches", "NeedsInputHandoff", "allowCommentPublication", "SelectionEffect", "PageEffect", "RememberComparison", "installDetailResult", "Commit"},
	"detail_read_result.go:installSnapshotDetailResult":            {"detailReadCurrent", "detailResultMatches", "Snapshot", "allowCommentPublication", "installDetailResult"},
	"detail/prepare.go:PrepareList":                                {"ForList", "MissingParent"},
	"detail/prepare.go:SideRequest":                                {"ForSide"},
	"detail_read_result.go:detailResultMatches":                    {"Matches", "MatchesKey"},
	"files/directory.go:ReadDirectory":                             {"NewDirectory"},
	"reading_transition.go:BeginTransition":                        {"ModeChange", "publishReadModel", "Transition", "readCommandDetail", "readFileSide"},
	"pages/pending_detail.go:Transition":                           {"Park"},
	"fixed_file_commands.go:reuseFixedFile":                        {"recentPageMatch", "ReuseFile", "primaryPageReady", "beginCachedFixedFileRestore", "publishFixedFileNavigation"},
	"fixed_file_commands.go:applyFixedFileNavigation":              {"fixedFileFence", "reuseFixedFile", "FixedFile", "FixedWindow", "installHistoryIndex", "readCommandDetail", "TakeFixed", "showBlame"},
	"fixed_file_commands.go:publishFixedFileNavigation":            {"fixedFileFence", "typedTaskGuard", "FileActivation", "preparePageOpen", "Commit"},
	"history/published.go:FixedWindow":                             {"Accept", "WithMore", "WithCanFold", "WithRow", "Adding"},
	"external/refresh.go:Refresh":                                  {"Working", "StandaloneWorktreeFile"},
	"external_pages.go:maintainExternalReads":                      {"MayMaintain", "Ready", "NeedsRead", "InputBlocked", "Due", "Poll", "runTask", "Retarget", "Follow"},
	"markdown_host.go:consumeMarkdownReport":                       {"markdownOwner", "CheckMarkdown", "Scrolled", "MarkdownAction", "invokeCommand", "CopyCompleted"},
	"body/markdown_event.go:CheckMarkdown":                         {"IsNaN", "IsInf", "Version", "Target"},
	"body/selection_request.go:PrepareRead":                        {"SelectionRead"},
	"body/selection_request.go:LatestSelection":                    {"Requested", "current"},
	"file_selection_execution.go:fileRequestState":                 {"LatestSelection", "captureReadingSelection"},
	"body/installation.go:WithSnapshot":                            {"snapshot"},
	"filebody_result.go:prepareFileBodyRead":                       {"PlanRead", "newPageRead", "fileBodyPoseKey", "commentSnapshotPatch", "WithSnapshot"},
	"filebody_result.go:installFileBodyResult":                     {"WithArtifactRead", "installFileContent", "SettleFile", "restoreReadingPreview", "LoadsFile"},
	"file_content.go:installFileContent":                           {"PlanInstallation", "WithContent", "InitialSide", "SourceLine", "CanRevealComment", "installMarkdownRead", "restoreReadingPreview"},
	"content.go:setLoadedFileStats":                                {"LoadedStats", "WithFile", "WithCount"},
	"body/installation.go:PlanRead":                                {"ArtifactKind"},
	"body/installation.go:SourceLine":                              {"HasSource", "PlanReader", "Reading"},
	"filebody_host.go:consumeFileBodyReport":                       {"Owns", "fileBodyFrameValid", "acceptsBodyPose", "FoldsChanged", "FoldEdit", "RecognizedField", "Interpret", "Edit", "ExecuteUICommand", "invokeCommand", "Passive", "Acknowledge", "OverlayRegion", "SplitValue"},
	"filebody_host.go:revealCommentLine":                           {"CommentReading", "WithReading"},
	"body/events.go:CommentReading":                                {"CommentLines", "PlanReader", "Reading"},
	"body/events.go:Interpret":                                     {"Atoi", "Key"},
	"body/events.go:FoldEdit":                                      {"Marshal"},
	"filebody_projection.go:projectFileBodyText":                   {"InstalledDocument", "readingLifetimes", "historyOwnerGuard", "fileBodyDocumentIdentity", "fileBodyFrameToken", "TextFrame", "SourceLabels", "TextLabels", "readerMount", "ReaderKeys", "fileBodyReadingValue", "WithMarks", "BodyMarks", "ShowReviews", "mountBodyReviews"},
	"filebody_projection.go:mountBodyReviews":                      {"ReviewLines", "retainWorkingDraftAnchor", "collaborationModel", "bindCollaborationMount", "WithReviews", "discussionContent", "Line", "DisplayedWorkingLine"},
	"discussion/line_reviews.go:ReviewLines":                       {"LineAnchors", "Displayed", "AnchorEditor", "Fresh", "SameAnchor", "ParseAnchor", "Retain", "Strings"},
	"body/text_frame.go:InstalledDocument":                         {"HasSource", "HasPatch", "Document", "Values"},
	"filebody_surface_projection.go:registerBodyItem":              {"commandTargetPolicy", "EncodeArgs", "Key", "Addressed"},
	"filebody_surface_projection.go:projectFileBodySurface":        {"projectFileBodyText", "Surface", "ArtifactSurface", "WithSurface"},
	"filebody_surface_projection.go:bodySurfaceInput":              {"fileBodyReadingValue", "LocationFor", "Target", "ValidFile", "copyPathValues", "CopyPath", "Observe", "RootCount", "Explicit", "bodyDescription"},
	"body/surface.go:Surface":                                      {"Views", "fileMenu", "editorMenu", "diffMenu", "notices", "largeFile", "previewControls", "moduleInfo"},
	"body/menu.go:item":                                            {"Register"},
	"reader_commands.go:readerMount":                               {"CheckSide", "commandOwnerPage", "ReaderSource", "CheckPage", "readerSideVisible", "PageIdentity", "Text", "CheckSource", "TextIdentity", "CheckProjection", "ResolveReader", "definitionText"},
	"reader_pages.go:Reader":                                       {"capturePageBodyReading", "CaptureText", "captureCommandNativeReading", "readerMount", "Bound", "liveOpenPageGuard", "historyOwnerGuard", "fileBodyReadingValue"},
	"reader_pages.go:InstallReader":                                {"WithReading", "PageDelivery", "installDiagnosticReading", "installCommandReading", "requestReaderFocus"},
	"reader_state.go:readerStates":                                 {"Each", "readerMount", "observedReaderState"},
	"reader_state.go:observedReaderState":                          {"Observed", "readerState"},
	"body/reader_target.go:CheckPage":                              {"CheckSource"},
	"body/reader_target.go:ReaderVisible":                          {"HasSource", "HasPatch", "layout"},
	"body_pages.go:PublishBody":                                    {"Presentations", "publishReadModel", "ChangesPreview", "captureBodyComponentPose", "installPreview", "rememberDetail", "Delivery", "configurePageDiff"},
	"body_pages.go:installReadingPosition":                         {"ReadingDelivery", "WithReading", "installBodyState"},
	"body_pages.go:bodyDescription":                                {"Describe", "bodyKey", "fileBodyDiffOptions", "detailConditions", "Disabled"},
	"body_pages.go:BodyPage":                                       {"bodyDescription", "AtWindow", "availability", "fileBodyComponentPose"},
	"body_pages.go:CaptureBody":                                    {"Reason", "availability", "captureBodyComponentPose"},
	"body/delivery.go:AtWindow":                                    {"Reason", "Fit", "fitted"},
	"body/delivery.go:Describe":                                    {"Diff", "DiffContext"},
	"body/diff_view.go:DiffSources":                                {"FixedRevision", "LoadedDiffSource", "HasPrefix"},
	"body/diff_view.go:DiffOptions":                                {"EffectiveContext", "Atoi", "Document", "Values"},
	"body/diff_view.go:DiffTokenAt":                                {"Key", "DiffSummary", "DiffAt"},
	"diff_reading_commands.go:diffReadingToken":                    {"bodyDescription", "DiffTokenAt", "fileBodyReadingValue"},
	"filebody_projection.go:fileBodyDocumentIdentity":              {"bodyKey", "Native", "SourcePath", "Scope"},
	"diff_options.go:diffSources":                                  {"DiffSources", "File", "ReadingTarget", "CurrentPath"},
	"body/pose.go:AcceptsPose":                                     {"HasSource", "HasPatch", "validTextPose", "textLength", "ValidCoordinate"},
	"body/pose.go:validTextPose":                                   {"ValidCoordinate", "IsInf", "IsNaN"},
	"body/pose.go:textLength":                                      {"Length"},
	"body/pose.go:ReadingAt":                                       {"Reading", "HasSource", "HasPatch", "Placed"},
	"body/pose.go:WithPose":                                        {"At", "ReadingAt"},
	"filebody_reading.go:acceptsBodyPose":                          {"Current", "Owns", "Model", "AcceptsPose"},
	"filebody_reading.go:installBodyComponentPose":                 {"WithPose"},
	"filebody_reading.go:capturePageBodyReading":                   {"commandOwnerPage", "CanCapture", "Current", "fileBodyScene", "captureBodyComponentPose"},
	"history/find.go:Update":                                       {"ChangesInput"},
	"history/find.go:ApplyFind":                                    {"WithFind", "WithTermSelection", "WithConditionFocus"},
	"history/enrichment.go:Deliver":                                {"AcceptsBatch", "Failed", "AddRows"},
	"history/window_dispatch.go:Expanded":                          {"ExpansionRequest"},
	"history/window_dispatch.go:Followup":                          {"AfterRead"},
	"history_read_result.go:sourceCurrent":                         {"SameRepository", "SourceCheck", "AcceptsSource"},
	"history_requests.go:continueCommandHistoryResult":             {"Followup", "rememberSearch", "rememberNavigator", "stepHistory"},
	"history/visit_window.go:VisitWindow":                          {"WithFolds", "RebuildVisit", "Revealed"},
	"sidebar/opening.go:Describe":                                  {"Layout", "Scope", "Group", "Reference", "resolve", "SidebarInfo", "Key"},
	"sidebar/opening.go:Matches":                                   {"FromMenu", "valid", "EnabledItem"},
	"sidebar_command_port.go:describeSidebarMenu":                  {"sidebarFrameValid", "sidebarProjectionToken", "sidebarFrameRow", "newNavigationMenuPlan", "sidebarMenu", "Describe", "Admission"},
	"sidebar/quick.go:Quick":                                       {"IsReference", "HasHistory", "Includes", "Excludes", "Marker", "Starred"},
	"sidebar/menu.go:Item":                                         {"Bind", "Register"},
	"sidebar/menu.go:Bind":                                         {"Needs"},
	"sidebar/menu.go:Needs":                                        {"Required"},
	"navigation_menus.go:menuRequiresPage":                         {"commandTargetPolicy", "UsesPage"},
	"navigation_menus.go:sidebarMenu":                              {"referenceActions", "menuPage", "copyMetadata", "recordMenuItem", "sidebarSourceFor", "repositoryCommandKey", "ID"},
	"sidebar/reference_menu.go:Reference":                          {"FavoriteMoves", "Copy", "Item", "HasHistory", "IsReference"},
	"sidebar/reference_menu.go:FavoriteMoves":                      {"FavoritesSource", "Bookmarks", "VisibleStars", "Item"},
	"sidebar/group_menu.go:GroupSort":                              {"Choices", "HoldsReferences", "HoldsFolders", "RanksFavorites", "Item"},
	"sidebar/group_menu.go:Scope":                                  {"ScopeValues", "Strings", "Item"},
	"undo/candidate.go:PendingMove":                                {"OutputID", "Record"},
	"favorites_host.go:saveFavorites":                              {"Stage", "preparePairedPreferenceSnapshot", "writePairedPreferenceSnapshot", "markPairedSequenceEffect", "OrderedFavorites", "capturePendingUndo"},
	"favorites/persistence.go:Stage":                               {"remember", "order"},
	"workspace/installation.go:Installation":                       {"describe", "Location", "Identity", "Contains"},
	"source_navigation.go:installSessionState":                     {"finishStartupPaths", "Installation", "Merged", "Append", "inheritVisits", "installRepositoryOrder"},
	"source_navigation.go:preserveMergedReading":                   {"MergedReading", "installWorktreeMain", "Select"},
	"sidebar_projection.go:sidebarProjection":                      {"cachedSidebarRows", "sidebarBinding", "Token", "List", "Model", "navigationModel"},
	"sidebar/frame.go:Model":                                       {"controls", "Key", "WithSidebarRows", "DisplayLabel", "LabelFocus", "Includes", "Excludes", "Marker", "SidebarRows"},
	"sidebar/frame.go:controls":                                    {"AllCollapsed", "KeyMatches", "Position", "Version", "Serial", "Index", "ModeID"},
	"sidebar/request.go:Plan":                                      {"Token", "Snapshot", "WithCollapsed", "WithFilterCollapsed", "Containers", "Prepare"},
	"sidebar/request.go:ExpansionFor":                              {"covered", "lookup", "CheckScope"},
	"sidebar_host.go:Expand":                                       {"ExpansionFor", "commandOwnerPage", "ResolveExpansion", "forwardIntent", "resolveSidebarInteraction"},
	"sidebar/destination.go:Destination":                           {"RepositoryMatches", "Project", "Token", "Validate", "PageRow", "HistoryLocation", "HasHistory", "Exact"},
	"sidebar/destination.go:Select":                                {"Exact", "SelectCursor"},
	"sidebar_location.go:resolveSidebarLocation":                   {"Destination", "sidebarFront", "resolveHistoryLocation"},
	"sidebar_location.go:applyPageSidebarCursor":                   {"Matches", "liveOpenPageGuard", "List", "Select", "Commit", "installSidebarSelection"},
	"sidebar_host.go:Navigate":                                     {"resolveSidebarLocation", "coordinateLocationAction", "resolveSidebarTag", "forwardIntent", "resolveSidebarPageCreation", "coordinateRead", "resolveSidebarInteraction"},
	"sidebar_commands.go:sidebarFront":                             {"workspaceModalOpen", "catalogSessionMatches", "cachedSidebarRows", "HasHistory", "sidebarBinding"},
	"sidebar_commands.go:cachedSidebarRows":                        {"referenceLookup", "Project", "detachedSidebarContext", "buildSidebarRows", "sortedRefs"},
	"sidebar/projection.go:Project":                                {"rowKey", "build", "BranchLabelFocus", "Collapsed", "FilterCollapsed"},
	"sidebar/projection.go:rowKey":                                 {"Scope", "Visible", "WithCursor", "Capability", "Key"},
	"sidebar/projection.go:Token":                                  {"Identity", "Key"},
	"files/projection.go:Project":                                  {"Rows", "View", "Reframe", "HasChanges", "Numbered"},
	"page_visits.go:restoreHistoryWindow":                          {"stopPrimaryRead", "CancelDetails", "stopDetailRead", "stopStatsRead", "stopFileRead", "stopTreeRead", "VisitWindow"},
	"page_visits.go:navigationContextChanged":                      {"VisitChanged", "hasHistory", "savedHistoryRange"},
	"page_visits.go:stepVisit":                                     {"At", "Worktree", "taskNamed", "Open", "CurrentStep", "navigationFocus", "applyVisit", "IndexAt"},
	"visit_read.go:prepareVisit":                                   {"RequestVisit", "commandOwnerPage", "recentPageVisit", "FixedFile", "resolveFixedFileNavigation", "readingOrigin", "guardPageRead", "finishReadPreparation", "visitStep"},
	"navigator/return_plan.go:CurrentStep":                         {"Index", "Can", "At"},
	"navigator/return_plan.go:Return":                              {"Same", "Stop"},
	"navigator/return_plan.go:Open":                                {"Open", "Identity", "Location"},
	"navigator/return_plan.go:Outcome":                             {"VisitCursor"},
	"history/visit_window.go:RebuildVisit":                         {"WithSeries", "WithQuery", "WithStart", "WithMore", "Rebuilt", "FoldIndex", "CanFold", "IsMerge"},
	"history/visit_window.go:WithVisitSelection":                   {"Clearing", "WithRow", "WithHiddenCursor", "Adding", "Remapped", "VisitCursor"},
	"history/visit_window.go:VisitChanged":                         {"FilterQuery", "DeepEqual", "AppliedRange", "Dynamic", "SameScope"},
	"history/visit_window.go:WithVisitWindow":                      {"WithRowsOf", "WithQuery", "WithStart", "WithMore", "WithCanFold", "WithFolds"},
	"navigation.go:visitDocuments":                                 {"Model", "restoreUnfinished", "Pending", "Visiting", "ID", "Location", "CommitID", "bodyCheckpointTarget", "readVerifiedDocumentsFields"},
	"navigation.go:departingViewport":                              {"visitDocuments", "AtViewport", "writeVerifiedDocumentsFields"},
	"navigation_receipts.go:projectTrail":                          {"FirstDestination", "Contains", "Leaving", "pushVisit", "navigationSnapshot"},
	"navigator/visits.go:CaptureTrail":                             {"currentSnapshot", "At", "Index", "Stop", "live"},
	"navigator/reading_stop.go:Leaving":                            {"IndexAt", "At", "currentSnapshot", "Replaced"},
	"body/pose.go:caret":                                           {"validTextPose", "textLength"},
	"body/pose.go:pending":                                         {"caret"},
	"body/delivery.go:Acknowledge":                                 {"Acknowledges", "Detached"},
	"body/delivery.go:ReadingDelivery":                             {"Place"},
	"body/reader_target.go:PageDelivery":                           {"Place"},
	"body_checkpoint.go:captureBodyReading":                        {"fileBodyReadingValue", "Capture", "bodySurface"},
	"body/pose.go:AtViewport":                                      {"placed", "documentPositions"},
	"body/pose.go:Revisit":                                         {"Reading", "placed", "documentPositions", "pending"},
	"body/pose.go:documentPositions":                               {"ReadingDigests", "HasSource", "HasPatch", "caret"},
	"body/pose.go:placed":                                          {"samePlacement", "sameDiffPlacement", "Placed"},
	"detail_requests.go:readCommandDetail":                         {"prepareDetailRead", "KeepsReading", "capturePage", "beginDetailRead"},
	"detail/read.go:KeepsReading":                                  {"HeadScopedTarget"},
	"navigation.go:freezeVisit":                                    {"Freeze", "Visiting", "capturePage"},
	"navigation.go:shareVisitTips":                                 {"shareFrozenTips"},
	"navigation.go:shareWindow":                                    {"ShareWindow", "Series"},
	"navigation.go:releaseSupersededWindows":                       {"ReleaseWindows", "Series", "hasHistory", "restorePending", "Visiting", "navigationContextChanged"},
	"navigator/freeze.go:Freeze":                                   {"At", "Len", "Equal"},
	"navigator/windows.go:ReleaseWindows":                          {"Update", "Len", "SharesStart"},
	"navigator/windows.go:ShareWindow":                             {"SameStorage", "SharesStart", "SameEndpoints", "Same", "Update"},
	"navigator/windows.go:PushReading":                             {"Loaded", "Len", "Push"},
	"navigator/reading_stop.go:Observed":                           {"DeepEqual", "Stop", "SameTarget"},
	"navigator/reading_stop.go:Captured":                           {"Clone", "VisitCursor", "withReading"},
	"navigator/reading_stop.go:Restored":                           {"Clone", "withReading"},
	"navigation_receipts.go:prepareNavigationProjection":           {"Stop", "Same", "navigationSnapshot"},
	"navigation_receipts.go:navigationSnapshot":                    {"currentVisit", "restoreSnapshot", "Captured", "visitReading"},
	"navigator/delivery.go:Project":                                {"RebuildOnly", "Traits", "FixedRevision"},
	"navigator/remember.go:ReadingCandidate":                       {"FixedRevision"},
	"navigation_receipts.go:projectComparison":                     {"ComparisonPage", "projectRecentPage"},
	"navigation_receipts.go:projectReadingRecent":                  {"ReadingCandidate", "projectRecent"},
	"navigation_receipts.go:rememberExplicitComparison":            {"ExplicitComparison", "comparisonVisitPage", "rememberNavigator"},
	"navigation_receipts.go:navigationReadVisible":                 {"locateOf", "lifecycleOf", "Visible"},
	"navigation_receipts.go:navigationEffectPage":                  {"EffectPage", "ID", "Present"},
	"feature/page_result.go:PublishedPage":                         {"In"},
	"navigator/receipts.go:EffectPage":                             {"Identity", "Location"},
	"navigation_receipts.go:projectRecent":                         {"navigatorVisit", "FirstVisit", "installNavigatorVisit"},
	"navigation_receipts.go:projectRecentRepo":                     {"FirstRepository", "installRecentRepo"},
	"history/published.go:Heading":                                 {"Subject"},
	"navigator/source.go:AddCommit":                                {"Clone"},
	"navigator_sources.go:collectNavigatorSources":                 {"NewBuilder", "Collect", "Session", "Page", "CollectItems", "Capacity", "References", "Commits", "Bookmarks", "RecentPages", "Command", "CommandVisible", "Publish", "publishedNavigatorWindow", "Heading", "CommandKeywords"},
	"navigator/collection.go:Commits":                              {"BeginCommits", "AddCommit", "IsHash", "add"},
	"navigator/collection.go:add":                                  {"Add"},
	"navigator/collection.go:SourceKey":                            {"Key"},
	"navigator/collection_recent.go:Bookmarks":                     {"RecordID", "ID", "Traits", "Label", "add"},
	"navigator/collection_recent.go:RecentPages":                   {"RecordID", "Detail", "add"},
	"navigator_sources.go:publishedNavigatorWindow":                {"SharedPrefix", "Indexed", "Len"},
	"navigator_sources.go:savedNavigatorCommits":                   {"SavedCommits", "Identity"},
	"history/series_list.go:SharedPrefix":                          {"Loaded", "Key", "Len", "pageAt"},
	"history/series_list.go:CollectItems":                          {"Item", "Key", "Len", "ID", "pageAt"},
	"navigation_host.go:consumeNavigatorReport":                    {"navigatorFrameValid", "navigatorToken", "Valid", "Presented", "Interpret", "ResolveSubmit", "executeNavigator", "navigationMenuValid", "ExecuteUICommand", "invokeCommand"},
	"navigator/events.go:ResolveSubmit":                            {"Row", "Count", "Candidate"},
	"navigator/events.go:Interpret":                                {"Text"},
	"navigator_view.go:navigatorSubtitle":                          {"Subtitle", "Excludes", "IncludedCount", "Includes", "Criteria"},
	"navigation_projection.go:navigatorProjection":                 {"navigatorToken", "PanelView", "View", "navigatorCandidateIdentity", "navigatorSubtitle", "validateNav", "navigationReferenceMenu", "includeMenu", "navigationModel"},
	"navigation_projection.go:navigatorCandidateIdentity":          {"navigatorActivation", "commandFormFor", "undoState", "Identity", "referenceLookup", "Token"},
	"navigator/panel_view.go:PanelView":                            {"FocusSerial", "RevealSerial", "ReadingVersion", "CategoryIDs", "Total"},
	"navigator/panel_view.go:View":                                 {"KindLabel", "Icon", "ShowsKind", "ActionHint"},
	"navigator/panel_state.go:Identity":                            {"Key"},
	"navigation_components.go:navigationModel":                     {"PanelLabels", "New"},
	"navigator_actions.go:navigatorCommand":                        {"ResolveCommand", "builtinCommandExists", "Identity", "ID"},
	"navigation_input_commands.go:navigatorActivation":             {"navigatorCommand", "Activation", "UserCommand", "findCommand", "commandNeedsForm"},
	"navigation_input_commands.go:navigatorUIState":                {"Observe", "navigatorToken", "navigatorActivation", "EncodeArgs"},
	"navigation_input_commands.go:navigatorToken":                  {"navigationFocus", "commandRun", "Token"},
	"navigator/panel_state.go:Token":                               {"Count", "Candidate", "Revision", "Key", "Query", "Category"},
	"navigator/panel_state.go:Observe":                             {"Open", "EffectiveSelection", "SelectedID", "Candidate", "Focus"},
	"navigator/activation.go:ResolveCommand":                       {"HasHistory", "IsCommit", "Text"},
	"navigator_actions.go:validateNav":                             {"Validate", "All", "recentPageVisit"},
	"navigator/validation.go:Validate":                             {"Current", "Read", "Identity", "Matches", "Source", "Recent"},
	"navigator_actions.go:executeNavigator":                        {"validateNav", "navigatorActivation", "PageOwner", "ActivationCandidate", "ExecuteUICommand"},
	"navigator_actions.go:navigatorVisit":                          {"Visit", "pageIdentityFor"},
	"navigator/remember.go:Visit":                                  {"Recordable", "CaptureTarget", "BoundedLabel"},
	"navigator_actions.go:navigatorArrived":                        {"Consume", "rememberNavigator"},
	"navigator/remember.go:Consume":                                {"Arrived"},
	"navigator_actions.go:rememberLoadedReadingPage":               {"restorePending", "LoadedCandidate", "rememberNavigator"},
	"navigator/remember.go:LoadedCandidate":                        {"Traits", "ReadingCandidate"},
	"navigator_recent_history.go:readRecentHistoryPage":            {"ReadRecentWindow", "WithRecentWindow", "installHistoryIndex"},
	"history/recent.go:WithRecentWindow":                           {"WithQuery", "WithDraft", "Show", "WithFollow", "Accept", "WithMore", "WithCanFold"},
	"history/recent.go:ReadRecentWindow":                           {"History", "Indexed", "Build", "NewFoldIndex", "CanFold", "Err"},
	"history/recent.go:StartRecent":                                {"InstalledFilter", "WithAppliedFilter", "WithRow", "Adding"},
	"navigator/rebuild.go:CaptureRebuild":                          {"CloneTarget", "RecordID"},
	"navigator/rebuild.go:OpenRepository":                          {"Open", "Identity"},
	"navigator/rebuild.go:ResolvedTarget":                          {"TargetKey", "InvalidTarget"},
	"navigator/rebuild.go:ResolvePath":                             {"SafePath"},
	"navigator/recent_pages.go:ReaderIndex":                        {"Valid", "PreferReader", "Identity", "Location", "pageAt"},
	"navigator/recent_pages.go:MatchReader":                        {"InvalidTarget", "ReadingKey"},
	"navigator/recent_pages.go:PageStatus":                         {"Reason", "InvalidTarget", "ReadingKey", "RecordID"},
	"navigator/recent_pages.go:PageVisit":                          {"Reason", "InvalidTarget", "ValidFile", "RecordID", "At"},
	"navigator_recent.go:recentPageVisit":                          {"PageVisit", "recentOwner", "recentPageMatch"},
	"navigator_page_identity.go:recentPageStatus":                  {"PageStatus", "recentOwner", "recentPageVisit"},
	"search/reading_query.go:SavedReadingQuery":                    {"ShouldRestore", "WithLegacySearch"},
	"navigator_page_identity.go:pageIdentityFor":                   {"behavior", "Identify"},
	"navigator_page_identity.go:searchTarget":                      {"ReadingQuery", "PendingReading", "restoreSnapshot", "listTarget", "failedQuery", "SearchTarget", "Subset", "SavedReadingQuery"},
	"navigator/page_identity.go:Identify":                          {"TargetKey"},
	"navigator/page_identity.go:QueryTarget":                       {"CanonicalQuery"},
	"navigator/page_identity.go:SearchTarget":                      {"CanonicalSubset"},
	"navigator/rebuild.go:RebuildReason":                           {"TargetKey"},
	"navigator/rebuild.go:ReviveComparison":                        {"ComparisonTarget", "SafePath", "FixedRevision", "ForFile"},
	"navigator/rebuild.go:ReviveSearch":                            {"SearchTarget", "FixedRevision", "SafePath"},
	"navigator/rebuild.go:ReviveRevision":                          {"QueryTarget", "ValidHistoryQuery"},
	"navigator/rebuild.go:ReviveTag":                               {"TagTarget", "FixedRevision"},
	"search/reading_query.go:ReadingQuery":                         {"Shown", "Waiting", "Query"},
	"history/file_locator.go:FileLocator":                          {"TipCount", "Tip", "Criteria"},
	"history/row_projection.go:Token":                              {"Sprintf"},
	"history_selection.go:historyProjection":                       {"commandIdentity", "Observe"},
	"history_selection.go:historyProjectionToken":                  {"historyProjection", "Token"},
	"history/row_projection.go:Observe":                            {"RowsKey", "Visible", "RowIndex"},
	"history/frame_rows.go:DisplayTable":                           {"Query", "Len", "Lanes"},
	"history/frame_rows.go:RowKey":                                 {"Criteria", "Key", "Format"},
	"history/frame_rows.go:Rows":                                   {"Field", "Document"},
	"history/frame_rows.go:SideLabels":                             {"Index", "Count"},
	"history/frame_rows.go:Folding":                                {"Control", "Item"},
	"history/toolbar.go:Toolbar":                                   {"Draft", "CountLabel", "CountDetail", "SearchScope", "Lanes", "ConditionFocus", "NormalizeGraphLaneSpacing", "Item"},
	"history/toolbar.go:SearchCommands":                            {"Item", "Control", "ResultMenu"},
	"history/toolbar_status.go:Navigation":                         {"Position", "CanStep", "Hit", "Visible", "Control"},
	"history/toolbar_status.go:Loading":                            {"Control", "More", "Selected", "SearchLabel"},
	"history/toolbar_status.go:ShowProgress":                       {"Counts"},
	"history_projection_details.go:historyDetails":                 {"Conditions", "referenceLookup", "Lookup", "navigationReferenceMenu", "Records", "Where", "SearchLabel"},
	"history/details.go:Conditions":                                {"PageFilters", "TermChips", "Reference", "MenuValues"},
	"history/details.go:BadgeValues":                               {"Description", "Key", "Text"},
	"history/search_bar.go:SearchBar":                              {"TermChips", "DecodeTerms", "HasTerms", "DraftError", "Incomplete", "IsExpression", "Parse", "Control", "Item"},
	"history/search_bar.go:SearchSummary":                          {"Incomplete", "SelectionForTerms", "Progress", "IsExpression", "Parse", "Terms"},
	"history/search_bar.go:TermChips":                              {"SelectionForTerms", "Groups", "Control", "Item"},
	"history_projection.go:registerHistoryItem":                    {"commandSummaryFor", "commandTargetPolicy", "recordMenuItem", "menuPage", "Needs", "AddressFields"},
	"history_projection.go:historyMenuStatus":                      {"hasHistory", "selectedProjection", "HasSelectedCommit", "Slot"},
	"history/controls.go:RowMenus":                                 {"identityMenu", "ResultMenu", "MenuValues", "Item"},
	"history/controls.go:Item":                                     {"Register"},
	"history/selection.go:HasSelectedCommit":                       {"Lookup", "ID", "HasSelection"},
	"history_host.go:consumeHistoryReport":                         {"VerifyMenu", "VerifySelection", "valid", "RecognizesInput", "registerNativeInput", "installHistoryComponentReading", "ConfirmedFocus", "Interpret", "navigationMenuValid", "RegisteredInput", "ExecuteUICommand", "historyFrameToken"},
	"history/events.go:Interpret":                                  {"Index", "Insert", "Alias"},
	"history/events.go:RegisteredInput":                            {"Filter", "Text", "Kind"},
	"history_command_port.go:describeMenu":                         {"valid", "Index", "Commit", "ColumnItems", "OfferMenu", "historySelectionToken", "NewMenu", "RowMenus", "historyMenuStatus"},
	"history_command_port.go:chooseMenu":                           {"Entry", "valid", "Matches", "historySelectionToken", "navigationMenuValid", "ResolveChoice", "installHistoryComponentReading", "ExecuteUICommand"},
	"history/menu.go:ResolveChoice":                                {"GraphSpacing"},
	"history_command_port.go:selectIntent":                         {"valid", "historyProjectionToken", "historySelectionToken", "installHistoryComponentReading", "SelectionArgs", "ExecuteUICommand", "SelectionReceipt", "historyFrameValid", "finishSelection"},
	"history/acknowledgement.go:VerifySelection":                   {"Key", "Equal", "seal"},
	"history/acknowledgement.go:VerifyMenu":                        {"Equal", "seal"},
	"history/row_cache.go:Frame":                                   {"slot", "trim", "Lineage", "ParentCount", "Related", "Lookup", "WithCommitFocus"},
	"history_rows_cache.go:pruneHistoryRows":                       {"Prune", "Version", "Rows", "RowsKey"},
	"page_values.go:supersedeNavigation":                           {"cancelResultOpen", "stopRepositoryOpen", "stopLocateRead", "stopWorktreeRead"},
	"history_read_commands.go:applyMainHistory":                    {"supersedeNavigation", "activateLifecyclePage"},
	"history/location_install.go:UpdatedMetadata":                  {"SameRepository", "Equal"},
	"history/location_install.go:Validate":                         {"refsCurrent"},
	"history/location_install.go:PreviewLocation":                  {"WithoutSelection", "WithFolds", "Accept", "Revealed"},
	"history/location_install.go:LocationRows":                     {"WithRowsOf", "WithFolds"},
	"locate.go:installLocatedReading":                              {"clearPrimaryTarget", "ReopenFile", "installPendingDetail"},
	"history/location_request.go:PrepareLocation":                  {"AppliedRange", "Starting", "Resolve", "Tips"},
	"history/commands.go:selectRows":                               {"Resolve", "InstallSelection"},
	"history_commands.go:location":                                 {"LocateRoute", "resolveHistoryLocation", "MainTarget", "historyOwnerGuard"},
	"history_reading.go:captureHistoryComponentPose":               {"historyComponentPose", "WithFinalPose"},
	"history_reading.go:restoreHistoryPosition":                    {"WithPosition", "RestorePosition"},
	"history_host.go:installHistoryComponentReading":               {"historyFrameValid", "historyProjectionToken", "AcceptFrame", "WithLivePose"},
	"history/pose.go:WithFinalPose":                                {"WithPosition", "WithGraphX", "WithConditionX", "WithConditionY"},
	"history/pose.go:Accept":                                       {"ValidCoordinate"},
	"history_reading.go:revealVisitedCommit":                       {"VisitedRow", "revealHistoryRow"},
	"history_read_result.go:installHistoryReading":                 {"Preferred", "ReadingChange", "ResumeCursor", "restoreHistoryReadingAnchor", "detailMatchesSnapshot", "WithReading", "DetailSource"},
	"history/window_install.go:ReadingChange":                      {"Selected", "Len", "Has"},
	"history/window_install.go:ReadingAnchor":                      {"VisibleRow", "Row"},
	"history/window_install.go:ResumeCursor":                       {"Remapped", "Cursor"},
	"history/window_install.go:RestoredSelection":                  {"Selecting", "Adding"},
	"history_read_result.go:restoreHistoryReadingAnchor":           {"ReadingAnchor", "restoreHistoryPosition", "revealHistoryRow"},
	"history/matchers.go:Decorate":                                 {"DeferHighlights", "Highlight", "WithLocate", "Current", "highlights", "Document"},
	"history/matchers.go:Field":                                    {"Matcher", "Highlights"},
	"history/matchers.go:highlights":                               {"Highlights"},
	"history/table_view.go:Comparison":                             {"Filtered", "ID"},
	"history/table_view.go:Filtered":                               {"Filtered", "Query", "Key"},
	"history/table_view.go:FindRows":                               {"ResolvedResult", "Search", "Current", "Blocks"},
	"history/find.go:CheckFind":                                    {"status", "CheckEdit", "ValidateEdit"},
	"history/find.go:FindRows":                                     {"rows"},
	"history_list.go:historyListProjection":                        {"historyProjectionToken", "Listed", "ComparisonList", "List"},
	"history/conditions.go:PageConditions":                         {"PageReferences"},
	"history/queries.go:FilterView":                                {"Status", "RetryDisabled", "Failed"},
	"history/locate_view.go:CanStep":                               {"CheckAction", "CanStep"},
	"history/conditions.go:CheckEdit":                              {"ReadNotReady"},
	"history/scan_delivery.go:FollowUp":                            {"CheckAction", "CheckCurrent"},
	"history/scan_delivery.go:TargetStep":                          {"Lookup", "NeedsPreview"},
	"history/scan_delivery.go:Scan":                                {"Scan", "Candidates"},
	"history/scan_delivery.go:ReceiveJump":                         {"focused", "current", "Failed"},
	"history/scan_delivery.go:ReceivePreview":                      {"focused", "CanPreview", "WithPreview", "Failed"},
	"history/scan_delivery.go:AfterJump":                           {"WithRow", "Lookup", "WithHiddenCursor"},
	"history_scan.go:ensureLocateScan":                             {"NeedsScan", "resetScan", "Track"},
	"history_scan.go:reconcileHistoryScan":                         {"Available", "advanceHistoryScan", "stopHistoryWake"},
	"history/locate_view.go:Locate":                                {"Complete", "CanceledFor", "Matches", "Status", "Problem"},
	"history/locate_view.go:Steps":                                 {"FindSteps", "NeedsLocal", "WithLocal"},
	"history/locate_view.go:ActionFor":                             {"CheckAction", "After"},
	"history/move.go:ResolveMove":                                  {"Plan", "At"},
	"history/move.go:Delivery":                                     {"Direction", "Hit", "NeedsRead"},
	"history/locate_view.go:Resolve":                               {"Resolve", "EncodeTerms"},
	"history/enrichment.go:PrepareControl":                         {"Current", "Change", "ReadNotReady", "Snapshot"},
	"history/enrichment.go:Schedule":                               {"Failed", "Advance"},
	"history/enrichment.go:AddRows":                                {"Extended"},
	"history/enrichment.go:AcceptsBatch":                           {"Current", "Paused"},
	"undo_commands.go:undoReplayGuard":                             {"Recheck", "ReplayCurrent", "historyOwnerGuard", "Matches"},
	"undo_commands.go:prepareUndoMove":                             {"OutputID", "PrepareMove", "Moving", "CheckContext"},
	"favorites_inverse.go:persistUndoFavorite":                     {"Snapshot", "PendingMove", "preparePairedPreferenceSnapshot", "writePairedPreferenceSnapshot", "markPairedSequenceEffect"},
	"workspace_commands.go:applyWorkspace":                         {"Recheck", "Handoff", "Effects", "ForUndo", "Commit", "install"},
	"detail_checkpoint.go:captureUnpublishedFile":                  {"FileCheckpoint", "detailFileBelongsToSelection", "WithoutFile", "writeFileTreeReadingFields", "writeReaderModeFields"},
	"reading_load.go:installReadingList":                           {"ListedTarget", "Visiting", "installTarget", "installFilesState"},
	"pages/load.go:ListedTarget":                                   {"Renamed", "Traits"},
	"task_cancel_commands.go:cancelPageRead":                       {"Stop", "AfterDetailCancellation", "clearCommitDetails"},
	"reading.go:syncReadingSettings":                               {"AppliedReading", "configurePageDiff"},
	"diff_options.go:configurePageDiff":                            {"effectiveReadingOptions", "WithPageContext"},
	"body/state.go:WithPageContext":                                {"EffectiveContext", "Reading"},
	"pages.go:refreshPage":                                         {"RefreshStep", "RepositoryRefresh", "DeferredRefresh", "Refreshed", "installPageMetadata", "restoreCommandPage", "SameWorktree"},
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
	"read_lifecycle.go:readLifecycleGuard":                         {"BeforeReading", "catalogReloadTargetValid", "catalogActivationValid", "fixedFileFence", "matches", "Origin", "liveOpenPageGuard", "Guard", "ReadingGuard", "RepositoryGuard", "commandJobFor", "Owns"},
	"reading_fence.go:canActivateDestination":                      {"MayActivate", "current", "focusJobs"},
	"read_lifecycle.go:applyReadLifecycle":                         {"focusJobs", "readingFence"},
	"read_lifecycle.go:beginReadLifecycle":                         {"Target", "SetReadingTarget"},
	"history/resume.go:Resume":                                     {"Resolve"},
	"body/reading_restore.go:RestoredReading":                      {"Mutable", "MutableComparison", "WithSavedDocument", "RestoredPanel", "pending", "Place"},
	"body_checkpoint.go:restoreReadingPreview":                     {"MayRestore", "RestoredReading", "RestorablePreview", "installPreview", "DropReading", "TextSurface"},
	"reader_commands.go:fieldKey":                                  {"ReaderFieldKey"},
	"palette/display.go:FieldKey":                                  {"ReaderFieldKey"},
	"command_sequence_context.go:sequenceLeafOwner":                {"Resolve", "def.target", "a.catalogSessionMatches", "Contains", "Present"},
	"command_sequence_context.go:captureSequenceContext":           {"Capture", "PublishedPage", "navigationEffectPage", "historyOwnerGuard"},
	"feature/exports.go:Outputs":                                   {"PublishedPage", "Content", "put"},
	"command_sequence_execution.go:Result":                         {"Running", "executionResult", "Outputs", "navigationEffectPage"},
	"command_sequence_context.go:checkStepSources":                 {"Sources", "Contains", "catalogSessionMatches", "navigationEffectPage"},
	"sequence/advance.go:pop":                                      {"Clone", "remember"},
	"commandschema/validate.go:validateSteps":                      {"Output", "Sources", "inputSources"},
	"commandschema/outputs.go:finalOutputs":                        {"Lookup"},
	"command_sequence_execution.go:executeUserSequence":            {"Prepare", "IssueText", "startSequencePlan"},
	"command_sequence_execution.go:startSequencePlan":              {"NewDriver", "Grouped", "Start", "closeSequencePanels", "Drive", "executionResult", "historyOwnerGuard"},
	"command_sequence_execution.go:newSequenceFrame":               {"New", "BeginTask", "FinishBody", "prepareCommandInvocation", "beginCommandRecord", "captureExecutionReceipts", "rememberCommandExecution"},
	"command_sequence_execution.go:executeSequenceLeaf":            {"checkSequenceInverse", "sequenceLeafOwner", "checkStepSources", "CheckGroup", "JSON", "dispatchSequenceStep"},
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
	"sequence/advance.go:advance":                                  {"Arguments", "sources", "Definition", "Inputs", "newFrame", "Invoke", "hasEffects", "Await", "Stop"},
	"sequence/advance.go:Drive":                                    {"Closing", "Stop", "resume", "pop", "advance"},
	"sequence/advance.go:resume":                                   {"Result", "Committed", "hasEffects", "remember", "Stop"},
	"sequence/finish.go:Stop":                                      {"CancelChild", "hasEffects", "finishFrame", "finish"},
	"sequence/target.go:Resolve":                                   {"Selectors", "UsesPage", "TracksAddress", "RepositoryMatches", "PageMatches", "Available", "Present", "RepositoryKey", "PageKey", "Current"},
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
	"settings_host.go:settingsCLI":                                 {"Describe", "cliInstance", "ReportState", "ReportPreview", "ReportVersion"},
	"settings_host.go:consumeSettingsReport":                       {"Check", "Fits", "Order", "UsesReport", "ReportState", "ReportVersion", "bindReport", "withReport", "ExecuteUICommand"},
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
	"panel_open_commands.go:applyPanelOpen":                        {"panelOpenKey", "valid", "Valid", "Result", "Stops", "CommitGuard", "Install", "Settle", "StopReading", "Publication", "CheckDismissals", "ReadTransaction"},
	"panels/opening.go:Key":                                        {"Panel", "Diagnostic", "Settings", "SSH", "Commands", "Updates", "Key"},
	"panels/opening.go:Publication":                                {"RequestCancellation", "DeferVersionFocus", "Show", "Yield", "In", "current"},
	"draft_commands.go:draftFormState":                             {"draftSources", "Read"},
	"draft_commands.go:draftFormStates":                            {"draftSources", "All", "Shown", "Profile"},
	"draft_commands.go:EditDraft":                                  {"PrepareDraft", "setCatalogPath", "setSSHForm", "coordinateAuxiliary"},
	"panels/draft_view.go:Read":                                    {"Theme", "Local", "SSH", "Entry", "Profile", "draftForm"},
	"panels/draft_view.go:draftForm":                               {"DraftToken", "Key", "Clone"},
	"panels/draft_view.go:PrepareDraft":                            {"With", "DraftFact", "Set"},
	"panel_coordination.go:preparePanelCoordination":               {"Admit", "observedWindows", "FollowReplay", "BindReplay", "historyOwnerGuard", "Attach", "Detach", "coordinateCommittedPanels", "finishActivityArrival"},
	"panel_coordination.go:coordinateCommittedPanels":              {"Next", "DismissNavigator", "OpenedUtility", "DismissSettings", "observeActivityArrival", "PublishedPage", "ReplayReady", "closeReplayedSearchRecords", "coordinateToolbarUse"},
	"panel_coordination.go:observeActivityArrival":                 {"navigationEffectPage", "foregroundPage", "navigationFocus"},
	"panel_coordination.go:current":                                {"navigationFocus", "foregroundPage"},
	"panel_coordination.go:awaitActivityArrival":                   {"current", "HasActivity", "readingJob", "readingCompletion", "localTask", "WaitForReader", "awaitActivityArrival"},
	"panel_coordination.go:finishActivityArrival":                  {"current", "panelNavigationReady", "DismissActivity", "observedWindows", "coordinatePanelClose"},
	"panel_coordination.go:closeReplayedSearchRecords":             {"Match", "liveHistoryGuard", "Matches", "CloseAfterReplay", "CommitRelated"},
	"toolbar_use.go:coordinateToolbarUse":                          {"CheckContext", "UseEffect", "Learn", "RequireRelated", "persistPrefs", "CommitRelated"},
	"panels/follow.go:DismissActivity":                             {"SameActivity"},
	"settings/toolbar.go:UseEffect":                                {"OpenerOf", "In"},
	"command_projection.go:projectCommandPanel":                    {"commandPanelObservation", "Describe", "Fill", "formDefinition", "panelCommandArguments", "projectCommandBody"},
	"command_targets.go:operationTargets":                          {"Operands", "subjectVersion", "commandOwnerPage", "bindReport", "Find"},
	"palette/book.go:Operands":                                     {"entry", "visit"},
	"sequence/arguments.go:Arguments":                              {"BindInputs", "JSON"},
	"command_projection.go:commandExecutionContext":                {"observeState", "commandTargets", "operationTargets", "scope", "RevisionReaders", "Choices", "ForCommand", "ExecutionContext", "PanelToken"},
	"palette/panel_display.go:Fill":                                {"Shows", "Suggestions", "Lifetime", "EnumLabel"},
	"command_projection.go:projectCommandBody":                     {"readerMount", "Describe"},
	"command_projection.go:commandProjection":                      {"projectCommandLibrary", "projectCommandPanel", "Labels", "IconNames", "LiveBodies"},
	"command_projection.go:projectCommandLibrary":                  {"ProjectLibrary", "commandWindow", "commandObservationSpecs", "builtinCommandSpec", "definitionText", "projectCommandBody"},
	"palette/library_display.go:ProjectLibrary":                    {"Match", "Draft", "DraftToken", "describeEditor", "describeUser", "describeBuiltin"},
	"palette/library_display.go:describeEditor":                    {"Check", "RunDisabled", "ShortcutLabel", "DiagnosticOffset", "IssueText"},
	"command_host.go:acceptCommandSource":                          {"SourceFields", "invokeCommand", "SourceResult", "commandFrameValid", "SameDraft", "SourceOutcome", "MatchesEdit", "EditOutcome"},
	"command_host.go:consumeCommandReport":                         {"Plan", "InputKeys", "commandFrameValid", "acceptCommandSource", "ChangedFolds", "ExecuteUICommand", "executePanelRequest", "UICommandResult"},
	"palette/actions.go:Plan":                                      {"ContainsFunc", "Marshal", "FormToken"},
	"palette/native_report.go:SourceFields":                        {"Marshal"},
	"ui_command_panel.go:commandFormDisabled":                      {"Disabled", "commandOwnerPage", "UsesPage", "TracksAddress", "panelCommandArguments", "commandTarget", "summary"},
	"ui_command_panel.go:panelOwnerContext":                        {"Context", "commandOwnerPage", "sidebarContext"},
	"palette/target.go:Disabled":                                   {"Decode", "NeedsPage", "Page", "MatchesPage", "Repository", "Current"},
	"command_component_reading.go:commandBodyBinding":              {"BodyBinding", "readerMount"},
	"command_component_reading.go:installCommandComponentReading":  {"commandBodyBinding", "PlacedReading", "WithReading", "MatchesBody"},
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
	"clipboard_commands.go:clipboardChoices":                       {"commandOwnerPage", "copyHeaderValues", "PageFilters"},
	"clipboard/suggestions.go:suggestions":                         {"Describe", "metadata"},
	"clipboard/suggestions.go:Suggestions":                         {"Describe", "Numbers", "Page", "suggestions"},
	"clipboard/options.go:HeaderOptions":                           {"Header", "Headers"},
	"history/condition_text.go:ConditionText":                      {"Terms", "Find", "Of", "Format"},
	"command_form_candidates.go:commandSuggestions":                {"Candidates", "SuggestPaths"},
	"command_form_workspace.go:pageForms":                          {"BusyJobNames", "ranked"},
	"command_form_workspace.go:navigationForms":                    {"RecentLabel", "EnabledTargets"},
	"command_forms.go:share":                                       {"add"},
	"palette/candidates.go:Candidates":                             {"NewSuggestions", "commits", "Values", "pathSuggestions"},
	"command_form_fields.go:panelCommandArguments":                 {"Arguments", "Shows"},

	"ui_command_persistence.go:restoreCommandPanel":      {"SavedFields", "Restore", "bindPanelPage", "UIState", "RestoredState", "RestoreReading", "RebuildOutput"},
	"palette/publication.go:SavedFields":                 {"FormValues", "lookup", "user", "normalizer"},
	"palette/fields.go:FormValues":                       {"Kind"},
	"command_metadata.go:commandDefinitionInfo":          {"BuiltinInfo", "info", "commandBinding", "CommandPolicy"},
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
	"object_ui.go:objectFiles":                           {"displayedFiles", "ListedAddress", "Options", "Count", "InOrder", "Highlighted", "Row", "FixedAddress"},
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
	"cli_ui_state.go:cliUIPage":                          {"ResolvePage", "cliUIRepository", "cliPageDirectory"},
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
	"todo_item_navigation.go:resolveTodoItemOpen":        {"LocalItem", "prepareShowIntent", "ResolveItem"},
	"todo_item_navigation.go:todoItemDestinationCurrent": {"Published", "ItemCurrent"},
	"cli/show_read.go:ReadShow":                          {"ForFile", "WithComparison", "Read", "Open", "Commit", "prepare", "validate"},
	"cli/show_read.go:validate":                          {"RequiresDiffLine", "DiffRow", "ValidateReading"},
	"cli_ui_find.go:cliUIFindResult":                     {"Accepts", "Result", "cliSearchResponse", "cliUIPage", "Search"},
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
	"cli_marks.go:submitCLIMark":                         {"ExecuteUICommand", "Arguments", "Result", "BeginMark"},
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
	"history_filter.go:historyFilter":                    {"historySourcePending", "FilterView", "queryRetryContext"},
	"query_failure.go:retryQueryDisabled":                {"queryRetryContext", "RetryDisabled"},
	"shell_progress.go:shellProgress":                    {"historyFilter"},
	"history_background.go:backgroundPlan":               {"historyFilter", "PrepareControl", "Control", "Interrupted"},
	"cli_ui_find.go:cliUIFindAvailability":               {"historyFilter", "FindAvailability", "todoFindProjection"},
	"cli_history_search.go:cliHistoryCommand":            {"historyFilter", "HistoryCommand", "cancelArguments"},
	"cli_history_search.go:cliBackground":                {"historyFilter", "Describe", "backgroundStatus"},
	"reading_model.go:displayedReading":                  {"readingOnSide"},
	"reading_model.go:readingOnSide":                     {"automationDiffSource", "OnSide", "fileBodyReadingValue"},
	"cli_marks.go:cliMarkTarget":                         {"MarkTarget", "readingOnSide", "SameAnchor", "Current", "discussionContent", "Line"},
	"cli_ui_state.go:cliSelectionReference":              {"readingOnSide", "SelectionReference", "discussionContent", "Line"},
	"object_ui.go:objectUI":                              {"Route", "displayedHistory", "displayedFiles", "Adjacent", "submitObject", "readObjectPage", "AdjacentCommit"},
	"object_ui.go:objectBody":                            {"readingOnSide", "Body", "fileBodyComponentPose"},
	"object_ui.go:objectViewport":                        {"readingOnSide", "Viewport"},
	"history_table.go:displayedHistory":                  {"historyListProjection", "findInHistoryList", "Comparison", "Cursor", "History", "observedSelection"},
	"history_projection.go:projectHistory":               {"historyFilter", "displayedHistory", "historyLocate", "Decorate", "Frame", "SearchBar", "cancelArguments", "jobRefs", "historyDetails", "BadgeValues", "EditBlocked", "Toolbar", "SearchCommands", "Navigation", "Loading", "ShowProgress", "DisplayTable", "RowKey", "Rows", "SideLabels", "Folding", "Labels"},
	"history_scan.go:advanceHistoryScan":                 {"Reconcile", "Advance", "Scan", "Read", "Delivered", "PreviewCurrent", "ownsLocateScan", "planLocateMove", "applyLocateMove", "FollowUp", "DropMove", "Published"},
	"history/move.go:Plan":                               {"Position", "Offset", "Step"},
	"history/move.go:At":                                 {"Lookup", "NeedsPreview"},
	"history/move.go:PreviewCurrent":                     {"CheckCurrent", "Lookup", "NeedsPreview", "Position"},
	"history_locate.go:locateSteps":                      {"Steps"},
	"history/scan.go:Read":                               {"Resolve", "MatchTerms", "Membership"},
	"history/location.go:Read":                           {"Refreshed", "prepareHistoryLocation"},
	"history/read.go:Load":                               {"ReadWindow", "Advance", "RememberLoadedFilter"},
	"history/range.go:Refreshed":                         {"ReadMetadata", "Resolve"},
	"history_scan.go:readFindTarget":                     {"Jump", "Extend", "ownsLocateScan", "revealFindHit", "ReceiveJump", "AfterJump", "TargetStep", "JumpRow"},
	"history_scan.go:readFindPreview":                    {"ownsLocateScan", "ReceivePreview"},
	"history_locate.go:historyLocate":                    {"historyFilter", "resolveLocate", "Locate"},
	"history_locate.go:completeLocate":                   {"Complete"},
	"history_locate.go:historyLocateAction":              {"historyLocate", "planLocateMove", "applyLocateMove", "ValidateAction", "ActionFor", "Requested"},
	"history_locate.go:planLocateMove":                   {"locateSteps", "ResolveMove"},
	"history_locate.go:applyLocateMove":                  {"ensureLocateScan", "revealFindHit", "Delivery", "Pending", "dropLocateMove"},
	"history_locate.go:canStepHistoryFind":               {"historyLocate", "locateSteps", "CanStep", "LocalStep"},
	"history_search.go:historySearchState":               {"historyFilter", "historyLocate", "SearchSummary", "Paused"},
	"history_read_result.go:beginHistoryRead":            {"PrepareRead", "Load", "invalidateLocateIndex", "Passive", "Dispatch", "Expanded", "ContinueWindow", "authorized", "start", "nextPageRead", "Reading"},
	"keyboard_pages.go:Step":                             {"canStepHistoryFind"},

	"history_commands.go:Coordinate":                 {"CheckSearch", "resolveSearchLocation", "prepareHistoryCommand", "coordinateRead", "CommandPath", "display"},
	"history_read_commands.go:prepareHistoryCommand": {"readingOrigin", "guardPageRead", "finishReadPreparation", "prepareHistoryInputs", "CommandPath", "RequiresClearPanel", "Inline", "CodeDestination", "ScopeOperation"},
	"command_form_reading.go:historyForms":           {"history.SearchField", "history.FindField", "ByMode", "SuggestScope", "SuggestFolds"},
	"history/find.go:PrepareFind":                    {"EditEffectiveTerms", "Resolve", "Change", "MoveEditing", "FindSummary"},
	"history/local.go:Search":                        {"NewFindMatcher", "Index", "localHits"},
	"history/tracker.go:Reconcile":                   {"CanceledFor"},
	"history/tracker.go:Owns":                        {"Matches"},
	"history/enrichment.go:Starting":                 {"Generation", "CompleteMessages"},
	"history/enrichment.go:Failed":                   {"Retry"},
	"history/terms.go:termField":                     {"fieldsForTermEdit"},
	"history/terms.go:SearchField":                   {"termField"},
	"history/terms.go:FindField":                     {"termField"},
	"history/inputs.go:PrepareInputs":                {"filterTermChange", "PrepareInputs", "inputsFor"},
	"history_commands.go:historyConditionsFor":       {"historyFilter", "restoreUnfinished", "PageConditions"},
	"history/scan.go:Extend":                         {"Resolve", "ReadFindWindow"},
	"history/requests.go:prepareHistorySearch":       {"ValidateEdit", "Coordinate"},
	"history/terms.go:ValidateEdit":                  {"fieldsForTermEdit"},
	"history_input_commands.go:prepareHistoryInputs": {"historyConditionsFor", "PrepareInputs", "conditionBase"},
	"list_find.go:historyFindPlan":                   {"historyLocateAction", "dropLocateMove", "CheckFind", "historyFilter", "PrepareFind", "FindRows", "ApplyFind", "Update", "Requested"},
	"history/terms.go:filterTermChange":              {"EditEffectiveTerms", "Change", "Resolve", "Append"},
	"history/terms.go:EditEffectiveTerms":            {"applyTermEdit"},
	"history/terms.go:applyTermEdit":                 {"Parse", "Append", "Change"},
	"searchterm/edit.go:Change":                      {"Index", "Append", "replacementTerm", "changeGroup", "deleteTerms", "ValidateTerms"},
	"searchterm/find.go:draftTerms":                  {"replacementTerm", "Append"},

	"list_find.go:findInHistoryList":                        {"completeLocate", "FindRows", "ClearCriteria"},
	"cli_local.go:prepareLocalRequest":                      {"cliAccess", "cliFindGuard", "cliViewToken"},
	"cli_find_guard.go:cliFindGuard":                        {"cliUIFindAvailability", "historyOwner", "pageMountScene", "historyListProjection", "activeHistoryFind", "historyLocate", "cliHistoryFindToken", "todoFindProjection", "TodoToken", "CompareToken"},
	"cli_find_guard.go:cliHistoryFindToken":                 {"historyFilter", "historyBackgroundGeneration", "Token", "NavigationQueryToken", "observations", "InputSnapshot"},
	"cli_ui_find.go:cliUIFindView":                          {"cliFindGuard", "findInHistoryList", "Position", "WithPosition", "todoPosition"},
	"cli_ui_find.go:cliUIFind":                              {"cliFindGuard", "cliListSearchInputPending", "ExecuteUICommand", "PlanFind", "FindFailure", "cliUIPage", "AcceptFind"},
	"history_background.go:advanceHistoryWorkers":           {"Starting", "Batch", "Schedule", "CheckWindow", "Deliver"},
	"cli_ui_find.go:cliSearchResponse":                      {"historyFilter", "historyLocate", "SearchResponse"},
	"cli_history_search.go:cliHistorySearch":                {"historyFilter", "historyLocate", "cliFilter", "cliLocate", "Describe"},
	"comparison_pages.go:comparisonListCommit":              {"displayedHistory"},
	"cli_ui_show.go:cliShow":                                {"PlanShow", "cliMarkTarget", "ExecuteUICommand", "cliShowResult", "cliUIPage", "BeginShow", "RecordShow"},
	"detail/request.go:ForSide":                             {"WithSide"},
	"detail_read_result.go:readFileSide":                    {"beginDetailRead", "prepareDetailRead"},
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
	"external_pages.go:readExternalPage":                    {"prepareDetailRead", "Refresh", "HistoryWindow"},
	"cli_ui_show.go:installCLIShow":                         {"newReadingPage", "openPreparedReading"},
	"cli_ui_state.go:cliDisplayedTarget":                    {"displayedReading"},
	"cli_ui_state.go:cliViewToken":                          {"displayedReading", "ComparisonRows", "Token", "ViewRows", "ReadingRowsToken"},
	"result_navigation.go:openMatchedFile":                  {"newReadingPage", "openPreparedReading", "Prepare", "readingSources"},
	"page_destination.go:Pin":                               {"newReadingPage", "addReadingPage", "Pinned"},
	"page_creation_commands.go:openSubmodulePage":           {"newReadingPage", "addReadingPage"},
	"navigator_recent_typed.go:reopenComparison":            {"Prepare", "readingSources", "installReadingLoad", "ResolvePath", "ReopenedTitle", "EmptyChangeNotice"},
	"navigator_recent_typed.go:rebuildRecentTypedPage":      {"readingStillCurrent", "matchesReading", "ReadingKey", "supersedeNavigation", "CaptureRebuild", "HistoryReadPolicy", "OpenRepository", "ResolvedTarget", "recentPageVisit", "recentPageMatch", "PageSetup", "StartRecent", "publishReadLifecycle"},
	"navigator_recent.go:recentPageMatch":                   {"chooseReadingPage", "matchesReading", "MatchReader"},
	"navigator_page_identity.go:recentPageIndex":            {"ReaderIndex", "Kind", "readingKey", "savedReaderLocation", "Len"},
	"reading_reuse.go:sameReadingTarget":                    {"readingKey", "matchesReading", "SameReader", "ReusableFile", "Explicit"},
	"reading_reuse.go:readingCompletion":                    {"AlsoObserve"},
	"reading_reuse.go:whenReadingReady":                     {"readingStillCurrent", "InspectReader", "WaitForReader", "readingCompletion", "Matches"},
	"pages/load.go:Prepare":                                 {"ListRequest", "Select", "FileRequest", "ResolveWorkingBase", "CheckReadHead", "ReadFixedEnds"},
	"reading_load.go:installReadingLoad":                    {"installTarget", "installComparisonEnds", "installReadingList"},
	"detail_read_result.go:prepareDetailRead":               {"ForTree", "PrepareList", "ExplicitCommits", "NeedsWholeTree", "SideRequest"},
	"detail/request.go:ForList":                             {"ListRequest"},
	"detail_read_result.go:beginDetailRead":                 {"Load", "Verified", "LocalMerge", "Immediate", "NeedsEndpoints", "ReadDirectory", "KeepPrior", "authorized", "start", "nextPageRead", "CanBegin", "ContinueMerge", "RetryHead"},
	"detail/read.go:Load":                                   {"FileRequest", "Select", "ResolveWorkingBase", "CheckWorkingFileBase"},
	"detail/read.go:Verified":                               {"CheckReadHead"},
	"detail_read_result.go:installDetailResult":             {"installComparisonEnds", "installReadingList", "installTarget", "Completion", "Delivery", "FailedRequest", "ReceivedDetail", "MergePaths", "WithCounts", "SidePreview", "LoadedTree", "ContentUpdate"},
	"page_checkpoint.go:captureReadingDestination":          {"persistentTarget", "saveTarget"},
	"page_checkpoint.go:installReadingDestination":          {"target", "installTarget"},
	"page_visits.go:currentVisit":                           {"persistentTarget", "WithComparison", "SelectedIDs"},
	"page_visits.go:applyVisit":                             {"installTarget", "Restored", "Stop", "Return", "InPage", "Outcome", "VisitKind", "WithVisitWindow", "WithVisitSelection", "publishReadLifecycle", "restoreHistoryWindow", "revealVisitedCommit", "Leaving", "visitDocuments", "Revisit", "installReadingPosition"},
	"navigator/trail.go:Same":                               {"SameTarget", "FilterQuery"},
	"navigator/trail.go:SameTarget":                         {"SameHeadScopedTarget"},
	"navigator/trail.go:Push":                               {"Stop", "Same", "FilledBy", "Replaced"},
	"navigator/trail.go:Reconciles":                         {"Same", "FilledBy", "SameTarget"},
	"navigator/state.go:Presentation":                       {"Capture", "Refresh"},
	"navigation_host.go:prepareNavigatorPresentation":       {"Presentation", "Context"},
	"sidebar_reference_read.go:sidebarReferenceReadCurrent": {"Reading", "sidebarReferenceKey"},
	"sidebar_reference_read.go:installSidebarReferenceRead": {"sidebarReferenceReadCurrent", "Delivered"},
	"sidebar_commands.go:resolveSidebarInteraction":         {"Targets", "sidebarPageToken", "Plan", "sidebarRowsSnapshot", "detachedSidebarContext", "sidebarContainerRows"},
	"sidebar_commands.go:applySidebarInteraction":           {"sidebarInteractionGuard", "Effects", "Install", "Commit"},
	"sidebar/interaction.go:Prepare":                        {"Prepare", "snapshotRows", "KeyMatches", "describeInteraction"},
	"sidebar/interaction.go:snapshotRows":                   {"RowKey"},
	"sidebar/cursor.go:EffectiveCursor":                     {"CursorIndex", "RowKey"},
	"sidebar/cursor.go:CursorIndex":                         {"KeyMatches"},
	"navigation_input_commands.go:Panel":                    {"Prepare", "Set"},
	"page_visits.go:visitAlreadyObserved":                   {"Observed", "SameStorage", "persistentTarget", "IndexAt"},
	"navigation.go:pushVisit":                               {"PushReading"},
	"navigation_receipts.go:reconcileNavigationPage":        {"Stop", "Reconciles", "replaceVisit"},
	"navigation_receipts.go:updateNavigationReading":        {"currentVisit", "replaceVisit", "Stop", "Same"},
	"navigation_receipts.go:consumeNavigationReceipt":       {"updateNavigationReading", "Accept", "PublishedPage", "navigationEffectPage", "InstalledRepository", "Project", "foregroundPage", "navigationReadVisible", "projectTrail", "projectComparison", "reconcileNavigationPage", "installRecent"},
	"navigator_checkpoint.go:captureTrail":                  {"saveTarget"},
	"file_selection_execution.go:FilePage":                  {"captureReadingSelection", "WithAvailability", "ClosedFilePage"},
	"body/selection.go:live":                                {"matches", "SameComparison"},
	"file_selection_execution.go:BeginFile":                 {"runTask", "PrepareRead"},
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
	"cli/object_reading.go:ListedAddress":                  {"FileSource"},
	"files/observe.go:Adjacent":                            {"InOrder"},
	"filetree_projection.go:projectFileTree":               {"displayedFiles", "Project"},
	"files/view.go:Rows":                                   {"Row"},
	"cli_ui_state.go:cliUIState":                           {"cliUIPage", "Fill"},
	"cli_ui_state.go:cliViewReading":                       {"displayedFiles", "ProjectReading", "cliDisplayedTarget"},
	"cli_ui_state.go:cliViewStatus":                        {"sourceRefreshing", "restoreUnfinished", "ProjectStatus", "PlacePending"},
	"cli_ui_state.go:cliViewActions":                       {"historyFilter", "ProjectActions"},
	"cli_ui_state.go:cliViewSelection":                     {"ProjectSelection", "cliUISelection", "cliUIRegions"},
	"object_git.go:planObjectGit":                          {"PlanGit", "newExecutionBinding", "AppliedRange"},
	"cli/git.go:Read":                                      {"Refreshed"},
	"history_location_execution.go:applyHistoryLocation":   {"Read", "PrepareLocation", "StopPrimary", "LocationInput", "WithLocationDraft"},
	"history_location_execution.go:publishHistoryLocation": {"historyRefsVersion", "installPageMetadata", "installHistoryRange", "PreviewLocation", "UpdatedMetadata", "Validate", "LocationWindow", "LocationRows", "installLocatedReading", "Selection"},
	"history_read_result.go:installHistoryResult":          {"installHistoryRange", "Step", "Start", "Published", "ResetWindow", "ExternalRow", "ExpandDetail", "Update", "ReceiveRows"},
	"history_checkpoint.go:restoreHistoryQuery":            {"savedHistoryRange", "Resume"},
}

func auditReadingFunc(name string, fn *ast.FuncDecl) []string {
	key := name + ":" + fn.Name.Name
	var bad []string
	if key == "navigator/delivery.go:Project" {
		body := nodePublicationText(fn.Body)
		if !strings.Contains(body, "page.Delivery") || !strings.Contains(body, "page.BodyKind") || strings.Contains(body, "BodyFact.In") {
			bad = append(bad, "navigation did not consume the shared page delivery")
		}
	}
	if key == "sequence/arguments.go:Arguments" && !strings.Contains(nodePublicationText(fn.Body), "value, present := result.Outputs[binding.Field]") {
		bad = append(bad, "step binding ignores field presence")
	}
	if key == "feature/exports.go:Outputs" && (strings.Contains(nodePublicationText(fn.Body), ".ObjectIDs") || strings.Contains(strings.ReplaceAll(nodePublicationText(fn.Body), "commandschema.Path", ""), ".Path")) {
		bad = append(bad, "generic export inferred domain data")
	}
	if key == "page_visits.go:applyVisit" && !visitPlacementInPublication(fn.Body) {
		bad = append(bad, "reading position outside accepted visit")
	}
	if key == "navigation.go:pushVisit" && !strings.Contains(nodePublicationText(fn.Body), "return navigator.PushReading(n, v, freezeVisit, shareWindow)") {
		bad = append(bad, "visit escapes snapshot and window sharing")
	}
	if key == "navigation.go:shareWindow" && !strings.Contains(nodePublicationText(fn.Body), "return navigator.ShareWindow(n, v, v.Page.timeline.Series(), history.ParkedCommits, releaseSupersededWindows)") {
		bad = append(bad, "visit escapes release rules")
	}
	if key == "navigation.go:sameVisit" || key == "navigation.go:sameVisitTarget" {
		bad = append(bad, "retired visit equality bypass")
	}
	seen := map[string]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if key == "command_sequence_context.go:sequenceLeafOwner" {
				switch name := nodePublicationText(x); name {
				case "def.target", "a.catalogSessionMatches":
					seen[name] = true
				}
			}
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
			if x.Sel.Name == "primaryJob" && (name == "cli_ui_find.go" || name == "cli_history_search.go" || key == "history_search.go:historySearchState" || name == "history/search_bar.go" || strings.HasPrefix(name, "cli/find_")) {
				bad = append(bad, "reads raw history job instead of filter state")
			}
			if x.Sel.Name == "scan" && name != "history_locate.go" && name != "history_scan.go" && key != "history_background.go:stopHistoryWorkers" {
				bad = append(bad, "reads or changes the history scan outside its owner")
			}
			switch key {
			case "object_git.go:planObjectGit", "cli/object_git.go:PlanGit", "history_location_execution.go:applyHistoryLocation", "history/location_request.go:PrepareLocation":
				if slices.Contains([]string{"included", "hidden", "referenceMode", "Included", "Hidden", "ReferenceMode", "Includes", "Excludes"}, x.Sel.Name) {
					bad = append(bad, "inherits uncommitted reference inputs")
				}
			case "cli/object_reading.go:ListedAddress":
				switch x.Sel.Name {
				case "currentPath", "preview", "sourcePath", "sourceRev", "selected", "displayedReading", "CurrentPath", "Preview", "SourcePath", "SourceRevision", "Selected", "DisplayedReading":
					bad = append(bad, "file identity depends on the active reader or selection")
				}
			case "object_ui.go:objectUI", "object_ui.go:readObjectPage", "object_ui.go:objectFiles", "cli/object_page.go:DescribePage", "cli/object_files.go:Items", "cli_ui_state.go:cliUIState", "cli_ui_state.go:cliViewReading", "filetree_projection.go:projectFileTree", "files/projection.go:Project":
				if callName(x.X) == "p" && (x.Sel.Name == "currentPath" || x.Sel.Name == "CurrentPath") {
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
					savedVisit := key == "navigator/reading_stop.go:withReading" && nodePublicationText(x) == "v.Commit.OID, v.ReadingTarget, v.Parent = reading.Commit, reading.Target, reading.Parent"
					if !codec && !side && !path && !load && !navigation && !savedVisit && name != "reading_model.go" {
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
			if key == "command_form_reading.go:historyForms" && call == "palette.When" && len(x.Args) == 1 {
				seen[nodePublicationText(x.Args[0])] = true
			}
			tracker := key == "history/move.go:Pending" && nodePublicationText(x) == "v.WithTarget(d.ID)"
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

// The visit route may use the same installation primitive as a line
// request, but only in the accepted publication and for the verified stop.
func visitPlacementInPublication(body *ast.BlockStmt) bool {
	var admitted *ast.BlockStmt
	installs := 0
	for n := range ast.Preorder(body) {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			continue
		}
		switch callName(c.Fun) {
		case "p.installReadingPosition":
			installs++
		case "a.publishReadLifecycle":
			if len(c.Args) == 5 && literal(c.Args[1]) == "navigation.applied" {
				if fn, ok := c.Args[4].(*ast.FuncLit); ok {
					admitted = fn.Body
				}
			}
		}
	}
	if installs != 1 || admitted == nil {
		return false
	}
	for _, stmt := range admitted.List {
		same, ok := stmt.(*ast.IfStmt)
		if !ok || nodePublicationText(same.Cond) != "plan.Same" {
			continue
		}
		for _, inner := range same.Body.List {
			checked, ok := inner.(*ast.IfStmt)
			if ok && checked.Init != nil && nodePublicationText(checked.Init) == "docs, ok := visitDocuments(p, v.Saved)" && nodePublicationText(checked.Cond) == "ok" &&
				len(checked.Body.List) == 1 && nodePublicationText(checked.Body.List[0]) == "p.installReadingPosition(docs.Revisit(p.fileBody, p.bodyViewport, p.bodySurface()))" {
				return true
			}
		}
	}
	return false
}

func TestVisitPlacementRejectsBypasses(t *testing.T) {
	const install = "p.installReadingPosition(docs.Revisit(p.fileBody, p.bodyViewport, p.bodySurface()))"
	const checked = "if plan.Same {if docs,ok:=visitDocuments(p,v.Saved);ok{" + install + "}}"
	const valid = `a.publishReadLifecycle(e,"navigation.applied",before,after,func(){` + checked + "})"
	for i, sample := range []string{valid, checked, valid + ";" + install, strings.Replace(valid, "navigation.applied", "page.created", 1), strings.Replace(valid, "v.Saved", "foreign", 1), strings.Replace(valid, install, "go "+install, 1), strings.Replace(valid, "p.bodyViewport", "foreign", 1), strings.Replace(valid, "p.bodySurface()", "other", 1)} {
		block, err := parser.ParseFile(token.NewFileSet(), "visit.go", "package app\nfunc applyVisit(){"+sample+"}", 0)
		if err != nil {
			t.Fatal(err)
		}
		if visitPlacementInPublication(block.Decls[0].(*ast.FuncDecl).Body) != (i == 0) {
			t.Fatal(sample)
		}
	}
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
	lists, err := filepath.Glob(filepath.Join(root, "internal", "feature", "*", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	lists = append(lists, filepath.Join(root, "internal", "feature", "exports.go"), filepath.Join(root, "internal", "commandschema", "outputs.go"), filepath.Join(root, "internal", "commandschema", "validate.go"), filepath.Join(root, "internal", "feature", "page_result.go"), filepath.Join(root, "internal", "readtarget", "target.go"), filepath.Join(root, "internal", "filereading", "model.go"), filepath.Join(root, "internal", "filereading", "position.go"))
	for _, path := range append(append(files, terms...), lists...) {
		name := filepath.Base(path)
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if dir := filepath.Base(filepath.Dir(path)); dir != "app" {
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
		{"logs_host.go", `func consumeLogs(){CheckInput();Check();Install();Resolve();ExecuteUICommand()}`},
		{"operations_host.go", `func consumeOperations(){CheckSource();Check();Install();Resolve();ExecuteUICommand()}`},
		{"message_host.go", `func consumeMessageReport(){ExecuteUICommand()}`},
		{"discussion/destination.go", `func AtReading(){View();ThreadID();WithView()}`},
		{"collaboration_index.go", `func installReadingComment(){installDiscussionState(other)}`},
		{"history/window_install.go", `func ReceiveRows(){VisibleRow();WithRow();InitialCommit();Adding()}`},
		{"catalog_closing_snapshot.go", `func persistCatalogClosingSnapshot(){checkpoint();persistPrefs();Save();confirmWorkspaceSave()}`},
		{"history_projection.go", `func registerHistoryItem(){findCommand();recordMenuItem();menuPage();Needs()}`},
		{"body/menu.go", `func Addressed(){return args}`},
		{"body/surface.go", `func Observe(){HasPatch();Roots();Compared();Page();DiffTokenAt();EffectiveContext()}`},
		{"page_header_host.go", `func headerSnapshot(){tabFileTarget();TabIdentity();activeCLIMarks();Key()}`},
		{"text_controls.go", `func textPage(){FieldOwner();Input();Instance();All()}`},
		{"catalog/source_owners.go", `func samePages(){PageAt();PageCount()}`},
		{"result_projection.go", `func resultProjection(){Identity();Marked();commandIdentity()}`},
		{"pages/results.go", `func Observe(){summarize()}`},
		{"detail_host.go", `func consumeDetailReport(){detailFrameValid();ReportTarget();AcceptReport();ResizeControl();ExecuteUICommand()}`},
		{"file_selection_execution.go", `func commitFileSelection(){KeepExpansion();CheckSelection();installFileContent();installFilesState()}`},
		{"files/state.go", `func WithSelectedFolders(){WithDirectory();displayed()}`},
		{"connections_pages.go", `func findSSHPage(){OpenedPage();historyOwnerGuard()}`},
		{"search_read_result.go", `func searchText(){StartQuery();beginSearchRead();trackQuery()}`},
		{"collaboration_host.go", `func collaborationModel(){Panel();Render();NeedsLocations();NeedsIndex();SelectAnchor()}`},
		{"discussion/navigation.go", `func Visit(){CheckOpen()}`},
		{"avatars_host.go", `func requestAvatars(){Request();Visible();captureReading();Next();taskRepo()}`},
		{"page_visits.go", `func visitAlreadyObserved(){Observed();SameStorage();persistentTarget()}`},
		{"history/pose.go", `func AcceptFrame(){ReadingIdentity();Accept();Count()}`},
		{"history/move.go", `func Pending(){WithStep();other.WithTarget(d.ID)}`},
		{"history_scan.go", `func revealFindHit(){WithFindHit();revealHistoryRow()}`},
		{"history_read_result.go", `func prepareHistoryRead(){TakeSearch();StopLocation();PrepareWindow();newPageRead();ReadFilters()}`},
		{"history_search.go", `func stepHistory(){Navigate();applyHistorySelection()}`},
		{"history_location.go", `func resolveSearchLocation(){commandOwnerPage();SearchLocation();resolveHistoryLocation()}`},
		{"identity_search.go", `func prepareIdentitySearch(){IdentityTab();ForIdentity();WithDraft();requestSearchRecord()}`},
		{"command_form_fields.go", `func ranked(){offer()}`},
		{"command_form_fields.go", `func offer(){register()}`},
		{"command_forms.go", `func share(){r[id]=policy}`},
		{"palette/reader_access.go", `func ResolveReader(){DefinitionReader();ReadingValue();Draft();HasDraft()}`},
		{"command_component_reading.go", `func installCommandComponentReading(){commandBodyBinding();PlacedReading();WithReading()}`},
		{"collaboration_index.go", `func openCollaborationLocation(){Locate();ThreadView();CommitPage();OpenView();installDiscussionState()}`},
		{"blame/content.go", `func TakeFixed(){Location()}`},
		{"activity_pages.go", `func Tasks(){OnPage();ShowEnrichment();Enrichment()}`},
		{"task_cancel_commands.go", `func namedTask(){Named();Match()}`},
		{"session.go", `func nextOpen(){Next();selectRepository();AfterOpen();finishWorkspaceStartup()}`},
		{"undo.go", `func pushUndo(){Push();Busy()}`},
		{"undo_commands.go", `func applyUndoReplay(){undoReplayGuard();applyInverse()}`},
		{"cli_ui_find.go", `func cliUIFind(){cliFindGuard();cliListSearchInputPending();ExecuteUICommand();PlanFind();FindFailure();cliUIPage()}`},
		{"cli/interaction.go", `func RecordShow(){return nil}`},
		{"cli_marks.go", `func submitCLIMark(){ExecuteUICommand();Result()}`},
		{"cli/view.go", `func ContextPage(){Count();ID()}`},
		{"automation_context.go", `func readAutomationContext(){CheckContext();ProjectContext()}`},
		{"ui_command_execution.go", `func executeUICommand(){ AppliedAction();CompleteAction() }`},
		{"catalog_activation_commands.go", `func coordinateCatalogActivation(){ panelNavigationReady();finishCatalogActivation() }`},
		{"fixed_file_commands.go", `func coordinateFixedFileRestore(){ PublishedPage();primaryPageReady();publishFixedFileNavigation() }`},
		{"catalog/reload.go", `func Observe(){ Watching();In() }`},
		{"catalog/reload.go", `func ReadingDelivered(){ PublishedPage() }`},
		{"navigator/delivery.go", `func Project(){ RebuildOnly();Traits();FixedRevision();BodyFact.In(f.After) }`},
		{"catalog/reload.go", `func Settle(){WaitingForTasks()}`},
		{"catalog/closure.go", `func ClosingEffects(){Closed();Activated()}`},
		{"catalog_reload_commands.go", `func settleCatalogReloads(){WaitingForTasks();Settle()}`},
		{"task_cancel_commands.go", `func commandJobFor(){FindSlot();Match()}`},
		{"task_cancel_commands.go", `func scanCommandJobs(){Add()}`},
		{"auxiliary_commands.go", `func panelStep(){return nil}`},
		{"auxiliary_commands.go", `func resolvePanelClose(){CloseConsole();Close();Prepare()}`},
		{"detail/delivery.go", `func ContentUpdate(){return nil}`},
		{"discussion/rows.go", `func Position(){FindRows();Row()}`},
		{"discussion_commands.go", `func todoPosition(){todoListValue()}`},
		{"history/publication.go", `func FilterChange(){ChangedFilter()}`},
		{"history/window_install.go", `func WithReading(){Follow()}`},
		{"history/scan_delivery.go", `func JumpRow(){Lookup()}`},
		{"body/events.go", `func Passive(){return true}`},
		{"body/events.go", `func SplitValue(){return "50"}`},
		{"app.go", `func openConfigured(){Discover();publishReadLifecycle()}`},
		{"discussion/display.go", `func WorkingLine(){Patch()}`},
		{"pages/pending_detail.go", `func ReceivedDetail(){Clear();KeepReading()}`},
		{"detail_read_result.go", `func installSnapshotDetailResult(){detailReadCurrent();detailResultMatches();Snapshot();installDetailResult()}`},
		{"detail/prepare.go", `func PrepareList(){MissingParent()}`},
		{"reading_transition.go", `func BeginTransition(){ModeChange();publishReadModel();readCommandDetail();readFileSide()}`},
		{"fixed_file_commands.go", `func reuseFixedFile(){recentPageMatch();ReuseFile();beginCachedFixedFileRestore();publishFixedFileNavigation()}`},
		{"external/refresh.go", `func Refresh(){Working()}`},
		{"markdown_host.go", `func consumeMarkdownReport(){markdownOwner();Scrolled();MarkdownAction();invokeCommand();CopyCompleted()}`},
		{"body/selection_request.go", `func LatestSelection(){Requested()}`},
		{"file_content.go", `func installFileContent(){PlanInstallation();WithContent();InitialSide();SourceLine();CanRevealComment();installMarkdownRead()}`},
		{"body/installation.go", `func SourceLine(){HasSource();Reading()}`},
		{"filebody_host.go", `func consumeFileBodyReport(){Owns();fileBodyFrameValid();acceptsBodyPose();FoldsChanged();FoldEdit();RecognizedField();Edit();ExecuteUICommand();invokeCommand()}`},
		{"body/events.go", `func CommentReading(){PlanReader();Reading()}`},
		{"discussion/line_reviews.go", `func ReviewLines(){LineAnchors();Displayed();AnchorEditor();Fresh();ParseAnchor();Retain();Strings()}`},
		{"body/text_frame.go", `func InstalledDocument(){HasSource();HasPatch();Document()}`},
		{"filebody_surface_projection.go", `func registerBodyItem(){findCommand();EncodeArgs();Key()}`},
		{"body/surface.go", `func Surface(){Views();fileMenu();editorMenu();diffMenu();largeFile();previewControls();moduleInfo()}`},
		{"reader_commands.go", `func readerMount(){CheckSide();commandOwnerPage();ReaderSource();CheckPage();readerSideVisible();PageIdentity();Text();CheckSource();DefinitionReader();OutputReader();TextIdentity()}`},
		{"reader_state.go", `func observedReaderState(){Observed()}`},
		{"body_pages.go", `func PublishBody(){Presentations();publishReadModel();ChangesPreview();captureBodyComponentPose();installPreview();rememberDetail();configurePageDiff()}`},
		{"body_pages.go", `func CaptureBody(){availability();captureBodyComponentPose()}`},
		{"body/diff_view.go", `func DiffTokenAt(){Key();DiffAt()}`},
		{"body/diff_view.go", `func DiffSources(){FixedRevision();HasPrefix()}`},
		{"body/pose.go", `func AcceptsPose(){HasSource();HasPatch();textLength();ValidCoordinate()}`},
		{"body/pose.go", `func WithPose(){At()}`},
		{"filebody_reading.go", `func acceptsBodyPose(){Current();Owns();Model()}`},
		{"navigator/recent_pages.go", `func ReaderIndex(){Valid();PreferReader();Identity();Location()}`},
		{"history/series_list.go", `func SharedPrefix(){Loaded();Key();Len()}`},
		{"history/series_list.go", `func CollectItems(){Item();Key();Len();ID()}`},
		{"history_search.go", `func historySearchState(){historyFilter();historyLocate();SearchSummary();Paused();_=p.primaryJob}`},
		{"history/find.go", `func Update(){WithFind()}`},
		{"history/find.go", `func ApplyFind(){ChangesInput();WithFind();WithConditionFocus()}`},
		{"history/enrichment.go", `func Deliver(){Failed(); AddRows()}`},
		{"history/window_dispatch.go", `func Expanded(){Request()}`},
		{"history_read_result.go", `func sourceCurrent(){SameRepository();AcceptsSource()}`},
		{"history/visit_window.go", `func VisitWindow(){ WithFolds();RebuildVisit()}`},
		{"page_visits.go", `func restoreHistoryWindow(){stopPrimaryRead();CancelDetails();stopDetailRead();stopStatsRead();stopFileRead();VisitWindow()}`},
		{"sidebar/opening.go", `func Matches(){FromMenu();valid()}`},
		{"sidebar/menu.go", `func Item(){Register()}`},
		{"navigation_menus.go", `func menuRequiresPage(){findCommand()}`},
		{"undo/candidate.go", `func PendingMove(){Record();operation.Token()}`},
		{"favorites/persistence.go", `func Stage(){order(0)}`},
		{"source_navigation.go", `func installSessionState(){finishStartupPaths(); Installation(); Merged(); Append();installRepositoryOrder()}`},
		{"sidebar/frame.go", `func controls(){AllCollapsed(); Position(); Version(); Serial(); Index(); ModeID()}`},
		{"sidebar/request.go", `func Plan(){Snapshot();WithCollapsed();WithFilterCollapsed();Containers();Prepare()}`},
		{"sidebar_host.go", `func Expand(){ExpansionFor();ResolveExpansion();forwardIntent();resolveSidebarInteraction()}`},
		{"sidebar/destination.go", `func Destination(){RepositoryMatches();Project();Token();Validate();HistoryLocation();HasHistory();Exact()}`},
		{"sidebar_location.go", `func applyPageSidebarCursor(){Matches();liveOpenPageGuard();List();Commit();installSidebarSelection()}`},
		{"sidebar/projection.go", `func Project(){rowKey(); build(); Collapsed(); FilterCollapsed()}`},
		{"sidebar/projection.go", `func rowKey(){ Scope();Visible();Capability();Key()}`},
		{"files/projection.go", `func Project(){View(); Reframe(); HasChanges(); Numbered()}`},
		{"navigation.go", `func pushVisit(){return navigator.PushReading(n,v,other,shareWindow)}`},
		{"navigation.go", `func shareWindow(){return navigator.ShareWindow(n,v,v.Page.timeline.Series(),limit,ignore)}`},
		{"navigator/reading_stop.go", `func withReading(){v.ReadingTarget=other}`},
		{"navigator/reading_stop.go", `func withReading(){v.Commit.OID,v.ReadingTarget,v.Parent=reading.Commit,reading.Target,other.Parent}`},
		{"navigator/reading_stop.go", `func Captured(){v.SinglePath=path}`},
		{"history/search_bar.go", `func SearchBar(){ _=p.primaryJob }`},
		{"history/search_bar.go", `func SearchSummary(){_ = p.filterRunning}`},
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
		{"command_sequence_context.go", `func captureSequenceContext(){Capture();navigationEffectPage();historyOwnerGuard()}`},
		{"feature/exports.go", `func Outputs(){writeOutputs()}`},
		{"feature/exports.go", `func Outputs(){PublishedPage();Content();put(); use(after.ObjectIDs[0])}`},
		{"command_sequence_execution.go", `func Result(){Running();executionResult()}`},
		{"sequence/advance.go", `func resume(){Result();Committed();hasEffects();Stop()}`},
		{"command_sequence_context.go", `func checkStepSources(){Sources()}`},
		{"commandschema/validate.go", `func validateSteps(){Output();Sources()}`},
		{"sequence/arguments.go", `func Arguments(){ BindInputs();JSON();v:=result.Outputs[key]; use(v) }`},
		{"feature/page_result.go", `func PublishedPage(){useDestinationOnly()}`},
		{"command_sequence_context.go", `func sequenceLeafOwner(){Resolve();_ = a.catalogSessionMatches;Contains();Present()}`},
		{"command_sequence_execution.go", `func executeSequenceLeaf(){sequenceLeafOwner();dispatchSequenceStep()}`},
		{"command_sequence_execution.go", `func Await(){Execution();Running();Schedule()}`},
		{"sequence/driver.go", `func Capture(){markStepEffect();Committed()}`},
		{"sequence/advance.go", `func advance(){Arguments();Inputs();Invoke();Stop()}`},
		{"sequence/finish.go", `func Stop(){finishFrame();finish()}`},
		{"sequence/target.go", `func Resolve(){Selectors();UsesPage();TracksAddress();PageMatches();Current()}`},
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
		{"panel_coordination.go", `func observeActivityArrival(){navigationEffectPage();foregroundPage()}`},
		{"panel_coordination.go", `func current(){foregroundPage()}`},
		{"panel_coordination.go", `func current(){navigationFocus()}`},
		{"panel_coordination.go", `func awaitActivityArrival(){HasActivity();readingJob();readingCompletion();localTask();WaitForReader();awaitActivityArrival()}`},
		{"panel_coordination.go", `func finishActivityArrival(){foregroundPage();panelNavigationReady();DismissActivity();observedWindows();coordinatePanelClose()}`},
		{"toolbar_use.go", `func coordinateToolbarUse(){Learn();persistPrefs();CommitGuard()}`},
		{"settings_host.go", `func consumeSettingsReport(){Check();Fits();Order();UsesReport();ReportState();ReportVersion();bindReport();ExecuteUICommand()}`},
		{"command_targets.go", `func operationTargets(){subjectVersion();commandOwnerPage();bindReport();Find()}`},
		{"palette/book.go", `func Operands(){visit()}`},
		{"clipboard/suggestions.go", `func Suggestions(){Describe();Page();suggestions()}`},
		{"command_projection.go", `func commandExecutionContext(){observeState();commandTargets();operationTargets();scope();Choices();ForCommand();ExecutionContext();PanelToken()}`},
		{"command_projection.go", `func commandExecutionContext(){observeState();commandTargets();operationTargets();scope();RevisionReaders();Choices();ExecutionContext();PanelToken()}`},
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
		{"clipboard_commands.go", `func clipboardChoices(){copyHeaderValues();PageFilters()}`},
		{"history/condition_text.go", `func ConditionText(){Terms();Find();Format()}`},
		{"command_form_candidates.go", `func commandSuggestions(){Candidates();page.files.Files()}`},
		{"command_form_workspace.go", `func pageForms(){ranked()}`},
		{"command_form_workspace.go", `func navigationForms(){RecentLabel()}`},
		{"command_form_reading.go", `func historyForms(){SuggestScope();palette.When(history.SearchField);palette.When(history.FindField);ByMode()}`},
		{"command_form_reading.go", `func historyForms(){SuggestScope();SuggestFolds();palette.When(history.SearchField);ByMode()}`},
		{"command_form_fields.go", `func panelCommandArguments(){p.Arguments()}`},

		{"command_metadata.go", `func commandDefinitionInfo(){d.contract.info();d.handler.query()}`},
		{"command_forms.go", `func lookupCommandSchema(){commandDefinitionInfo();Schema()}`},
		{"command_library.go", `func formDefinition(){findCommand();commandDefinitionInfo()}`},
		{"keyboard/user_shortcuts.go", `func UserShortcuts(){SortFunc()}`},
		{"ui_summary_repository.go", `func navState(){n.Can(-1);n.At(1)}`},
		{"navigator/observation.go", `func Describe(){n.Index();n.Len();n.At(0);n.Stop();ID()}`},
		{"cli_ui_find.go", `func cliUIFindResult(){Accepts();Result();cliSearchResponse()}`},
		{"cli_ui_state.go", `func cliViewToken(){displayedReading();ComparisonRows();ReadingRowsToken();Token()}`},
		{"ui_summary_app.go", `func summarizeJobs(){JobStates();taskCancelRequest();lifecycleOf()}`},
		{"ui_state.go", `func observeState(){Fill();Collect();Display()}`},
		{"cli/workspace.go", `func Collect(){PageCount();Repository();Page();Result()}`},
		{"object_ui.go", `func readObjectPage(){cliAccess(); cliUIState(); displayedReading(); displayedHistory(); objectHistoryList(); objectFiles(); DescribePage();_=p.currentPath}`},
		{"object_ui.go", `func objectFiles(){displayedFiles();ListedAddress();FixedAddress();Options();Count();_=p.files.InOrder;_=list.Highlighted}`},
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
		{"object_git.go", `func planObjectGit(){main.timeline.AppliedRange(false).detached();_ = main.included}`},
		{"files/observe.go", `func Adjacent(){_ = p.State.Files()}`},
		{"files/view.go", `func Rows(){_ = p.State.Tree()}`},
		{"cli/object_reading.go", `func ListedAddress(){detailread.FileSource();_ = p.preview}`},
		{"cli_ui_state.go", `func cliUIState(){p.historyFilter(); p.sourceRefreshing(); p.restoreUnfinished(); a.displayedFiles(s,p);_ = p.currentPath}`},
		{"cli_ui_state.go", `func cliUIState(){p.historyFilter(); p.sourceRefreshing(); a.displayedFiles(s,p)}`},
		{"cli_ui_find.go", `func cliUIFindView(){a.cliFindGuard();p.findInHistoryList();r.position(id);_ = p.scan.failure}`},
		{"cli_ui_find.go", `func cliUIFind(){a.cliFindGuard();a.cliListSearchInputPending();a.ExecuteUICommand();a.cliViewToken(s,p)}`},
		{"history/search_bar.go", `func historySearchBar(){p.historyFilter(); _ = p.filterRunning}`},
		{"cli_ui_find.go", `func cliUIFindAvailability(){p.historyFilter(); _ = p.primaryJob.Busy}`},
		{"cli_history_search.go", `func cliHistoryCommand(){p.historyFilter(); _ = p.primaryJob.Busy}`},
		{"cli_find_guard.go", `func token(){_ = p.detailJob.Busy}`},
		{"cli_local.go", `func prepareLocalRequest(){a.cliAccess();a.cliViewToken(s,p);a.cliUIFindView()}`},
		{"history/search_bar.go", `func historySearchBar(){p.historyFilter(); _ = f.page.scan.stopped}`},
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
		{"reading_reuse.go", `func readingCompletion(){ready()}`},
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
		{"navigation.go", `func visitDocuments(){p.ID();p.CommitID();readVerifiedDocumentsFields(saved.Reading)}`},
		{"navigation.go", `func departingViewport(){AtViewport();writeVerifiedDocumentsFields()}`},
		{"navigation_receipts.go", `func projectTrail(){FirstDestination();Contains();pushVisit();navigationSnapshot()}`},
		{"navigator/visits.go", `func CaptureTrail(){At();Index();Stop();live()}`},
		{"navigator/reading_stop.go", `func Leaving(){IndexAt();At();Push()}`},
		{"body/pose.go", `func caret(){textLength()}`},
		{"body/pose.go", `func pending(){return true}`},
		{"body/delivery.go", `func Acknowledge(){Detached()}`},
		{"body/delivery.go", `func ReadingDelivery(){return}`},
		{"body/reader_target.go", `func PageDelivery(){return}`},
		{"body_checkpoint.go", `func captureBodyReading(){fileBodyReadingValue();Capture()}`},
		{"body/pose.go", `func Revisit(){Reading();placed()}`},
		{"body/pose.go", `func documentPositions(){HasSource();HasPatch()}`},
		{"body/pose.go", `func placed(){samePlacement();Placed()}`},
		{"detail_requests.go", `func readCommandDetail(){prepareDetailRead();capturePage();beginDetailRead()}`},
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

func TestRestoredBodyAndViewportHaveOneOwner(t *testing.T) {
	const pair = "p.fileBody, p.bodyViewport = p.fileBody.RestoredReading(v.bodyFields(), target, now, view, p.bodyViewport)"
	for i, sample := range []string{pair, strings.Replace(pair, "p.bodyViewport =", "q.bodyViewport =", 1), strings.Replace(pair, ", p.bodyViewport)", ", q.bodyViewport)", 1), strings.Replace(pair, "p.fileBody.RestoredReading", "q.fileBody.RestoredReading", 1), strings.Replace(pair, ", p.bodyViewport =", " =", 1)} {
		f, err := parser.ParseFile(token.NewFileSet(), "body_checkpoint.go", "package app;func restoreReadingPreview(){"+sample+"}", 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		pagePartSource(&r, "internal/app/body_checkpoint.go", f)
		if (len(r.Violations) == 0) != (i == 0) {
			t.Fatal(sample, r.Violations)
		}
	}
}
