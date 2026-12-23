package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func blameHostSource(r *Report, rel string, file *ast.File) {
	issue := func(reason string) { r.Violations = append(r.Violations, "Blame boundary "+reason+": "+rel) }
	if strings.HasPrefix(rel, "internal/blameread/") {
		for _, imp := range file.Imports {
			path := literal(imp.Path)
			if imp.Name != nil || path != "github.com/egoist/mygo/ui/editor" && path != "xggit/internal/gitread" {
				issue("domain imports UI or execution owner")
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if x.X != nil && nodePublicationText(x.X) == "editor" && x.Sel.Name != "Token" && x.Sel.Name != "LanguageFor" {
					issue("domain acquires native state")
				}
			case *ast.FuncDecl:
				if x.Name.IsExported() && (x.Name.Name != "Tokens" || !closedRendererAPI(x, map[string]string{"editor": "github.com/egoist/mygo/ui/editor", "gitread": "xggit/internal/gitread"}, [2][]string{{"string", "[]gitread.BlameLine"}, {"[][]editor.Token"}})) {
					issue("domain API changed")
				}
			}
			return true
		})
		return
	}
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	changes := map[string][]string{
		"Park":      {"blame_state.go:awaitBlame"},
		"Show":      {"blame_state.go:showBlame"},
		"Begin":     {"blame_result.go:beginBlameRead"},
		"Drop":      {"blame_result.go:beginBlameRead", "blame_result.go:publishBlameResult"},
		"Select":    {"restore.go:applyPageInputs", "result_selection.go:applyResultSelection", "history_location_execution.go:applyHistoryLocation"},
		"Scrolled":  {"blame_reading.go:captureBlameComponentPose"},
		"MoveTo":    {"page_list_reading.go:pageListTopPlan", "workspace_state.go:restorePageReading"},
		"Reveal":    {"blame_reading.go:requestBlameReveal"},
		"Delivered": {"blame_host.go:consumeBlameReport"},
	}
	reads := []string{"Restoring", "Reading", "Phase", "Shown", "Lines", "Row", "Selected", "SelectedLine", "RowOf", "GroupRow", "Position", "Version", "Delivery", "Document"}
	slotOwners := map[string][]string{
		"awaitBlame":   {"page_slots.go:awaitRestore"},
		"awaitRestore": {"catalog_activation_commands.go:applyCatalogActivation", "catalog_reload_commands.go:installCatalogReload", "catalog_source_execution.go:installCatalogSource", "fixed_file_commands.go:beginCachedFixedFileRestore", "navigation.go:applyVisit", "session.go:restoreSession", "undo_commands.go:resolveUndoReplay"},
	}
	for _, decl := range file.Decls {
		where := strings.TrimPrefix(rel, "internal/app/") + ":"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			where += fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				owners, protected := slotOwners[x.Sel.Name]
				if strings.HasSuffix(selectorText(x.X), ".blame") && !slices.Contains(reads, x.Sel.Name) {
					owners, protected = changes[x.Sel.Name], true
				}
				if protected && !slices.Contains(owners, where) {
					issue("content slot changes outside its owner " + where)
				}
			case *ast.AssignStmt:
				for _, lhs := range x.Lhs {
					text := selectorText(lhs)
					if where == "result_projection.go:resultProjection" && text == "v.blame" {
						continue // the cached identity of the shown rows
					}
					if strings.HasSuffix(text, ".blame") || strings.Contains(text, ".blame.") {
						issue("content slot changes outside its owner " + where)
					}
				}
			}
			return true
		})
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "publishBlameResult" && !blamePublicationAdmitted(fn) {
			issue("publication acts before its admission")
		}
	}
	for _, decl := range file.Decls {
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "blameList" {
				issue("Core retains native Blame list")
			}
			if ts, ok := n.(*ast.TypeSpec); ok && ts.Name.Name == "resultProjectionIdentity" {
				if st, ok := ts.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						t := nodePublicationText(field.Type)
						if strings.Contains(t, "ui.") || strings.Contains(t, "func(") {
							issue("result identity retains native candidate")
						}
					}
				}
			}
			return true
		})
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		required := map[string][]string{
			"blameFrameValid":    {"!a.closing", "a.current() == f.owner", "f.owner.current() == f.page", "f.guard.matches(a.liveOpenPageGuard(f.owner, f.page))", "f.document == resultProjectionToken(f.page)", "f.token == a.blameFrameToken(f.owner, f.page)"},
			"consumeBlameReport": {"report.Scene != f.scene", "report.DocumentID != f.document", "!a.blameFrameValid(f)", "action.Token != original", "f.requests[action.Key]", "a.ExecuteUICommand"},
			"blameReadCurrent":   {"plan.resources.binding == nil", "plan.generation == 0", "(plan.execution == nil) != (plan.task == nil)", "plan.execution == nil && !plan.next.Unverified", "plan.guard.matches(a.liveOpenPageGuard(plan.owner, p))", "sameReadRepository(p.repo, plan.repo)", "p.sourceRev == plan.next.Revision", "p.currentPath == plan.next.Path", "p.historyJob.seq == plan.generation", "a.commands.active == plan.execution", "a.commands.activeTask == plan.task", "a.taskBinding == plan.resources.binding"},
			"publishBlameResult": {"a.blameReadCurrent(plan) && (result.failure != nil || plan.page.blame.Reading(plan.generation))", "plan.next.Unverified && (result.repo == nil || result.repo.Identity() != plan.common)", "plan.page.showBlame(plan.next, result.content)", "plan.task.kernel.commit(plan.task.kernel.guard,"},
			"loadBlame":          {"e.lifecycle == nil", "p.captureBlameComponentPose()", "a.repositoryTaskResources", "a.beginBlameRead"},
			"beginBlameRead":     {`operation := "load-blame"`, `operation = "restore-page"`, "p.historyJob.seq == previous", "a.runTask", "a.publishBlameResult(plan, result)", "plan.generation, plan.task = p.historyJob.seq, p.historyJob.command", "p.blame.Begin(next, plan.generation)", "p.blame.Drop(plan.generation)"},
			"readBlame":          {"if next.Unverified", "Common: plan.common", "plan.repo.Blame(ctx, next.Revision, next.Path)"},
			"showBlame":          {"p.captureBlameComponentPose()"},
			"blameComponentPose": {"p.blameSource.owner != p", "p.blameSource.native.Read()", "report.Scene != p.blameSource.scene", "report.DocumentID != resultProjectionToken(p)", "report.ReadingVersion != p.blame.Version()", "validHistoryCoordinate", "delivery := p.blame.Delivery().Version; delivery != 0 && report.DeliveryConsumed != delivery"},
		}
		for _, guard := range required[fn.Name.Name] {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("source or lifecycle guard missing " + fn.Name.Name)
			}
		}
		if fn.Name.Name == "consumeBlameReport" || fn.Name.Name == "blameView" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					name := callName(call.Fun)
					for _, blocked := range []string{"ui.Table", "ui.Button", "ui.ButtonBase", "ui.NewList", "showBlame", "p.showBlame", "f.page.showBlame", "a.beginBlameRead", "a.loadBlame", "a.publishReadModel"} {
						if name == blocked {
							issue("host renders or writes business state")
						}
					}
				}
				return true
			})
		}
	}
}

// The first statements must settle whether the result still belongs to the page.
func blamePublicationAdmitted(fn *ast.FuncDecl) bool {
	if fn.Body == nil || len(fn.Body.List) < 3 {
		return false
	}
	failed, ok := fn.Body.List[0].(*ast.IfStmt)
	current, ok2 := fn.Body.List[1].(*ast.AssignStmt)
	reject, ok3 := fn.Body.List[2].(*ast.IfStmt)
	return ok && ok2 && ok3 && nodePublicationText(failed.Cond) == "result.failure != nil && plan.next.Unverified" &&
		nodePublicationText(current) == "current := a.blameReadCurrent(plan) && (result.failure != nil || plan.page.blame.Reading(plan.generation))" &&
		nodePublicationText(reject.Cond) == "!current || plan.next.Unverified && (result.repo == nil || result.repo.Identity() != plan.common)"
}

// selectorText is the text of an expression without parentheses around any part
// of its path, so that they cannot hide what it names.
func selectorText(x ast.Expr) string {
	x = ast.Unparen(x)
	if sel, ok := x.(*ast.SelectorExpr); ok {
		return selectorText(sel.X) + "." + sel.Sel.Name
	}
	if star, ok := x.(*ast.StarExpr); ok {
		return selectorText(star.X)
	}
	return nodePublicationText(x)
}
