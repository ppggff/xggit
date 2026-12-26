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
	".notes": {
		"app.go:newPage": {"discussion.Todo"},
		"collaboration_commands.go:applyCollaboration":            {"applied.State"},
		"collaboration_index.go:openCollaborationLocation":        {"q.notes.WithLine", "q.notes.WithComment"},
		"working_comment_locations.go:openWorkingCommentLocation": {"q.notes.WithComment"},
		"file_content.go:installFileContent":                      {"p.notes.WithLine", "p.notes.WithComment"},
		"page_collaboration_state.go:installCollaborationView":    {"p.notes.WithView"},
		"page_collaboration_state.go:finishEditor":                {"p.notes.Finished"},
		"page_collaboration_state.go:selectTodoEntry":             {"p.notes.SelectedEntry"},
		"page_collaboration_state.go:selectTodoComment":           {"p.notes.SelectedComment"},
		"page_collaboration_state.go:restoreCollaborationView":    {"p.notes.Restored"},
	},
	".timeline": {
		"navigator_recent_typed.go:reviveRevision":    {"history.State{}.WithQuery"},
		"page_creation_commands.go:applyPageCreation": {"history.State{}.WithDraft"},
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
		"reading_presentation.go:readingPresentationPlan":      {"p.timeline.WithConditionFocus", "p.timeline.WithConditionsHidden", "p.timeline.WithFiltersOpen"},
		"reading_presentation.go:searchInputPlan":              {"p.timeline.WithConditionFocus", "p.timeline.WithDraft", "p.timeline.WithFiltersOpen", "p.timeline.WithTermSelection"},
		"reference_scope_commands.go:applyReferenceScope":      {"p.timeline.WithScope"},
		"related_references.go:openRelatedReferences":          {"p.timeline.WithIncluded", "p.timeline.WithReferenceMode"},
		"restore.go:applyPageInputs":                           {"p.timeline.Restored", "p.timeline.WithDraft"},
		"restore.go:restoreHistoryReading":                     {"p.timeline.WithGraphX"},
		"search_pages.go:selectedSearchTab":                    {"q.timeline.WithDraft"},
		"search_records.go:prepareRecordedSearch":              {"p.timeline.WithDraft(p.timeline.Draft().Show(p.timeline.Query())).WithFollow", "p.timeline.WithQuery"},
		"session.go:restoreSession":                            {"p.timeline.WithDraft", "p.timeline.WithFolds", "p.timeline.WithQuery", "s.current().timeline.WithHidden", "s.current().timeline.WithIncluded"},
		"tag_pages.go:showTag":                                 {"p.timeline.WithDraft"},
		"task_cancel_commands.go:cancelPageRead":               {"p.timeline.Clearing", "p.timeline.WithRow"},
		"undo.go:installFilter":                                {"p.timeline.WithDraft", "p.timeline.WithFollow", "p.timeline.WithIncluded(cloneFlags(v.Included)).WithHidden", "p.timeline.WithQuery", "p.timeline.WithReferenceMode"},
		"undo_commands.go:installUndoHistoryState":             {"v.page.timeline.WithIncluded(cloneFlags(v.target.Included)).WithHidden", "v.page.timeline.WithReferenceMode"},
		"undo_commands.go:resolveUndoReplay":                   {"planned.timeline.WithIncluded(v.target.Included).WithHidden", "planned.timeline.WithReferenceMode"},
		"workspace_state.go:applyInputs":                       {"p.timeline.WithInputs"},
		"workspace_state.go:restorePageReading":                {"h.timeline.Positioned"},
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
		"reading_presentation.go:readingPresentationPlan":         {"p.info.WithHidden", "p.info.WithFocused", "p.info.WithInfo"},
		"reading_target.go:activateReadingTarget":                 {"dest.info.WithHidden"},
		"reading_transition.go:SetLayout":                         {"s"},
		"reading_transition.go:BeginTransition":                   {"p.info.WithHidden"},
		"restore.go:applyPageInputs":                              {"p.info.Restored"},
		"restore.go:applyRestoredPageInputs":                      {"p.info.WithFocused"},
		"task_cancel_commands.go:applyTaskCancel":                 {"p.info.WithNotice"},
		"task_cancel_commands.go:cancelPageRead":                  {"p.info.WithNotice"},
		"workspace_state.go:restorePageReading":                   {"p.info.Positioned"},
	},
	".messagePanel": {
		"auxiliary_commands.go:resolveAuxiliary":      {"a.messagePanel.WithOpen", "a.messagePanel.WithSession"},
		"message_commands.go:messagePlan":             {"opening.NewPanel"},
		"message_host.go:captureMessageComponentPose": {"a.messagePanel.At"},
		"workspace_state.go:restorePanels":            {"a.messagePanel.Restored"},
	},
	".fileBody": {
		"app.go:newPage":                                          {"body.New"},
		"app.go:clearCommitDetailsState":                          {"p.fileBody.Cleared"},
		"artifact_pages.go:artifactPage":                          {"p.fileBody.WithArtifact"},
		"artifact_pages.go:prepareArtifactName":                   {"p.fileBody.WithArtifact"},
		"body_pages.go:PublishBody":                               {"u.State"},
		"cli_ui_show.go:installCLIShow":                           {"p.fileBody.WithFull"},
		"collaboration_index.go:openCollaborationLocation":        {"q.fileBody.WithFull"},
		"comparison_pages.go:ShowCompared":                        {"p.fileBody.WithContext"},
		"detail_requests.go:rememberDetail":                       {"p.fileBody.Shown"},
		"diff_options.go:configurePageDiff":                       {"p.fileBody.WithReading"},
		"file_content.go:installFileContent":                      {"p.fileBody.WithContent", "p.fileBody.WithReading"},
		"filebody_host.go:revealCommentLine":                      {"p.fileBody.WithReading"},
		"filebody_reading.go:installBodyComponentPose":            {"p.fileBody.At", "p.fileBody.WithReading"},
		"filebody_result.go:installFileBodyResult":                {"p.fileBody.WithRaw(result.Artifact).WithModel"},
		"markdown_host.go:consumeMarkdownReport":                  {"p.fileBody.Scrolled"},
		"page_display.go:installFileIdentity":                     {"p.fileBody.Cleared"},
		"reader_pages.go:InstallReader":                           {"p.fileBody.WithReading"},
		"reading_presentation.go:readingPresentationPlan":         {"p.fileBody.WithContext"},
		"reading_target.go:install":                               {"dest.fileBody.WithReading"},
		"restore.go:applyPageInputs":                              {"p.fileBody.Restored"},
		"restore.go:restoreReadingPreview":                        {"p.fileBody.WithReading", "p.fileBody.RestoredPanel"},
		"working_comment_locations.go:openWorkingCommentLocation": {"q.fileBody.WithFull"},
		"workspace_state.go:restorePageReading":                   {"p.fileBody.At", "p.fileBody.WithZoom"},
	},
	".files": {
		"workspace_state.go:applyInputs":                        {"p.files.WithOptions"},
		"workspace_state.go:restorePageReading":                 {"p.files.MovedTo"},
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
		"restore.go:applyPageInputs":                            {"p.files.Restored"},
		"restore.go:restoreReadingPreview":                      {"p.files.MovedTo"},
		"detail_requests.go:rememberDetail":                     {"p.shownFiles"},
		"detail_requests.go:setFileIdentity":                    {"p.files.Revealing"},
		"detail_requests.go:archiveDisplayedFilePose":           {"display.files.At"},
	},
	".blame": {
		"app.go:newPage":                           {"blame.New"},
		"blame_pages.go:SetState":                  {"v"},
		"blame_pages.go:showBlame":                 {"p.blame.WithContent"},
		"blame_pages.go:awaitBlame":                {"p.blame.Awaiting"},
		"blame_pages.go:captureBlameComponentPose": {"p.blame.WithPosition"},
		"blame_read_result.go:beginBlameRead":      {"p.blame.WithRead", "p.blame.WithoutRead"},
		"blame_read_result.go:publishBlameResult":  {"p.blame.WithoutRead"},
		"blame_host.go:consumeBlameReport":         {"f.page.blame.WithDelivered"},
		"page_list_reading.go:blameTop":            {"p.blame.MovedTo"},
		"workspace_state.go:restorePageReading":    {"p.blame.MovedTo"},
		"restore.go:applyPageInputs":               {"p.blame.WithSelection"},
	},
	".compare": {
		"detail_requests.go:rememberDetail":                    {"p.compare.OfDetails"},
		"comparison_pages.go:ShowCommit":                       {"p.compare.WithVisit"},
		"comparison_pages.go:ShowCompared":                     {"p.compare.WithEnds"},
		"comparison_pages.go:endVisit":                         {"p.compare.WithoutVisit"},
		"comparison_pages.go:installComparisonEnds":            {"p.compare.WithEnds"},
		"comparison_pages.go:maintainComparisonHistoryRead":    {"p.compare.WithTimeline"},
		"history_location_execution.go:publishHistoryLocation": {"destination.compare.WithOnly"},
		"history_read_result.go:installHistoryReading":         {"p.compare.WithEnds", "p.compare.WithOnly"},
		"history_selection_execution.go:applyHistorySelection": {"p.compare.WithEnds", "p.compare.WithOnly"},
		"list_find.go:historyFindPlan":                         {"p.compare.WithFind"},
		"reading_presentation.go:readingPresentationPlan":      {"shown"},
		"restore.go:applyPageInputs":                           {"p.comparison().Restored"},
		"workspace_state.go:applyInputs":                       {"p.compare.WithInputs"},
	},
	".compared": {
		"detail_requests.go:rememberDetail": {"p.compared"},
		"comparison_pages.go:ShowCommit":    {"&saved"},
		"comparison_pages.go:endVisit":      {"nil"},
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
		"workspace_state.go:restorePageReading":      {"p.search.ScrolledTo"},
		"restore.go:applyPageInputs":                 {"p.search.Within"},
	},
	".searchPanel": {
		"reading_presentation.go:readingPresentationPlan":  {"p.searchPanel.Showing"},
		"reading_presentation.go:searchInputPlan":          {"p.searchPanel.Filtered"},
		"panel_coordination.go:closeReplayedSearchRecords": {"p.searchPanel.Closed"},
		"workspace_state.go:applyInputs":                   {"p.searchPanel.Restored"},
	},
}

// featureOnly are methods of hosts for the commands of their feature.
var featureOnly = []string{"InstallSelection", "SetSpacing", "BeginTransition", "CaptureDetail", "SetLayout", "OpenMessage", "PublishBody", "InstallReader", "BeginFile", "BindFile", "HandoffFileInput", "LoadMore", "CaptureBody", "SetState", "SetColumns", "ShowCommit", "ShowCompared", "ShowConfigured", "ReadDetails", "InstallFileList", "SetFolderRead", "ReleaseFileFocus"}

// Check every use, including returns, address expressions and composite
// literals. A pointer to the page before a visit also exposes its maps.
var visitAccess = []string{
	"comparison_pages.go:ShowCommit",    // save
	"comparison_pages.go:ShowCompared",  // return
	"comparison_pages.go:endVisit",      // discard
	"detail_requests.go:rememberDetail", // keep the previous frame
	"restore.go:capturePage",            // copy the saved value
	"page_visits.go:currentVisit",       // read the parent and copy the selection
}

// nearbyReaders have an execution, or have just installed the search of a page
// that is being restored.
var nearbyReaders = []string{"search_context_result.go:searchContext", "search_read_result.go:publishSearchResult"}

// Fields of other types that have the same names.
var pagePartNames = []string{
	"reading_load.go:prepare l.files",               // input to a future page
	"result_projection.go:resultProjection v.blame", // the cached identity of the shown rows
	"collaboration_projection.go:listEntries c.search",
	"collaboration_projection.go:collaborationViewState c.search",
	"cli_ui_find.go:cliUIFind a.automation.ui.search",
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
