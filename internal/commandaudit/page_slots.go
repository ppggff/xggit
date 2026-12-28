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
	const waiting = "internal/feature/pages/slot.go:"
	const slots, history, detail = "page_slots.go:", "history_read_result.go:", "detail_read_result.go:"
	owners := map[string][]string{
		".installPreview":          {"body_pages.go:PublishBody", detail + "installDetailResult", "file_content.go:installFileContent", "reading_target.go:openPreparedReading", "reading_target.go:activateReadingTarget", "body_checkpoint.go:restoreReadingPreview"},
		".primary.Stop":            nil,
		".primary.Finish":          {"page_slots.go:endPrimary"},
		".primary.Start":           {"page_slots.go:beginPrimary"},
		".primary.Drop":            nil,
		".primary.Begin":           nil,
		".primary.ResetForRestore": {"page_slots.go:awaitRestore"},
		".primary.Replace":         nil,
		".primary.Clear":           {"page_slots.go:clearPrimaryTarget"},
		".primary.Park":            {"page_slots.go:awaitRestore", "page_slots.go:awaitList"},
		".primary.park":            nil,
		".primary.replace":         nil,
		".primary.begin":           nil,
		".primary.stop":            nil,
		".primary.drop":            nil,
		".primary.clear":           nil,
		".detail.Stop":             {"detail_read_result.go:beginDetailRead"},
		".detail.SettleFile":       {"filebody_result.go:installFileBodyResult"},
		".detail.KeepPath":         {"detail_read_result.go:installDetailResult"},
		".detail.Drop":             nil,
		".detail.DropMode":         {"reading_transition.go:clearPending", "task_cancel_commands.go:cancelPageRead"},
		".detail.Begin":            {"detail_read_result.go:beginDetailRead"},
		".detail.DropReading":      {"body_checkpoint.go:restoreReadingPreview", "detail_read_result.go:installDetailResult", "detail_read_result.go:installSnapshotDetailResult", "file_reading_options.go:applyFileReadingOptions", "file_selection_execution.go:BeginFile", "history_location_execution.go:publishHistoryLocation", "history_read_result.go:installHistoryResult"},
		".detail.ReopenFile":       {"external_pages.go:readExternalPage", "file_reading_options.go:applyFileReadingOptions", "history_location_execution.go:publishHistoryLocation", "locate.go:clearRestoreForLocatedCommit", "pages.go:refreshDetailPage", "working_comment_locations.go:openWorkingCommentLocation"},
		".detail.Replace":          nil,
		".detail.ClearSide":        {"detail_read_result.go:installDetailResult", "reading_transition.go:clearPending"},
		".detail.Clear":            {"detail_checkpoint.go:installResetDetail", "detail_read_result.go:installDetailResult"},
		".detail.Retarget":         {"app.go:clearCommitDetailsState", "detail_read_result.go:installDetailResult", "history_read_result.go:installHistoryReading", "history_read_result.go:stopHistoryDetailReads", "history_selection_execution.go:applyHistorySelection", "history_selection_execution.go:applySelectedCommitState", "page_visits.go:applyVisit"},
		".detail.KeepReading":      {"detail_read_result.go:installDetailResult"},
		".detail.ChangeSelection":  {"history_selection_execution.go:applyHistorySelection"},
		".detail.ReopenAt":         {"detail_slot.go:reopenAt"},
		".detail.ExpectSelection":  {"catalog_source_execution.go:installCatalogSource", "comparison_pages.go:ShowConfigured", "detail_read_result.go:installDetailResult", "detail_requests.go:rememberDetail"},
		".detail.Park":             {"comparison_pages.go:showDetails", "comparison_pages.go:ShowConfigured", "page_slots.go:awaitRestore", "reading_transition.go:BeginTransition"},
		".detail.park":             nil,
		".detail.replace":          nil,
		".detail.begin":            nil,
		".detail.stop":             nil,
		".detail.drop":             nil,
		".detail.clear":            nil,
		".awaitList":               {history + "readRestoredHistory", "pages.go:prepareHistoryRefresh", "collaboration_index.go:openCollaborationLocation", "related_references.go:openRelatedReferences"},
		".beginPrimary":            {history + "beginHistoryRead", "page_restore_read.go:beginPageRestore"},
		".endPrimary":              {slots + "beginPrimary", history + "beginHistoryRead", "page_restore_read.go:beginPageRestore"},
		".reopenAt":                {history + "installHistoryReading", history + "installHistoryResult", "page_visits.go:applyVisit", "body_checkpoint.go:installFileReopen"},
		".retargetDetail":          nil, ".settleFile": nil, ".dropDetailMode": nil, ".dropReading": nil, ".reopenFile": nil,
		".parkDetail": nil, ".expectDetailSelection": nil, ".changeDetailSelection": nil,
	}
	writers := map[string][]string{
		".detail.shown": {"detail_state.go:forgetDisplayedDetail", detail + "installDetailResult", "detail_requests.go:rememberDetail"},
	}
	// The wait underneath a slot changes only together with its target.
	steps := map[string][]string{
		"Park":  {waiting + "park", blameState + "Awaiting", searchState + "Awaiting"},
		"Begin": {waiting + "begin", blameState + "WithRead", searchState + "WithRead", "internal/feature/sidebar/reading.go:StartMembership"},
		"Stop":  {waiting + "stop", blameState + "WithoutRead"},
		"Drop":  {waiting + "drop", blameState + "WithoutRead"},
		"Clear": {blameState + "WithContent", searchState + "NotWaiting", searchState + "WithResults", "internal/feature/sidebar/reading.go:Invalidated", "internal/feature/sidebar/reading.go:Delivered"},
	}
	// These assign fields of other types: a menu request and match details.
	sameName := []string{"navigation_menus.go:newNavigationMenuPlan", "internal/feature/navigator/match.go:scoreTerms"}
	for _, decl := range file.Decls {
		where := strings.TrimPrefix(rel, "internal/app/") + ":"
		fn, _ := decl.(*ast.FuncDecl)
		if fn != nil {
			where += fn.Name.Name
			if fn.Name.Name == "installPendingDetail" && (where != "detail_slot.go:installPendingDetail" || fn.Body == nil || len(fn.Body.List) != 1 || nodePublicationText(fn.Body.List[0]) != "p.detail.PendingDetail = next") {
				issue("installation outside detail owner " + where)
			}

		}
		ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if x.Sel.Name == "installPendingDetail" {
					call, ok := stack[len(stack)-1].(*ast.CallExpr)
					if !ok || call.Fun != x || len(call.Args) != 1 || !sameDetailTransition(x.X, call.Args[0], where, owners) {
						issue("installation outside detail owner " + where)
					}
				}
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
				if text := selectorText(x.X); x.Op == token.AND && (strings.HasSuffix(text, ".primaryReady") || strings.HasSuffix(text, ".primary") || strings.HasSuffix(text, ".detail") || strings.HasSuffix(text, ".slotWait") || strings.HasSuffix(text, ".PendingDetail") || strings.HasSuffix(text, ".wait")) {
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
					if slotReplacement(x, text, where, owners) {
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
			"beginPrimary":     {"read := p.primaryJob.Seq", "p.primary.Start(next, read, p.primaryJob.Busy, next.saved != nil)", "p.primaryJob.Observe(func(err error)", "p.endPrimary(read)"},
			"beginHistoryRead": {"p.primaryJob.Seq == previous", "p.endPrimary(plan.generation)"},
			"beginSearchRead":  {"if plan.start(a, parent,", "p.search = p.search.WithRead(plan.generation)"},
			"beginPageRestore": {"p.primaryJob.Seq == previous", "p.endPrimary(plan.generation)"},
			"beginDetailRead":  {"plan.job.Seq == previous", "p.detail.Begin(p.detail.Next(), plan.generation)", "p.detail.Stop(plan.generation)"},
		}[fn.Name.Name] {
			if !strings.Contains(body, guard) {
				issue("read is not followed " + fn.Name.Name + ":" + guard)
			}
		}
	}
}

func slotReplacement(x *ast.AssignStmt, text, where string, owners map[string][]string) bool {
	if len(x.Lhs) == 0 || selectorText(x.Lhs[0]) != text || x.Tok != token.ASSIGN || len(x.Rhs) != 1 {
		return false
	}
	var kind string
	switch {
	case strings.HasSuffix(text, ".primary"):
		kind = ".primary."
	case strings.HasSuffix(text, ".detail.PendingDetail"):
		return where == "detail_slot.go:installPendingDetail" && nodePublicationText(x) == "p.detail.PendingDetail = next"
	default:
		return false
	}
	call, ok := x.Rhs[0].(*ast.CallExpr)
	if !ok {
		return false
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selectorText(method.X) != text || !slices.Contains(owners[kind+method.Sel.Name], where) {
		return false
	}
	if method.Sel.Name == "Start" || method.Sel.Name == "ResetForRestore" {
		return len(x.Lhs) == 2
	}
	return len(x.Lhs) == 1
}

func sameDetailTransition(receiver, value ast.Expr, where string, owners map[string][]string) bool {
	call, ok := ast.Unparen(value).(*ast.CallExpr)
	if !ok {
		return false
	}
	method, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	return ok && selectorText(method.X) == selectorText(receiver)+".detail" && slices.Contains(owners[".detail."+method.Sel.Name], where)
}
