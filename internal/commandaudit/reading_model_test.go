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
	"history_filter.go:historyFilter":          {"historySourcePending", "retryQueryDisabled"},
	"query_failure.go:retryQueryDisabled":      {"historySourcePending"},
	"history_search_bar.go:historySearchBar":   {"historyFilter"},
	"shell_progress.go:shellProgress":          {"historyFilter"},
	"history_background.go:backgroundPlan":     {"historyFilter"},
	"cli_ui_find.go:cliUIFindAvailability":     {"historyFilter"},
	"cli_history_search.go:cliHistoryCommand":  {"historyFilter"},
	"cli_history_search.go:cliBackground":      {"historyFilter"},
	"reading_model.go:displayedReading":        {"readingOnSide"},
	"reading_model.go:readingOnSide":           {"automationDiffSource"},
	"cli_marks.go:cliMarkTarget":               {"readingOnSide"},
	"cli_ui_state.go:cliSelectionReference":    {"readingOnSide"},
	"object_ui.go:objectUI":                    {"displayedReading", "fixedAddress", "displayedHistory", "adjacent", "objectHistoryList", "submitObject", "displayedFiles", "InOrder", "Highlighted", "Row", "listedTarget", "Adjacent"},
	"object_ui.go:objectBody":                  {"readingOnSide", "fixedAddress"},
	"object_ui.go:objectViewport":              {"readingOnSide"},
	"object_reading.go:fixedAddress":           {"FixedDiffAddress"},
	"history_table.go:displayedHistory":        {"historyListProjection", "findInHistoryList", "filteredHistoryList", "historyGraphCursor"},
	"history_projection.go:projectHistory":     {"historyFilter", "displayedHistory", "DeferHighlights", "Highlight", "WithLocate", "historyLocate", "Position", "canStep"},
	"history_scan.go:advanceHistoryScan":       {"Reconcile", "Advance", "Scan", "Read", "Delivered", "PreviewCurrent", "ownsLocateScan", "checkAction", "planLocateMove", "applyLocateMove"},
	"history/move.go:Plan":                     {"Position", "Offset", "Step"},
	"history/move.go:At":                       {"Lookup", "NeedsPreview"},
	"history/move.go:PreviewCurrent":           {"CheckCurrent", "Lookup", "NeedsPreview", "Position"},
	"history_locate.go:locateSteps":            {"FindSteps", "NeedsLocal", "WithLocal"},
	"history/scan.go:Read":                     {"Resolve", "MatchTerms", "Membership"},
	"history/location.go:Read":                 {"Refreshed", "prepareHistoryLocation"},
	"history/read.go:Load":                     {"ReadWindow", "Advance", "RememberLoadedFilter"},
	"history/range.go:Refreshed":               {"ReadMetadata", "Resolve"},
	"history_scan.go:readFindTarget":           {"Jump", "Extend", "ownsLocateScan", "revealFindHit"},
	"history_scan.go:readFindPreview":          {"ownsLocateScan"},
	"history_locate.go:historyLocate":          {"historyFilter", "resolveLocate", "completeLocate", "CanceledFor", "scanMatches", "Status"},
	"history_locate.go:completeLocate":         {"Complete"},
	"history_locate.go:historyLocateAction":    {"historyLocate", "checkAction", "planLocateMove", "After", "applyLocateMove"},
	"history_locate.go:planLocateMove":         {"locateSteps", "Plan", "At"},
	"history_locate.go:applyLocateMove":        {"ensureLocateScan", "revealFindHit"},
	"history_locate.go:canStepHistoryFind":     {"historyLocate", "locateSteps", "canStep"},
	"history_search_bar.go:historySearchState": {"historyFilter", "historyLocate", "incomplete"},
	"history_read_result.go:beginHistoryRead":  {"PrepareRead", "Load", "invalidateLocateIndex"},
	"keyboard_pages.go:Step":                   {"canStepHistoryFind"},

	"history_commands.go:Coordinate":                 {"CheckSearch", "resolveSearchLocation", "prepareHistoryCommand", "coordinateRead"},
	"history_read_commands.go:prepareHistoryCommand": {"readingOrigin", "guardPageRead", "finishReadPreparation", "prepareHistoryInputs"},
	"command_form_fields.go:registerFormFields":      {"TermField"},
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
	"cli_find_guard.go:cliFindGuard":                        {"cliUIFindAvailability", "historyOwner", "pageMountScene", "historyListProjection", "activeHistoryFind", "historyLocate", "cliHistoryFindToken", "todoFindProjection"},
	"cli_find_guard.go:cliHistoryFindToken":                 {"historyInputSnapshot", "navigationQueryToken", "historyFilter", "historyBackgroundGeneration"},
	"cli_ui_find.go:cliUIFindView":                          {"cliFindGuard", "findInHistoryList", "Position"},
	"cli_ui_find.go:cliUIFind":                              {"cliFindGuard", "cliListSearchInputPending", "ExecuteUICommand"},
	"history_background.go:advanceHistoryWorkers":           {"Starting", "Advance", "Current", "Batch", "Extended"},
	"cli_ui_find.go:cliSearchResponse":                      {"historyFilter", "historyLocate"},
	"cli_history_search.go:cliHistorySearch":                {"historyFilter", "historyLocate"},
	"comparison_pages.go:comparisonListCommit":              {"displayedHistory"},
	"cli_ui_show.go:cliShow":                                {"RequiresDiffLine"},
	"detail/request.go:ForSide":                             {"WithSide"},
	"detail_read_result.go:readFileSide":                    {"ForSide", "beginDetailRead"},
	"reading_load.go:selectSide":                            {"WithSide"},
	"cli_ui_show.go:readCLIShow":                            {"ForFile", "WithComparison", "selectSide", "Read", "prepare", "RequiresDiffLine", "DiffRow", "ValidateReading"},
	"reading_target.go:planReadingPosition":                 {"PlanPosition"},
	"filereading/position.go:PlanPosition":                  {"DiffRow", "PlanReader"},
	"filereading/position.go:DiffRow":                       {"CommentLines"},
	"reading_reuse.go:matchesReadingContent":                {"SameDocument"},
	"reading_model.go:keyForReading":                        {"ReadingLocator"},
	"reading_model.go:configureReading":                     {"Configured", "installTarget"},
	"reading_model.go:installTarget":                        {"FileTitle", "withTarget"},
	"page_restore_read.go:restoreDetailPage":                {"StandaloneWorktreeFile", "readRestoredDetail"},
	"pages.go:refreshesSingleFile":                          {"StandaloneWorktreeFile"},
	"external_pages.go:readExternalPage":                    {"StandaloneWorktreeFile", "prepareDetailRead"},
	"cli_ui_show.go:installCLIShow":                         {"newReadingPage", "openPreparedReading"},
	"cli_ui_state.go:cliDisplayedTarget":                    {"displayedReading"},
	"cli_ui_state.go:cliViewToken":                          {"displayedReading"},
	"result_navigation.go:openMatchedFile":                  {"prepare", "newReadingPage", "openPreparedReading"},
	"page_destination.go:Pin":                               {"newReadingPage", "addReadingPage"},
	"page_creation_commands.go:openSubmodulePage":           {"newReadingPage", "addReadingPage"},
	"navigator_recent_typed.go:reopenComparison":            {"prepare", "install"},
	"navigator_recent_typed.go:rebuildRecentTypedPage":      {"readingStillCurrent", "matches"},
	"navigator_recent.go:recentPageMatch":                   {"chooseReadingPage", "recentReadingKey"},
	"navigator_page_identity.go:recentPageIndex":            {"readingKey", "preferReader"},
	"reading_reuse.go:sameReadingTarget":                    {"readingKey", "matches"},
	"reading_reuse.go:whenReadingReady":                     {"readingStillCurrent"},
	"reading_load.go:prepare":                               {"ListRequest", "Select", "FileRequest", "ResolveWorkingBase", "CheckReadHead"},
	"reading_load.go:install":                               {"installTarget", "installComparisonEnds", "installReadingList"},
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
	"reading_fence.go:current":                              {"matchesSelection"},
	"comparison_pages.go:ShowConfigured":                    {"configureReading"},
	"comparison_pages.go:ShowCompared":                      {"installTarget"},
	"fixed_file_commands.go:fixedFileFence":                 {"current"},
	"cli_ui_show.go:cliShowCurrent":                         {"current"},
	"automation_context.go:automationDiffSource":            {"DiffSource"},

	// File rows and the applied history range must agree across adapters.
	"file_list.go:displayedFiles":                          {"filesPage", "fileRequestState", "detailTargetPending"},
	"file_list.go:listedTarget":                            {"FileSource"},
	"files/observe.go:Adjacent":                            {"InOrder"},
	"filetree_projection.go:projectFileTree":               {"displayedFiles", "Rows", "View"},
	"files/view.go:Rows":                                   {"Row"},
	"cli_ui_state.go:cliUIState":                           {"cliUIPage", "Fill"},
	"cli_ui_state.go:cliViewReading":                       {"displayedFiles"},
	"cli_ui_state.go:cliViewStatus":                        {"sourceRefreshing", "restoreUnfinished", "placePending"},
	"cli_ui_state.go:cliViewActions":                       {"historyFilter"},
	"cli_ui_state.go:cliViewSelection":                     {"CanReadSelection", "CanReadTargets"},
	"object_git.go:planObjectGit":                          {"appliedHistoryRange"},
	"cli/git.go:Read":                                      {"Refreshed"},
	"history_location_execution.go:applyHistoryLocation":   {"appliedHistoryRange", "Starting", "Read"},
	"history_location_execution.go:publishHistoryLocation": {"historyRefsVersion", "SameRepository", "installPageMetadata", "installHistoryRange"},
	"history_read_result.go:installHistoryResult":          {"installHistoryRange"},
	"history_checkpoint.go:restoreHistoryQuery":            {"savedHistoryRange", "resolve"},
}

func auditReadingFunc(name string, fn *ast.FuncDecl) []string {
	key := name + ":" + fn.Name.Name
	var bad []string
	seen := map[string]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if name == "cli_find_guard.go" || name == "cli_ui_find.go" {
				switch x.Sel.Name {
				case "cliViewToken", "fileBodyScene", "fileBodyDocumentIdentity", "displayedReading", "detailJob", "fileJob", "detail", "currentPath", "preview", "treeProjection":
					bad = append(bad, "list search depends on reader state: "+x.Sel.Name)
				}
			}
			if x.Sel.Name == "filterRunning" && name != "history_filter.go" && key != "history_read_result.go:beginHistoryRead" {
				bad = append(bad, "derives filter readiness outside the history filter model")
			}
			if x.Sel.Name == "primaryJob" && (name == "cli_ui_find.go" || name == "cli_history_search.go" || name == "history_search_bar.go") {
				bad = append(bad, "reads raw history job instead of filter state")
			}
			if x.Sel.Name == "scan" && name != "history_locate.go" && name != "history_scan.go" && key != "history_background.go:stopHistoryWorkers" {
				bad = append(bad, "reads or changes the history scan outside its owner")
			}
			switch key {
			case "object_git.go:planObjectGit", "history_location_execution.go:applyHistoryLocation":
				if slices.Contains([]string{"included", "hidden", "referenceMode", "Included", "Hidden", "ReferenceMode", "Includes", "Excludes"}, x.Sel.Name) {
					bad = append(bad, "inherits uncommitted reference inputs")
				}
			case "file_list.go:listedTarget":
				switch x.Sel.Name {
				case "currentPath", "preview", "sourcePath", "sourceRev", "selected", "displayedReading":
					bad = append(bad, "file identity depends on the active reader or selection")
				}
			case "object_ui.go:objectUI", "cli_ui_state.go:cliUIState", "cli_ui_state.go:cliViewReading", "filetree_projection.go:projectFileTree":
				if callName(x.X) == "p" && x.Sel.Name == "currentPath" {
					bad = append(bad, "reads installed file instead of the current list highlight")
				}
			}
			if key == "object_ui.go:objectUI" || name == "object_history.go" {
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
					if name == "cli_history_search.go" || name == "cli_ui_find.go" {
						bad = append(bad, "changes a term in the CLI adapter")
					}
				case "ReadingTarget", "SinglePath":
					// The codec fills snapshot values, which spell the field the same way.
					codec := key == "page_checkpoint.go:encodeReadingDestination" || key == "page_checkpoint.go:decodeReadingDestination"
					side := key == "detail/request.go:ForSide" && nodePublicationText(x) == "plan.ReadingTarget = plan.ReadingTarget.WithSide(side)"
					if !codec && !side && !slices.Contains([]string{"reading_model.go", "reading_load.go", "page_state.go"}, name) {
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
			if method == "withTarget" && name != "reading_model.go" {
				bad = append(bad, "writes reading scope outside model")
			}
			if method == "newPage" && len(x.Args) > 2 && callName(x.Args[2]) == "pagekind.Compare" && key != "reading_load.go:newReadingPage" {
				bad = append(bad, "constructs comparison outside model")
			}
			switch key {
			case "cli_history_search.go:cliHistoryCommand":
				if strings.HasPrefix(call, "searchterm.") {
					bad = append(bad, "edits or serializes terms before command admission")
				}
				switch method {
				case "historyLocate", "checkAction":
					bad = append(bad, "duplicates history.find admission in the CLI adapter")
				case "Terms", "EditEffectiveTerms":
					bad = append(bad, "edits or serializes terms before command admission")
				}
			case "cli_ui_show.go:readCLIShow", "navigator_recent_typed.go:reopenComparison", "result_navigation.go:openMatchedFile":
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
	for _, group := range []string{"navigator", "sidebar", "cli"} {
		extra, err := filepath.Glob(filepath.Join(root, "internal", "feature", group, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		lists = append(lists, extra...)
	}
	lists = append(lists, filepath.Join(root, "internal", "filereading", "position.go"), filepath.Join(root, "internal", "feature", "body", "selection.go"), filepath.Join(root, "internal", "feature", "detail", "request.go"), filepath.Join(root, "internal", "feature", "detail", "read.go"))
	for _, path := range append(append(files, terms...), lists...) {
		name := filepath.Base(path)
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if dir := filepath.Base(filepath.Dir(path)); dir == "filereading" || dir == "searchterm" || dir == "files" || dir == "body" || dir == "detail" || dir == "history" || dir == "navigator" || dir == "sidebar" || dir == "cli" {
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
		{"object_history.go", `func objectHistory(){ _ = p.graph.Rows }`},
		{"object_ui.go", `func objectBody(){p.readingOnSide("old")}`},
		{"object_reading.go", `func fixedAddress(){fixedDiffAddress() }`},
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
		{"cli_ui_show.go", `func readCLIShow(){v.prepare();repo.ChangedPaths(ctx,c)}`},
		{"cli_ui_show.go", `func readCLIShow(){d.binding.Read();v.prepare();p.RequiresDiffLine();DiffRow();v.ValidateReading();reader.Read(ctx,repo,request)}`},
		{"cli_ui_show.go", `func readCLIShow(){d.binding.Read();v.prepare();p.RequiresDiffLine();DiffRow();v.ValidateReading();other.Read(ctx,repo,request)}`},
		{"navigator_recent_typed.go", `func reopenComparison(){load.prepare();a.fileReader().Read(ctx,repo,request)}`},
		{"navigator_recent_typed.go", `func reopenComparison(){load.prepare();reader.SelectMerge(ctx)}`},
		{"filereading/position.go", `func PlanPosition(){m.PlanReader()}`},
		{"filereading/position.go", `func DiffRow(){return 1}`},
		{"reading_target.go", `func planReadingPosition(){m.PlanReader()}`},
		{"reading_reuse.go", `func matchesReadingContent(){_ = s.Raw()}`},
		{"reading_model.go", `func keyForReading(){return saved}`},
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
