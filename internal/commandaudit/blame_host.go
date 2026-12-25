package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func blameHostSource(r *Report, rel string, file *ast.File) {
	issue := func(reason string) { r.Violations = append(r.Violations, "Blame boundary "+reason+": "+rel) }
	if !application(rel) {
		return
	}
	if rel == blameContentFile {
		blameReaderSource(issue, file)
	}
	// What a page shows changes only by keeping what one of these methods made
	// of it. checkFeatureControllers judges who may call them. SetState and
	// SetColumns serve the commands of a feature, and nothing here calls them.
	changes := map[string][]string{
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
	}
	slotOwners := map[string][]string{
		"awaitBlame":   {"page_slots.go:awaitRestore"},
		"awaitRestore": {"catalog_activation_commands.go:applyCatalogActivation", "catalog_reload_commands.go:installCatalogReload", "catalog_source_execution.go:installCatalogSource", "fixed_file_commands.go:beginCachedFixedFileRestore", "page_visits.go:applyVisit", "session.go:restoreSession", "undo_commands.go:resolveUndoReplay"},
	}
	for _, decl := range file.Decls {
		where := strings.TrimPrefix(rel, "internal/app/") + ":"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			where += fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if strings.HasPrefix(rel, "internal/app/") && (x.Sel.Name == "SetState" || x.Sel.Name == "SetColumns") {
					issue("commands of a feature change its page, the application does not " + where)
				}
				owners, protected := slotOwners[x.Sel.Name]
				if protected && !slices.Contains(owners, where) {
					issue("content slot changes outside its owner " + where)
				}
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					text := selectorText(lhs)
					if strings.HasSuffix(text, ".blame") && len(x.Lhs) == len(x.Rhs) && x.Tok == token.ASSIGN {
						made := ast.Unparen(x.Rhs[i])
						if call, ok := made.(*ast.CallExpr); ok {
							made = call.Fun
						}
						if slices.Contains(changes[where], selectorText(made)) {
							continue
						}
					}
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
			"blameFrameValid":    {"!a.closing", "a.current() == f.owner", "f.owner.current() == f.page", "f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page))", "f.drawn.Document == resultProjectionToken(f.page)", "f.token == a.blameFrameToken(f.owner, f.page)"},
			"consumeBlameReport": {"scene := f.drawn.Values.Scene", "report.Scene != scene", "report.DocumentID != f.drawn.Document", "!a.blameFrameValid(f)", "action.Scene != scene", "action.DocumentID != f.drawn.Document", "action.Token != original", "blame.Order(f.drawn, f.model, f.actions, action)", "a.runBlameAction(f, order, action.Source)"},
			"runBlameAction":     {"args.Repository, args.Page = f.owner.repo.Identity(), f.page.id", "a.ExecuteUICommand"},
			"loadBlame":          {"lifecycleOf(e) == nil", "p.captureBlameComponentPose()", "a.repositoryTaskResources", "a.beginBlameRead"},
			"beginBlameRead":     {`operation := "load-blame"`, `operation = "restore-page"`, "a.publishBlameResult(plan, result)", "plan.resources = resources", "if !plan.start(a, parent, next.Location, operation,", "p.blame = p.blame.WithRead(next, plan.generation)", "p.blame = p.blame.WithoutRead(plan.generation)", "blame.Read(ctx, plan.repo, plan.common, plan.next)"},
			"showBlame":          {"p.captureBlameComponentPose()"},
			"blameComponentPose": {"p.blameSource.owner != p", "p.blameSource.native.Read()", "report.Scene != p.blameSource.scene", "report.DocumentID != resultProjectionToken(p)", "report.ReadingVersion != p.blame.Version()", "viewstate.ValidCoordinate", "delivery := p.blame.Delivery().Version; delivery != 0 && report.DeliveryConsumed != delivery"},
		}
		for _, guard := range required[fn.Name.Name] {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("source or lifecycle guard missing " + fn.Name.Name)
			}
		}
		if fn.Name.Name == "consumeBlameReport" || fn.Name.Name == "runBlameAction" || fn.Name.Name == "blameView" {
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

const blameContentFile = "internal/feature/blame/content.go"

// blameReaderSource keeps a saved page from being read out of a repository that
// is not the one it was saved for, and the highlighter from more than tokens.
func blameReaderSource(issue func(string), file *ast.File) {
	read := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "Read" {
			continue
		}
		read = true
		for _, guard := range []string{"if target.Unverified", "Common: common", "Location: target.Location", "repo.Blame(ctx, target.Revision, target.Path)"} {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("source or lifecycle guard missing Read")
			}
		}
	}
	if !read {
		issue("source or lifecycle guard missing Read")
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && nodePublicationText(sel.X) == "editor" && sel.Sel.Name != "Token" && sel.Sel.Name != "LanguageFor" {
			issue("content acquires native state")
		}
		return true
	})
}

// The first statements must settle whether the result still belongs to the page.
func blamePublicationAdmitted(fn *ast.FuncDecl) bool {
	if fn.Body == nil || len(fn.Body.List) < 4 {
		return false
	}
	names, ok0 := fn.Body.List[0].(*ast.AssignStmt)
	failed, ok := fn.Body.List[1].(*ast.IfStmt)
	current, ok2 := fn.Body.List[2].(*ast.AssignStmt)
	reject, ok3 := fn.Body.List[3].(*ast.IfStmt)
	return ok0 && ok && ok2 && ok3 && nodePublicationText(names) == "p, restoring := plan.page, plan.next.Unverified" && nodePublicationText(failed.Cond) == "result.failure != nil && restoring" &&
		nodePublicationText(current) == "current := a.blameReadCurrent(plan) && (result.failure != nil || p.blame.Reading(plan.generation))" &&
		nodePublicationText(reject.Cond) == "!current || restoring && (result.repo == nil || result.repo.Identity() != plan.common)"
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
