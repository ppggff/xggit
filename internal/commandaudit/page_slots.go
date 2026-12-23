package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// The waiting halves of a page's primary and detail slots decide which read may
// publish and what a restart resumes, so every writer is listed.
func pageSlotSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	issue := func(text string) { r.Violations = append(r.Violations, "Page slot "+text+": "+rel) }
	const slots, history, detail, search = "page_slots.go:", "history_read_result.go:", "detail_read_result.go:", "search_read_result.go:"
	owners := map[string][]string{
		".primary.park":    {slots + "awaitRestore", slots + "awaitList"},
		".primary.replace": nil,
		".primary.begin":   {slots + "beginPrimary"},
		".primary.stop":    {slots + "endPrimary"},
		".primary.drop":    {slots + "endPrimary"},
		".primary.clear":   {slots + "awaitRestore", history + "prepareHistoryRead", history + "installHistoryResult", "page_restore_read.go:installRestoredPageRead", "history_location_execution.go:publishHistoryLocation", "locate.go:clearRestoreForLocatedCommit", search + "installSearchResult"},
		".awaitList":       {search + "readRestoredSearch", history + "readRestoredHistory", "pages.go:prepareHistoryRefresh", "collaboration_index.go:openCollaborationLocation", "related_references.go:openRelatedReferences"},
		".beginPrimary":    {search + "beginSearchRead", history + "beginHistoryRead", "page_restore_read.go:beginPageRestore"},
		".endPrimary":      {slots + "beginPrimary", search + "beginSearchRead", history + "beginHistoryRead", "page_restore_read.go:beginPageRestore"},

		".detail.park":    {slots + "awaitRestore", slots + "reopenFile", slots + "retargetDetail", slots + "dropDetailMode", "comparison_inspection.go:applyComparisonInspection", "reading_configuration.go:applyReadingConfiguration", "reading_transition.go:applyReadingTransition"},
		".detail.replace": {slots + "retargetDetail"},
		".detail.begin":   {detail + "beginDetailRead"},
		".detail.stop":    {detail + "beginDetailRead"},
		".detail.drop":    nil,
		".detail.clear":   {slots + "settleFile", detail + "installDetailResult", "restore.go:applyPageInputs"},
		".retargetDetail": {"app.go:clearCommitDetailsState", detail + "installDetailResult", history + "installHistoryReading", history + "stopHistoryDetailReads", "history_selection_execution.go:applyHistorySelection", "history_selection_execution.go:applySelectedCommitState", "navigation.go:applyVisit"},
		".settleFile":     {"filebody_result.go:installFileBodyResult"},
		".dropDetailMode": {"export.go:cancelPageRead", "reading_transition.go:clearPending"},
		".reopenAt":       {history + "installHistoryReading", history + "installHistoryResult", "navigation.go:applyVisit", "restore.go:applyPageInputs"},
		".dropReading":    {detail + "installDetailResult", detail + "installSnapshotDetailResult", history + "installHistoryResult", "file_reading_options.go:applyFileReadingOptions", "file_selection_execution.go:applyFileSelection", "history_location_execution.go:publishHistoryLocation", "restore.go:restoreReadingPreview"},
		".reopenFile":     {slots + "reopenAt", "external_observation.go:readExternalPage", "file_reading_options.go:applyFileReadingOptions", "history_location_execution.go:publishHistoryLocation", "locate.go:clearRestoreForLocatedCommit", "pages.go:refreshPage", "working_comment_locations.go:openWorkingCommentLocation"},
	}
	writers := map[string][]string{
		".detail.shown":         {"app.go:clearCommitDetailsState", detail + "installDetailResult", "detail_state.go:rememberDetail"},
		".detail.next.selected": {detail + "installDetailResult", "detail_state.go:rememberDetail", "history_selection_execution.go:applyHistorySelection", "catalog_source_execution.go:installCatalogSource", "reading_configuration.go:applyReadingConfiguration"},
		".detail.next.mode":     {"history_selection_execution.go:applyHistorySelection"},
		".detail.next.path":     {detail + "installDetailResult"},
		".detail.next.side":     {detail + "installDetailResult", "reading_transition.go:clearPending"},
		".detail.next.reading":  {detail + "installDetailResult", slots + "reopenAt", slots + "settleFile", slots + "dropReading"},
	}
	// The wait underneath a slot changes only together with its target.
	steps := map[string]string{"Park": "park", "Begin": "begin", "Stop": "stop", "Drop": "drop", "Clear": ""}
	// These assign fields of other types: a menu request, diagnostic entries and
	// match details.
	sameName := []string{"navigation_menus.go:newNavigationMenuPlan", "diagnostic_detail.go:resolveDiagnosticDetail", "log_console_commands.go:installDiagnosticConsole", "log_maintenance_commands.go:installDiagnosticMaintenance", "log_presentation.go:restoreLogView", "navigator_match.go:scoreTerms"}
	for _, decl := range file.Decls {
		where := strings.TrimPrefix(rel, "internal/app/") + ":"
		fn, _ := decl.(*ast.FuncDecl)
		if fn != nil {
			where += fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				text := strings.ReplaceAll(selectorText(x), ".slotWait", "")
				if step, change := steps[x.Sel.Name]; change && strings.HasSuffix(selectorText(x.X), ".wait") && where != slots+step {
					issue("changes outside its owner " + where + " " + text)
				}
				for call, allowed := range owners {
					if strings.HasSuffix(text, call) && !slices.Contains(allowed, where) {
						issue("changes outside its owner " + where + call)
					}
				}
			case *ast.UnaryExpr:
				if text := selectorText(x.X); x.Op == token.AND && (strings.HasSuffix(text, ".primary") || strings.HasSuffix(text, ".detail") || strings.HasSuffix(text, ".slotWait") || strings.HasSuffix(text, ".wait") || strings.HasSuffix(text, ".blame")) {
					issue("escapes its owner " + where + " " + text)
				}
			case *ast.AssignStmt:
				for _, lhs := range x.Lhs {
					text := strings.ReplaceAll(selectorText(lhs), ".slotWait", "")
					if slices.Contains(sameName, where) {
						continue
					}
					for _, slot := range []string{".primary", ".detail"} {
						field := strings.LastIndex(text, slot+".")
						if field < 0 && !strings.HasSuffix(text, slot) {
							continue
						}
						if field < 0 || !slices.Contains(writers[text[field:]], where) {
							issue("changes outside its owner " + where + " " + text)
						}
					}
				}
			}
			return true
		})
		if fn == nil {
			continue
		}
		body := nodePublicationText(fn.Body)
		for _, guard := range map[string][]string{
			"beginPrimary":     {"read := p.historyJob.seq", "p.primary.begin(next, read)", "p.historyJob.onResult = func(err error)", "p.endPrimary(read)"},
			"beginHistoryRead": {"p.historyJob.seq == previous", "p.endPrimary(plan.generation)"},
			"beginSearchRead":  {"p.historyJob.seq == previous", "p.endPrimary(plan.generation)"},
			"beginPageRestore": {"p.historyJob.seq == previous", "p.endPrimary(plan.generation)"},
			"beginDetailRead":  {"plan.job.seq == previous", "p.detail.begin(p.detail.next, plan.generation)", "p.detail.stop(plan.generation)"},
		}[fn.Name.Name] {
			if !strings.Contains(body, guard) {
				issue("read is not followed " + fn.Name.Name + ":" + guard)
			}
		}
	}
}
