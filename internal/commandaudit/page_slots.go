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
	if !application(rel) {
		return
	}
	issue := func(text string) { r.Violations = append(r.Violations, "Page slot "+text+": "+rel) }
	const blameState = "internal/feature/blame/state.go:"
	const searchState = "internal/feature/search/state.go:"
	const detailSlot = "detail_slot.go:"
	const slots, history, detail = "page_slots.go:", "history_read_result.go:", "detail_read_result.go:"
	owners := map[string][]string{
		".installPreview":  {"body_pages.go:PublishBody", detail + "installDetailResult", "file_content.go:installFileContent", "reading_target.go:openPreparedReading", "reading_target.go:activateReadingTarget", "body_checkpoint.go:restoreReadingPreview"},
		".primary.park":    {slots + "awaitRestore", slots + "awaitList"},
		".primary.replace": nil,
		".primary.begin":   {slots + "beginPrimary"},
		".primary.stop":    {slots + "endPrimary"},
		".primary.drop":    {slots + "endPrimary"},
		".primary.clear":   {slots + "awaitRestore", slots + "clearPrimaryTarget"},
		".awaitList":       {history + "readRestoredHistory", "pages.go:prepareHistoryRefresh", "collaboration_index.go:openCollaborationLocation", "related_references.go:openRelatedReferences"},
		".beginPrimary":    {history + "beginHistoryRead", "page_restore_read.go:beginPageRestore"},
		".endPrimary":      {slots + "beginPrimary", history + "beginHistoryRead", "page_restore_read.go:beginPageRestore"},

		".detail.park":    {detailSlot + "parkDetail", detailSlot + "reopenFile", detailSlot + "retargetDetail", detailSlot + "dropDetailMode", "reading_transition.go:BeginTransition"},
		".detail.replace": {detailSlot + "retargetDetail"},
		".detail.begin":   {detail + "beginDetailRead"},
		".detail.stop":    {detail + "beginDetailRead"},
		".detail.drop":    nil,
		".detail.clear":   {detailSlot + "settleFile", detail + "installDetailResult", "detail_checkpoint.go:installResetDetail"},
		".retargetDetail": {"app.go:clearCommitDetailsState", detail + "installDetailResult", history + "installHistoryReading", history + "stopHistoryDetailReads", "history_selection_execution.go:applyHistorySelection", "history_selection_execution.go:applySelectedCommitState", "page_visits.go:applyVisit"},
		".settleFile":     {"filebody_result.go:installFileBodyResult"},
		".dropDetailMode": {"task_cancel_commands.go:cancelPageRead", "reading_transition.go:clearPending"},
		".reopenAt":       {history + "installHistoryReading", history + "installHistoryResult", "page_visits.go:applyVisit", "body_checkpoint.go:installFileReopen"},
		".dropReading":    {detail + "installDetailResult", detail + "installSnapshotDetailResult", history + "installHistoryResult", "file_reading_options.go:applyFileReadingOptions", "file_selection_execution.go:BeginFile", "history_location_execution.go:publishHistoryLocation", "body_checkpoint.go:restoreReadingPreview"},
		".reopenFile":     {detailSlot + "reopenAt", "external_pages.go:readExternalPage", "file_reading_options.go:applyFileReadingOptions", "history_location_execution.go:publishHistoryLocation", "locate.go:clearRestoreForLocatedCommit", "pages.go:refreshDetailPage", "working_comment_locations.go:openWorkingCommentLocation"},
	}
	writers := map[string][]string{
		".detail.shown":         {"detail_state.go:forgetDisplayedDetail", detail + "installDetailResult", "detail_requests.go:rememberDetail"},
		".detail.next.selected": {detail + "installDetailResult", "detail_requests.go:rememberDetail", detailSlot + "expectDetailSelection", detailSlot + "changeDetailSelection"},
		".detail.next.mode":     {detailSlot + "changeDetailSelection"},
		".detail.next.path":     {detail + "installDetailResult"},
		".detail.next.side":     {detail + "installDetailResult", "reading_transition.go:clearPending"},
		".detail.next.reading":  {detail + "installDetailResult", detailSlot + "reopenAt", detailSlot + "settleFile", detailSlot + "dropReading"},
	}
	// The wait underneath a slot changes only together with its target.
	steps := map[string][]string{
		"Park":  {slots + "park", blameState + "Awaiting", searchState + "Awaiting"},
		"Begin": {slots + "begin", blameState + "WithRead", searchState + "WithRead", "internal/feature/sidebar/reading.go:StartMembership"},
		"Stop":  {slots + "stop", blameState + "WithoutRead"},
		"Drop":  {slots + "drop", blameState + "WithoutRead"},
		"Clear": {blameState + "WithContent", searchState + "NotWaiting", searchState + "WithResults", "internal/feature/sidebar/reading.go:Invalidated", "internal/feature/sidebar/reading.go:Delivered"},
	}
	// These assign fields of other types: a menu request and match details.
	sameName := []string{"navigation_menus.go:newNavigationMenuPlan", "internal/feature/navigator/match.go:scoreTerms"}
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
				if step, change := steps[x.Sel.Name]; change && strings.HasSuffix(selectorText(x.X), ".wait") && !slices.Contains(step, where) {
					issue("changes outside its owner " + where + " " + text)
				}
				for call, allowed := range owners {
					if strings.HasSuffix(text, call) && !slices.Contains(allowed, where) {
						issue("changes outside its owner " + where + call)
					}
				}
			case *ast.UnaryExpr:
				if text := selectorText(x.X); x.Op == token.AND && (strings.HasSuffix(text, ".primaryReady") || strings.HasSuffix(text, ".primary") || strings.HasSuffix(text, ".detail") || strings.HasSuffix(text, ".slotWait") || strings.HasSuffix(text, ".wait")) {
					issue("escapes its owner " + where + " " + text)
				}
			case *ast.AssignStmt:
				for _, lhs := range x.Lhs {
					text := strings.ReplaceAll(selectorText(lhs), ".slotWait", "")
					if strings.HasSuffix(text, ".primaryReady") && where != slots+"markPrimaryReady" {
						issue("changes outside its owner " + where + " " + text)
					}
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
			"beginPrimary":     {"read := p.primaryJob.Seq", "p.primary.begin(next, read)", "p.primaryJob.Observe(func(err error)", "p.endPrimary(read)"},
			"beginHistoryRead": {"p.primaryJob.Seq == previous", "p.endPrimary(plan.generation)"},
			"beginSearchRead":  {"if plan.start(a, parent,", "p.search = p.search.WithRead(plan.generation)"},
			"beginPageRestore": {"p.primaryJob.Seq == previous", "p.endPrimary(plan.generation)"},
			"beginDetailRead":  {"plan.job.Seq == previous", "p.detail.begin(p.detail.next, plan.generation)", "p.detail.stop(plan.generation)"},
		}[fn.Name.Name] {
			if !strings.Contains(body, guard) {
				issue("read is not followed " + fn.Name.Name + ":" + guard)
			}
		}
	}
}
