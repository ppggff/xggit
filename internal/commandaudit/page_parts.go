package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// pageParts are the fields in which a page keeps the state of a feature. Such a
// field changes only by keeping what one of the listed calls made of it, and
// checkFeatureControllers judges who may make them. The commands of a feature
// change it through featureOnly, which nothing here calls.
var pageParts = map[string]map[string][]string{
	".queries": {
		"query_failure.go:beginQuery":  {"p.queries.Start"},
		"query_failure.go:settleQuery": {"p.queries.Settled"},
	},
	".notes": {
		"app.go:newPage": {"discussion.Todo"},
		"collaboration_commands.go:applyCollaboration":            {"applied.State"},
		"collaboration_index.go:openCollaborationLocation":        {"q.notes.WithLine", "q.notes.WithComment"},
		"working_comment_locations.go:openWorkingCommentLocation": {"q.notes.WithComment"},
		"file_content.go:installFileContent":                      {"p.notes.WithLine", "p.notes.WithComment"},
		"page_collaboration_state.go:installCollaborationView":    {"p.notes.WithView"},
		"page_collaboration_state.go:finishEditor":                {"p.notes.Finished"},
		"page_collaboration_state.go:installTodoTarget":           {"p.notes.OpenedTodo"},
		"page_collaboration_state.go:restoreCollaborationView":    {"p.notes.Restored"},
	},
	".timeline": {
		"navigator_recent_typed.go:reviveRevision": {"history.State{}.WithQuery"},

		"app.go:newPage":                                       {"history.State{}.WithDraft(historyread.NewDraft()).WithRow", "h.timeline.WithFolds(map[string]bool{}).WithCanFold", "h.timeline.WithIncluded(map[string]bool{}).WithHidden", "p.timeline.WithReferenceMode"},
		"comparison_pages.go:ShowCommit":                       {"p.timeline.Selecting"},
		"comparison_pages.go:ShowCompared":                     {"p.timeline.Selecting"},
		"detail_requests.go:rememberDetail":                    {"snapshot.timeline.Adding", "history.State{}.WithFollow(p.timeline.Follow()).WithQuery"},
		"file_reading_options.go:applyFileReadingOptions":      {"p.timeline.WithFollow"},
		"fixed_file_commands.go:applyFixedFileNavigation":      {"p.timeline.Accept(prepared.Commits, prepared.Layout).WithMore(prepared.More).WithCanFold", "p.timeline.Adding", "p.timeline.WithQuery", "p.timeline.WithRow"},
		"graph_viewport.go:revealGraphLane":                    {"p.timeline.WithGraphX"},
		"history_graph_commands.go:applyHistoryFold":           {"next"},
		"history_graph_commands.go:remapHistoryGraphCursor":    {"p.timeline.Remapped"},
		"history_host.go:consumeHistoryReport":                 {"frame.page.timeline.WithConditionFocus"},
		"history_host.go:installHistoryComponentReading":       {"p.timeline.WithConditionX(reading.ConditionX).WithConditionY", "p.timeline.WithGraphX", "p.timeline.WithPosition"},
		"history_location_execution.go:applyHistoryLocation":   {"v.source.timeline.WithDraft"},
		"history_location_execution.go:publishHistoryLocation": {"destination.timeline.WithCanFold", "destination.timeline.WithFolds", "destination.timeline.WithMore", "destination.timeline.WithRowsOf", "destination.timeline.WithStart", "detached.timeline.Accept", "detached.timeline.WithFolds", "detached.timeline.WithoutSelection"},
		"history_read_result.go:installHistoryRange":           {"p.timeline.Installed"},
		"history_read_result.go:installHistoryReading":         {"p.timeline.Selecting"},
		"history_read_result.go:installHistoryResult":          {"p.timeline.Adding", "p.timeline.Clearing", "p.timeline.Published", "p.timeline.Selecting", "p.timeline.WithGraphX", "p.timeline.WithRow", "p.timeline.WithRow(-1).WithHiddenCursor", "p.timeline.WithStart"},
		"history_reading.go:captureHistoryComponentPose":       {"p.timeline.WithConditionX(native.Reading.ConditionX).WithConditionY", "p.timeline.WithGraphX", "p.timeline.WithPosition"},
		"history_reading.go:restoreHistoryPosition":            {"p.timeline.WithPosition"},
		"history_requests.go:applyHistoryInputs":               {"p.timeline.EditedInputs"},
		"history_scan.go:readFindTarget":                       {"jump.Applied", "p.timeline.WithHiddenCursor", "p.timeline.WithRow"},
		"history_scan.go:revealFindHit":                        {"p.timeline.WithFind"},
		"history_search.go:selectedHistoryTab":                 {"q.timeline.WithQuery"},
		"history_selection_execution.go:applyHistorySelection": {"p.timeline.WithChoice"},
		"identity_search.go:prepareIdentitySearch":             {"p.timeline.ForIdentity"},
		"identity_search.go:showIdentitySearch":                {"p.timeline.WithDraft"},
		"list_find.go:historyFindPlan":                         {"p.timeline.WithConditionFocus", "p.timeline.WithFind", "p.timeline.WithTermSelection"},
		"locate.go:revealCommit":                               {"next"},
		"navigator_recent_history.go:readRecentHistoryPage":    {"p.timeline.Accept(commits, layout).WithMore(more).WithCanFold", "p.timeline.WithDraft(p.timeline.Draft().Show(q)).WithFollow", "p.timeline.WithQuery"},
		"navigator_recent_typed.go:rebuildRecentTypedPage":     {"p.timeline.Adding", "p.timeline.WithAppliedFilter", "p.timeline.WithRow"},
		"navigator_recent_typed.go:reopenSearch":               {"p.timeline.WithDraft"},
		"page_visits.go:applyVisit":                            {"history.State{}.WithFolds", "p.timeline.Adding", "p.timeline.Clearing", "p.timeline.WithCanFold(window.timeline.CanFold()).WithFolds", "p.timeline.WithHiddenCursor", "p.timeline.WithRow", "p.timeline.WithRowsOf(window.timeline).WithQuery", "p.timeline.WithStart(window.timeline.Start()).WithMore"},
		"page_visits.go:restoreHistoryWindow":                  {"p.timeline.Rebuilt", "p.timeline.WithCanFold", "p.timeline.WithMore", "p.timeline.WithQuery", "p.timeline.WithSeries", "p.timeline.WithStart"},
		"pages.go:codeSearch":                                  {"p.timeline.WithDraft"},
		"pages.go:filePage":                                    {"p.timeline.WithQuery"},
		"display_panels.go:panelPlan":                          {"p.timeline.WithConditionFocus", "p.timeline.WithConditionsHidden", "p.timeline.WithFiltersOpen"},
		"search_input.go:searchInputPlan":                      {"change.Next"},
		"reference_scope_commands.go:applyReferenceScope":      {"p.timeline.WithScope"},
		"related_references.go:openRelatedReferences":          {"p.timeline.WithIncluded", "p.timeline.WithReferenceMode"},
		"history_checkpoint.go:installAppliedHistory":          {"p.timeline.Restored"},
		"history_checkpoint.go:installLegacyFilterDraft":       {"p.timeline.WithLegacyDraft"},
		"history_checkpoint.go:restoreHistoryReading":          {"p.timeline.RestoreViewport"},
		"search_pages.go:selectedSearchTab":                    {"q.timeline.WithDraft"},
		"search_records.go:prepareRecordedSearch":              {"p.timeline.WithDraft(p.timeline.Draft().Show(p.timeline.Query())).WithFollow", "p.timeline.WithQuery"},
		"history_checkpoint.go:installMainTraversal":           {"p.timeline.RestoreTraversal", "s.current().timeline.RestoreReferences"},
		"tag_pages.go:showTag":                                 {"p.timeline.WithDraft"},
		"task_cancel_commands.go:cancelPageRead":               {"p.timeline.AfterDetailCancellation"},
		"history_inverse.go:installUndoHistoryState":           {"r.rule.Install"},
		"history_checkpoint.go:installHistoryInputs":           {"p.timeline.WithInputs"},
		"history_checkpoint.go:installHistoryPosition":         {"h.timeline.Positioned"},
	},
	".info": {
		"app.go:clearCommitDetailsState":                          {"p.info.WithNotice"},
		"artifact_pages.go:loadArtifact":                          {"p.info.WithNotice"},
		"body_pages.go:PublishBody":                               {"p.info.WithHidden"},
		"collaboration_commands.go:applyCollaboration":            {"p.info.WithHidden"},
		"collaboration_index.go:openCollaborationLocation":        {"q.info.WithParent"},
		"comparison_pages.go:ShowCompared":                        {"p.info.WithParent", "p.info.WithInfo"},
		"comparison_pages.go:showDetails":                         {"p.info.WithHidden"},
		"comparison_pages.go:ShowConfigured":                      {"p.info.WithPart(next.Part).WithParent"},
		"detail_component_reading.go:captureInfoComponentPose":    {"p.info.At"},
		"detail_component_reading.go:archiveDisplayedInfoPose":    {"display.info.At"},
		"detail_read_result.go:installDetailResult":               {"p.info.WithNotice", "p.info.WithCounts"},
		"detail_requests.go:rememberDetail":                       {"p.info.Shown"},
		"file_content.go:installFileContent":                      {"p.info.WithNotice"},
		"file_selection_execution.go:commitFileSelection":         {"p.info.WithHidden"},
		"history_location_execution.go:release":                   {"p.info.WithNotice"},
		"history_location_execution.go:publishHistoryLocation":    {"destination.info.WithFocused", "destination.info.WithHidden"},
		"history_selection_execution.go:applySelectedCommitState": {"p.info.WithParent"},
		"keyboard_pages.go:Show":                                  {"p.info.WithHidden(!layout.Details).WithFocused"},
		"navigator_recent_typed.go:reopenComparison":              {"p.info.WithNotice"},
		"page_display.go:installFileIdentity":                     {"p.info.WithNotice"},
		"page_restore_read.go:installRestoredPageRead":            {"p.info.WithParts"},
		"page_visits.go:applyVisit":                               {"p.info.WithParent"},
		"pages.go:stashPage":                                      {"p.info.WithParts"},
		"display_panels.go:panelPlan":                             {"p.info.WithHidden", "p.info.WithFocused", "p.info.WithInfo"},
		"reading_target.go:activateReadingTarget":                 {"dest.info.WithHidden"},
		"reading_transition.go:SetLayout":                         {"s"},
		"reading_transition.go:BeginTransition":                   {"p.info.WithHidden"},
		"detail_checkpoint.go:installDetailPage":                  {"p.info.Restored"},
		"page_checkpoint.go:applyRestoredPageInputs":              {"p.info.WithFocused"},
		"task_cancel_commands.go:applyTaskCancel":                 {"p.info.WithNotice"},
		"task_cancel_commands.go:cancelPageRead":                  {"p.info.WithNotice"},
		"detail_checkpoint.go:installInfoReading":                 {"p.info.Positioned"},
	},
	".messagePanel": {
		"auxiliary_commands.go:resolvePanelClose":     {"a.messagePanel.WithOpen", "a.messagePanel.WithSession"},
		"message_commands.go:messagePlan":             {"opening.NewPanel"},
		"message_host.go:captureMessageComponentPose": {"a.messagePanel.At"},
		"detail_checkpoint.go:installMessageWindow":   {"a.messagePanel.Restored"},
	},
	".fileBody": {
		"app.go:newPage":                                   {"body.New"},
		"body_pages.go:clearBodyDocument":                  {"p.fileBody.Cleared"},
		"artifact_pages.go:artifactPage":                   {"p.fileBody.WithArtifact"},
		"artifact_pages.go:prepareArtifactName":            {"p.fileBody.WithArtifact"},
		"body_pages.go:PublishBody":                        {"u.State"},
		"cli_ui_show.go:installCLIShow":                    {"p.fileBody.WithFull"},
		"collaboration_index.go:openCollaborationLocation": {"q.fileBody.WithFull"},
		"comparison_pages.go:ShowCompared":                 {"p.fileBody.WithContext"},
		"body_pages.go:copyDisplayedBody":                  {"p.fileBody.Shown"},
		"diff_options.go:configurePageDiff":                {"p.fileBody.WithPageContext"},
		"file_content.go:installFileContent":               {"p.fileBody.WithContent", "p.fileBody.WithReading"},
		"filebody_host.go:revealCommentLine":               {"p.fileBody.WithReading"},
		"filebody_reading.go:installBodyComponentPose":     {"p.fileBody.At", "p.fileBody.WithReading"},
		"filebody_result.go:installFileBodyResult":         {"p.fileBody.WithRaw(result.Artifact).WithModel"},
		"markdown_host.go:consumeMarkdownReport":           {"p.fileBody.Scrolled"},

		"reader_pages.go:InstallReader":                           {"p.fileBody.WithReading"},
		"page_reading_options.go:installEditorOverride":           {"p.fileBody.WithContext"},
		"body_pages.go:installReadingPosition":                    {"dest.fileBody.WithReading"},
		"body_checkpoint.go:installBodyPage":                      {"p.fileBody.Restored"},
		"body_checkpoint.go:restoreReadingPreview":                {"p.fileBody.RestoredReading"},
		"working_comment_locations.go:openWorkingCommentLocation": {"q.fileBody.WithFull"},
		"body_checkpoint.go:installBodyReading":                   {"p.fileBody.At"},
		"body_checkpoint.go:installImageScale":                    {"p.fileBody.WithZoom"},
	},
	".files": {
		"display_panels.go:panelPlan":                           {"p.files.WithHidden"},
		"keyboard_pages.go:Show":                                {"p.files.WithHidden"},
		"files_checkpoint.go:installFilesVisibility":            {"p.files.WithHidden"},
		"files_checkpoint.go:installFileInputs":                 {"p.files.WithInput"},
		"files_checkpoint.go:installFileTreeReading":            {"p.files.MovedTo"},
		"file_selection_execution.go:commitFileSelection":       {"p.listedFiles().WithDirectory"},
		"task_cancel_commands.go:cancelDirectoryRead":           {"list.Canceled"},
		"filetree_host.go:consumeFileTreeReport":                {"f.page.files.At"},
		"comparison_pages.go:ShowCompared":                      {"p.files.Viewed"},
		"comparison_pages.go:showDetails":                       {"p.files.Fresh"},
		"directory_derived_read.go:endDirectoryRead":            {"p.files.WithoutRead"},
		"directory_derived_read.go:installDirectoryDerivedRead": {"p.listedFiles().WithDirectory"},
		"directory_derived_read.go:maintainDirectoryReads":      {"p.files.WithRead"},
		"reading_load.go:installReadingList":                    {"p.listedFiles().WithFiles"},
		"filetree_reading.go:captureFilesComponentPose":         {"p.listedFiles"},
		"filetree_reading.go:leaveFilesMode":                    {"list"},
		"app.go:clearCommitDetailsState":                        {"p.files.WithoutRead().WithoutDirectory().Emptied"},
		"detail_read_result.go:prepareDetailRead":               {"p.files.Stopped"},
		"detail_read_result.go:beginDetailRead":                 {"p.files.Resumed", "p.files.WithStatisticsError"},
		"detail_read_result.go:installSnapshotDetailResult":     {"plan.page.files.MovedTo"},
		"detail_read_result.go:installDetailResult":             {"p.files.WithStatisticsError", "p.listedFiles().WithPartial(false).WithFiles", "list", "p.files.WithPartial", "p.files.MovedTo", "p.files.WithoutDirectory().Emptied", "p.files.WithoutDirectory().WithStatisticsError(result.StatisticsError).Reset", "list.WithOptions(list.Options().WithWhole(plan.Whole)).WithDirectory"},
		"page_list_reading.go:filesTop":                         {"p.files.MovedTo"},
		"files_host.go:InstallFileList":                         {"v"},
		"files_host.go:SetFolderRead":                           {"h.page.files.WithReading"},
		"content.go:setLoadedFileStats":                         {"p.files.WithCount"},
		"external_pages.go:readExternalPage":                    {"p.files.WithoutKept"},
		"page_restore_read.go:restoreDetailPage":                {"p.listedFiles().WithFiles"},
		"files_checkpoint.go:installPageFiles":                  {"p.files.RestoredForPage"},
		"body_checkpoint.go:restoreReadingPreview":              {"p.files.MovedTo"},
		"file_list.go:copyDisplayedFiles":                       {"p.shownFiles"},
		"detail_requests.go:setFileIdentity":                    {"p.files.Revealing"},
		"detail_requests.go:archiveDisplayedFilePose":           {"display.files.At"},
	},
	".blame": {
		"app.go:newPage":                            {"blame.New"},
		"blame_pages.go:SetState":                   {"v"},
		"blame_pages.go:showBlame":                  {"p.blame.WithContent"},
		"blame_pages.go:awaitBlame":                 {"p.blame.Awaiting"},
		"blame_pages.go:captureBlameComponentPose":  {"p.blame.WithPosition"},
		"blame_read_result.go:beginBlameRead":       {"p.blame.WithRead", "p.blame.WithoutRead"},
		"blame_read_result.go:publishBlameResult":   {"p.blame.WithoutRead"},
		"blame_host.go:consumeBlameReport":          {"f.page.blame.WithDelivered"},
		"page_list_reading.go:blameTop":             {"p.blame.MovedTo"},
		"blame_checkpoint.go:installBlameReading":   {"p.blame.MovedTo"},
		"blame_checkpoint.go:installBlameSelection": {"p.blame.WithSelection"},
	},
	".compare": {
		"comparison_pages.go:copyDisplayedComparison":          {"p.compare.OfDetails"},
		"comparison_pages.go:ShowCommit":                       {"p.compare.WithVisit"},
		"comparison_pages.go:ShowCompared":                     {"p.compare.WithEnds"},
		"comparison_pages.go:endVisit":                         {"p.compare.WithoutVisit"},
		"comparison_pages.go:installComparisonEnds":            {"p.compare.WithEnds"},
		"comparison_pages.go:maintainComparisonHistoryRead":    {"p.compare.WithTimeline"},
		"history_location_execution.go:publishHistoryLocation": {"destination.compare.WithOnly"},
		"history_read_result.go:installHistoryReading":         {"p.compare.WithEnds", "p.compare.WithOnly"},
		"history_selection_execution.go:applyHistorySelection": {"p.compare.WithEnds", "p.compare.WithOnly"},
		"list_find.go:historyFindPlan":                         {"p.compare.WithFind"},
		"display_panels.go:panelPlan":                          {"shown"},
		"compare_checkpoint.go:installPageComparison":          {"p.comparison().Restored"},
		"compare_checkpoint.go:installComparisonInputs":        {"p.compare.WithInputs"},
	},
	".compared": {
		"comparison_pages.go:copyDisplayedComparison": {"p.compared"},
		"comparison_pages.go:ShowCommit":              {"&saved"},
		"comparison_pages.go:endVisit":                {"nil"},
	},
	".search": {
		"app.go:newPage":                             {"search.New"},
		"search_pages.go:SetState":                   {"v"},
		"search_pages.go:fillResults":                {"p.search.Within"},
		"search_pages.go:showResults":                {"p.search.WithResults"},
		"search_pages.go:captureSearchComponentPose": {"p.shownSearch"},
		"search_read_result.go:readRestoredSearch":   {"p.search.Awaiting"},
		"search_read_result.go:beginSearchRead":      {"p.search.WithRead"},
		"search_context_result.go:readNearby":        {"p.search.Asking"},
		"search_context_result.go:publishNearby":     {"p.search.WithNearby"},
		"search_host.go:consumeSearchReport":         {"f.page.search.WithDelivered"},
		"page_slots.go:awaitRestore":                 {"p.search.NotWaiting"},
		"page_list_reading.go:searchTop":             {"p.search.MovedTo"},
		"search_checkpoint.go:installMatchReading":   {"p.search.ScrolledTo"},
		"search_checkpoint.go:installPageSearch":     {"p.search.Within"},
	},
	".searchPanel": {
		"display_panels.go:panelPlan":                      {"p.searchPanel.Showing"},
		"search_input.go:searchInputPlan":                  {"p.searchPanel.Filtered"},
		"panel_coordination.go:closeReplayedSearchRecords": {"next"},
		"search_checkpoint.go:installSearchRecordInputs":   {"p.searchPanel.Restored"},
	},
}

// featureOnly are methods of hosts for the commands of their feature.
var featureOnly = []string{"InstallSelection", "SetSpacing", "BeginTransition", "CaptureDetail", "SetLayout", "OpenMessage", "PublishBody", "InstallReader", "BeginFile", "BindFile", "HandoffFileInput", "LoadMore", "CaptureBody", "SetState", "SetColumns", "ShowCommit", "ShowCompared", "ShowConfigured", "ReadDetails", "InstallFileList", "SetFolderRead", "ReleaseFileFocus"}

// Check every use, including returns, address expressions and composite
// literals. A pointer to the page before a visit also exposes its maps.
var visitAccess = []string{
	"comparison_pages.go:ShowCommit",              // save
	"comparison_pages.go:ShowCompared",            // return
	"comparison_pages.go:endVisit",                // discard
	"comparison_pages.go:copyDisplayedComparison", // keep the previous frame
	"compare_checkpoint.go:coveredPage",           // copy the saved value
	"page_visits.go:currentVisit",                 // read the parent and copy the selection
}

// nearbyReaders have an execution, or have just installed the search of a page
// that is being restored.
var nearbyReaders = []string{"search_context_result.go:searchContext", "search_read_result.go:publishSearchResult"}

// Fields of other types that have the same names.
var pagePartNames = []string{
	"result_projection.go:resultProjection v.blame", // the cached identity of the shown rows
	"collaboration_projection.go:listEntries c.search",
	"collaboration_projection.go:collaborationViewState c.search",
	"cli_ui_find.go:cliUIFind a.automation.ui.search",
}

// A publication from a different owner passes a whole immutable value.
// Check the creating expression at its call site against the original
// producer list, and require the installation itself to be a single swap.
var pageInstallations = map[string]struct{ field, where string }{
	"installQueries":         {".queries", "query_failure.go:installQueries"},
	"installPageState":       {".pageState", "page_state.go:installPageState"},
	"installDiscussionState": {".notes", "page_collaboration_state.go:installDiscussionState"},
	"installTimeline":        {".timeline", "page_history_state.go:installTimeline"},
	"installDetailState":     {".info", "detail_state.go:installDetailState"},
	"installFilesState":      {".files", "file_list.go:installFilesState"},
	"installBodyState":       {".fileBody", "body_pages.go:installBodyState"},
	"installComparisonState": {".compare", "comparison_pages.go:installComparisonState"},
	"installBlameState":      {".blame", "blame_pages.go:installBlameState"},
	"installSearchState":     {".search", "search_pages.go:installSearchState"},
	"installSearchPanel":     {".searchPanel", "search_records.go:installSearchPanel"},
	"installMessagePanel":    {".messagePanel", "message_commands.go:installMessagePanel"},
}

// Page identity and reading target changes are derived from the same page.
// Only the registered producer may submit a change composed from its
// own page. Listing the complete chains also limits which fields it can
// replace, even when it has a reference to another page.
var pageUpdates = map[string][]string{
	"app.go:working":                                          {"WorkingScope"},
	"app.go:clearCommitDetailsState":                          {"Commit.Comparison.Path.File"},
	"artifact_pages.go:artifactPage":                          {"Comparison.Commit", "Title"},
	"artifact_pages.go:loadArtifact":                          {"Title"},
	"collaboration_index.go:openCollaborationLocation":        {"Mode"},
	"comparison_pages.go:ShowCompared":                        {"Commit.Mode"},
	"comparison_pages.go:installComparisonEnds":               {"Commit"},
	"content.go:setLoadedFileStats":                           {"File"},
	"detail_read_result.go:installDetailResult":               {"Commit", "File", "Mode", "Mode.Side", "Side"},
	"file_content.go:installFileContent":                      {"Source"},
	"file_reading_options.go:applyFileReadingOptions":         {"OnlyFile"},
	"fixed_file_commands.go:applyFixedFileNavigation":         {"Revision.Path"},
	"history_location_execution.go:release":                   {"Commit.Comparison"},
	"history_location_execution.go:publishHistoryLocation":    {"Notice"},
	"history_read_result.go:installHistoryResult":             {"Commit", "Comparison", "Comparison.Path"},
	"history_read_result.go:installHistoryReading":            {"Commit"},
	"history_selection_execution.go:applySelectedCommitState": {"Commit.Mode.Side.Scope", "Comparison"},
	"history_selection_execution.go:applyHistorySelection":    {"Commit.Mode.Scope.Comparison"},
	"identity_search.go:prepareIdentitySearch":                {"Kind.Path.Revision"},
	"navigator_recent_history.go:readRecentHistoryPage":       {"Title"},
	"navigator_recent_typed.go:rebuildRecentTypedPage":        {"Title"},
	"navigator_recent_typed.go:reopenTag":                     {"Title"},
	"navigator_recent_typed.go:reopenSearch":                  {"Revision"},
	"navigator_recent_typed.go:reopenComparison":              {"Title"},
	"page_checkpoint.go:installPageIdentity":                  {"ID", "Notice"},
	"page_checkpoint.go:installReaderMode":                    {"Mode.Preview.OnlyFile.Revision.Path"},
	"page_display.go:installFileIdentity":                     {"File.Path.Preview.Source"},
	"page_restore_read.go:beginPageRestore":                   {"Kind"},
	"page_restore_read.go:installRestoredPageRead":            {"Commit"},
	"page_state.go:installPreview":                            {"Preview"},
	"page_visits.go:applyVisit":                               {"Kind", "Mode", "Commit"},
	"pages.go:filePage":                                       {"Revision.Path"},
	"pages.go:codeSearch":                                     {"Revision"},
	"pages.go:stashPage":                                      {"Commit.Comparison"},
	"reading_load.go:installReadingLoad":                      {"Mode.Commit"},
	"reading_model.go:unlimitTarget":                          {"Target"},
	"reading_model.go:installTarget":                          {"Title.Target"},
	"related_references.go:openRelatedReferences":             {"Notice"},
	"search_pages.go:selectedSearchTab":                       {"Revision"},
	"search_pages.go:showResults":                             {"Title"},
	"search_records.go:prepareRecordedSearch":                 {"Revision", "Path"},
	"tag_pages.go:showTag":                                    {"Revision"},
	"task_cancel_commands.go:cancelPageRead":                  {"Commit.Comparison"},
	"working_comment_locations.go:openWorkingCommentLocation": {"WorkingScope"},
}

func samePageUpdate(receiver, value ast.Expr, where string) bool {
	var chain []string
	for {
		call, ok := ast.Unparen(value).(*ast.CallExpr)
		if !ok {
			return false
		}
		method, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || !strings.HasPrefix(method.Sel.Name, "With") {
			return false
		}
		chain = append(chain, strings.TrimPrefix(method.Sel.Name, "With"))
		if nodePublicationText(receiver) == nodePublicationText(method.X) {
			slices.Reverse(chain)
			return slices.Contains(pageUpdates[where], strings.Join(chain, "."))
		}
		value = method.X
	}
}
func pagePartSource(r *Report, rel string, file *ast.File) {
	name, ok := strings.CutPrefix(rel, "internal/app/")
	if !ok {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "Page part "+reason+": "+rel) }
	for _, decl := range file.Decls {
		where := name + ":"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			where += fn.Name.Name
			if fn.Name.Name == "bindPageRepository" && (where != "page_state.go:bindPageRepository" || fn.Body == nil || len(fn.Body.List) != 1 || nodePublicationText(fn.Body.List[0]) != "p.pageState = pageState{State: p.State, repo: repo}") {
				issue("repository binding changes the installed page " + where)
			}
			if step, known := pageInstallations[fn.Name.Name]; known {
				receiver := "p"
				if step.field == ".messagePanel" {
					receiver = "a"
				}
				expected := receiver + step.field + " = next"
				if step.field == ".pageState" {
					expected = "p.pageState = pageState{State: next, repo: p.repo}"
				}
				if step.where != where || fn.Body == nil || len(fn.Body.List) != 1 || nodePublicationText(fn.Body.List[0]) != expected {
					issue("installation changes outside its owner " + where)
				}
			}
		}
		edited := func(v ast.Expr) {
			for field := range pageParts {
				if text := selectorText(v); strings.HasSuffix(text, field) || strings.Contains(text, field+".") {
					issue("changes outside its owner " + where)
				}
			}
		}
		ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if step, known := pageInstallations[x.Sel.Name]; known {
					call, ok := stack[len(stack)-1].(*ast.CallExpr)
					if !ok || call.Fun != x || len(call.Args) != 1 {
						issue("installation escapes its owner " + where)
						break
					}
					if step.field == ".pageState" {
						if !samePageUpdate(x.X, call.Args[0], where) {
							issue("replaces a page from another owner " + where)
						}
					} else if step.field == ".queries" {
						if where != "history_checkpoint.go:installRequestedHistory" || nodePublicationText(call) != "p.installQueries(history.RestoreQueries(v.FailedQuery, v.RequestedQuery))" {
							issue("restores another query owner " + where)
						}
					} else if !slices.Contains(pageParts[step.field][where], madeBy(call.Args[0])) {
						issue("changes outside its owner " + where)
					}
				}
				switch x.Sel.Name {
				case "copyDisplayedComparison", "copyDisplayedFiles", "copyDisplayedBody", "frozenReadingPage":
					c, direct := stack[len(stack)-1].(*ast.CallExpr)
					if !direct || c.Fun != x || where != "detail_requests.go:rememberDetail" {
						issue("copies the display outside its owner " + where)
					}
				}
				// Only the two launch sites may call this method. A method
				// value or expression would let other owners bypass both.
				if x.Sel.Name == "readNearby" {
					call, direct := stack[len(stack)-1].(*ast.CallExpr)
					if !direct || call.Fun != x || !slices.Contains(nearbyReaders, where) {
						issue("is read outside a search in " + where)
					}
				}
				if x.Sel.Name == "compared" && !slices.Contains(visitAccess, where) {
					issue("is held outside its owner in " + where)
				}
				if slices.Contains(featureOnly, x.Sel.Name) {
					issue("changes for a command of its feature only, not in " + where)
				}
			case *ast.UnaryExpr:
				if x.Op == token.AND {
					for field := range pageParts {
						if text := selectorText(x.X); strings.HasSuffix(text, field) {
							issue("escapes its owner " + where + " " + text)
						}
					}
				}
			case *ast.CompositeLit:
				if name := selectorText(x.Type); name != "page" && name != "historyPageState" {
					break
				}
				for _, elt := range x.Elts {
					part, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					if changes := pageParts["."+selectorText(part.Key)]; changes != nil && !slices.Contains(changes[where], madeBy(part.Value)) {
						issue("changes outside its owner " + where)
					}
				}
			case *ast.RangeStmt:
				for _, lhs := range []ast.Expr{x.Key, x.Value} {
					for field := range pageParts {
						if lhs != nil && strings.HasSuffix(selectorText(lhs), field) {
							issue("changes outside its owner " + where)
						}
					}
				}
			case *ast.CallExpr:
				if name := selectorText(x.Fun); len(x.Args) > 0 && (name == "clear" || name == "delete") {
					edited(x.Args[0])
				}
			case *ast.IncDecStmt:
				edited(x.X)
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					text := selectorText(lhs)
					if strings.HasSuffix(text, ".pageState") && where != "page_state.go:installPageState" && where != "page_state.go:bindPageRepository" {
						issue("page state replaced without installation " + where)
					}
					if strings.HasSuffix(text, ".historyPageState") {
						issue("replaces the history owner " + where)
					}
					if slices.Contains(pagePartNames, where+" "+text) {
						continue
					}
					for field, changes := range pageParts {
						if strings.Contains(text, field+".") {
							issue("changes outside its owner " + where)
						}
						if !strings.HasSuffix(text, field) {
							continue
						}
						if method, ok := decl.(*ast.FuncDecl); ok {
							if step := pageInstallations[method.Name.Name]; step.where == where && field == step.field {
								continue // The entire body is checked at the declaration.
							}
						}
						if len(x.Lhs) == len(x.Rhs) && x.Tok == token.ASSIGN && slices.Contains(changes[where], madeBy(x.Rhs[i])) {
							continue
						}
						issue("changes outside its owner " + where)
					}
				}
			}
			return true
		})
	}
}

// madeBy names the call that makes a value, or the value itself.
func madeBy(x ast.Expr) string {
	x = ast.Unparen(x)
	if call, ok := x.(*ast.CallExpr); ok {
		x = call.Fun
	}
	return selectorText(x)
}
