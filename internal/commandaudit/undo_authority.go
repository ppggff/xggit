package commandaudit

import (
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

var undoExecutionFunctions = []string{"resolveUndoReplay", "undoReplayGuard", "newUndoReplayExecution", "undoReplayTaskGuard", "prepareUndoMove", "persistUndoPublication", "applyUndoReplay", "prepareUndoHistoryPublication", "installUndoHistoryState", "persistUndoFavorite"}
var retiredUndoFunctions = []string{"replayUndo", "finishFilterReplay", "replayReferenceScope", "publishUndoReplay", "pendingUndoCheckpoint", "checkpointPage"}

// Only explicit execution owners can retain inverse intent or its publishers.
// Shared UI/application coupling is still tracked separately by phase H.
func undoAuthorityOwner(rel, name string) bool {
	if rel == "internal/app/undo_commands.go" {
		return name == "undoOf" || slices.Contains(undoExecutionFunctions, name)
	}
	switch rel {
	case "internal/app/command_routes.go":
		return name == "buildFormalCommandRoutes"
	case "internal/app/task_guard.go":
		return name == "typedTaskGuard"
	case "internal/app/history_read_result.go":
		return name == "publishCommandHistoryResult"
	}
	return false
}

func undoSource(r *Report, rel string, file *ast.File) {
	pairedPreferenceSource(r, rel, file)
	preparedInstallSource(r, rel, file)
	undoStagingSource(r, rel, file)
	if strings.HasPrefix(rel, "internal/sessionstate/") {
		for _, imp := range file.Imports {
			path := literal(imp.Path)
			if appsource.Owns(path) || strings.HasPrefix(path, "github.com/egoist/mygo") {
				r.Violations = append(r.Violations, "snapshot storage imports application/UI authority: "+rel)
			}
		}
	}
	if !application(rel) {
		return
	}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok {
			allowed := map[ast.Node]bool{}
			if gen.Tok == token.TYPE {
				for _, spec := range gen.Specs {
					typ, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					owned := rel == "internal/app/undo_commands.go" && typ.Name.Name == "undoReplayIntent"
					if owned {
						allowed[typ.Name] = true
					}
					if st, ok := typ.Type.(*ast.StructType); ok {
						for _, field := range st.Fields.List {
							for _, name := range field.Names {
								if owned && ast.IsExported(name.Name) {
									r.Violations = append(r.Violations, "inverse intent exposes state: "+rel)
								}
								if rel == "internal/app/undo.go" && typ.Name.Name == "undoHistory" && name.Name == "current" {
									ast.Inspect(field.Type, func(n ast.Node) bool {
										if id, ok := n.(*ast.Ident); ok && id.Name == "undoReplayIntent" {
											allowed[id] = true
										}
										return true
									})
								}
							}
						}
					}
				}
			}
			ast.Inspect(gen, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && (id.Name == "undoReplayIntent" && !allowed[id] || id.Name == "undoFilterCheckpoint") {
					r.Violations = append(r.Violations, "declaration leaks inverse authority or retired checkpoint: "+rel)
				}
				if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(undoExecutionFunctions, sel.Sel.Name) {
					r.Violations = append(r.Violations, "global captures inverse authority: "+rel)
				}
				return true
			})
			continue
		}
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		name := fn.Name.Name
		key := rel + ":" + name
		if slices.Contains(retiredUndoFunctions, name) {
			r.Violations = append(r.Violations, "retired inverse declaration: "+key)
		}
		ui := false
		ast.Inspect(fn.Type, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains([]string{"Context", "Menu", "InputEvent"}, sel.Sel.Name) {
				ui = true
			}
			return true
		})
		if ui && slices.Contains(undoExecutionFunctions, name) {
			r.Violations = append(r.Violations, "inverse publisher has UI signature: "+key)
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "undoReplayIntent" && (!undoAuthorityOwner(rel, name) || ui) {
				r.Violations = append(r.Violations, "UI/helper/restore retains inverse intent: "+key)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {

				if slices.Contains([]string{"PreparePairedSnapshot", "RecoverPairedSnapshot", "ClearPairedSnapshot", "HasPairedSnapshot", "writePreferenceData"}, sel.Sel.Name) {
					allowed := rel == "internal/app/paired_preferences.go" && (name == "preparePairedPreferenceSnapshot" && sel.Sel.Name == "HasPairedSnapshot" || name == "writePairedPreferenceSnapshot" && slices.Contains([]string{"PreparePairedSnapshot", "ClearPairedSnapshot", "writePreferenceData"}, sel.Sel.Name)) || rel == "internal/app/workspace_state.go" && name == "loadWorkspace" && slices.Contains([]string{"HasPairedSnapshot", "RecoverPairedSnapshot", "ClearPairedSnapshot"}, sel.Sel.Name) || rel == "internal/app/workspace_state.go" && name == "checkpoint" && sel.Sel.Name == "ClearPairedSnapshot" || rel == "internal/app/app.go" && name == "persistPrefs" && slices.Contains([]string{"HasPairedSnapshot", "writePreferenceData"}, sel.Sel.Name)
					if !allowed || ui {
						r.Violations = append(r.Violations, "UI/helper/restore captures paired snapshot writer: "+key)
					}
				}
				if slices.Contains(retiredUndoFunctions, sel.Sel.Name) || sel.Sel.Name == "undoDone" {
					r.Violations = append(r.Violations, "retired inverse callback or replay: "+key)
				}
				if slices.Contains(undoExecutionFunctions, sel.Sel.Name) && (!undoAuthorityOwner(rel, name) || ui) {
					r.Violations = append(r.Violations, "UI/helper/restore captures inverse publisher: "+key)
				}
			}
			if name == "applyUICommand" || name == "executeNavigator" {
				if c, ok := n.(*ast.CaseClause); ok {
					for _, expr := range c.List {
						if slices.Contains([]string{"history.undo", "history.redo", "undo", "redo"}, literal(expr)) {
							r.Violations = append(r.Violations, "inverse reentered retired dispatcher: "+key)
						}
					}
				}
			}
			if rel == "internal/app/undo_commands.go" && name == "undoState" {
				if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(append(slices.Clone(undoExecutionFunctions), "invokeCommand", "ExecuteUICommand", "userOperation", "checkpoint", "save", "persistPrefs", "historyOwnerGuard", "runTask"), sel.Sel.Name) {
					r.Violations = append(r.Violations, "inverse query invokes business execution: "+key)
				}
				check := func(expr ast.Expr) {
					switch v := expr.(type) {
					case *ast.SelectorExpr:
						base, ok := v.X.(*ast.Ident)
						if !ok || base.Name != "v" || v.Sel.Name != "Token" {
							r.Violations = append(r.Violations, "inverse query writes business state: "+key)
						}
					case *ast.IndexExpr, *ast.StarExpr:
						r.Violations = append(r.Violations, "inverse query writes shared storage: "+key)
					}
				}
				if assign, ok := n.(*ast.AssignStmt); ok {
					for _, left := range assign.Lhs {
						check(left)
					}
				}
				if inc, ok := n.(*ast.IncDecStmt); ok {
					check(inc.X)
				}
			}
			return true
		})
	}
}

// Actual forward payloads are staged only inside the original non-failing
// publication swap. Only the receipt consumer and detached pair candidate may
// insert a payload; neither an ambient App helper nor a restore may do so.
func undoStagingSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	for _, decl := range file.Decls {
		name := ""
		allowed := map[*ast.Ident]bool{}
		if f, ok := decl.(*ast.FuncDecl); ok {
			name = f.Name.Name
			allowed[f.Name] = rel == "internal/app/undo_receipts.go"
			if rel+":"+name == "internal/app/favorites_host.go:Save" {
				allowReturnedStaging(f, allowed)
			}
			switch rel + ":" + name {
			case "internal/app/history_read_result.go:publishCommandHistoryResult", "internal/app/workspace_commands.go:applyWorkspace":
				ast.Inspect(f.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok || len(call.Args) != 3 {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					swap, literal := call.Args[2].(*ast.FuncLit)
					if !ok || sel.Sel.Name != "Commit" || !literal {
						return true
					}
					ast.Inspect(swap.Body, func(child ast.Node) bool {
						switch c := child.(type) {
						case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt:
							return false
						case *ast.CallExpr:
							if stage, ok := c.Fun.(*ast.Ident); ok && stage.Name == "stageUndo" && len(c.Args) > 0 && nodePublicationText(c.Args[0]) == "e" {
								allowed[stage] = true
							}
						}
						return true
					})
					return true
				})
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && (id.Name == "appliedHistoryFilter" || id.Name == "appliedFilterUndo") {
				r.Violations = append(r.Violations, "retired history inverse fallback: "+rel+":"+name)
			}
			if id, ok := n.(*ast.Ident); ok && id.Name == "stageUndo" && !allowed[id] {
				r.Violations = append(r.Violations, "inverse staging escaped original publication swap: "+rel+":"+name)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if sel.Sel.Name == "pushUndo" && !(rel == "internal/app/undo_receipts.go" && name == "consumeUndoReceipt" || rel == "internal/app/favorites_host.go" && name == "saveFavorites") {
					r.Violations = append(r.Violations, "inverse stack insert bypasses receipt consumer: "+rel+":"+name)
				}
			}
			return true
		})
	}
}

// The host of the favorites hands the feature one closure that installs what it
// saved. The inverse is staged there; preparedInstallSource keeps the closure
// inside the publication.
func allowReturnedStaging(f *ast.FuncDecl, allowed map[*ast.Ident]bool) {
	for _, stmt := range f.Body.List {
		ret, ok := stmt.(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 2 {
			continue
		}
		install, ok := ret.Results[0].(*ast.FuncLit)
		if !ok {
			continue
		}
		ast.Inspect(install.Body, func(n ast.Node) bool {
			switch c := n.(type) {
			case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt:
				return false
			case *ast.CallExpr:
				if stage, ok := c.Fun.(*ast.Ident); ok && stage.Name == "stageUndo" && len(c.Args) > 0 && nodePublicationText(c.Args[0]) == "e" {
					allowed[stage] = true
				}
			}
			return true
		})
	}
}

// What Save of these features returns shows a change that is already on disk.
// It runs once, as a statement of the publication that reports the change.
func preparedInstallSource(r *Report, rel string, file *ast.File) {
	dir := path.Dir(rel)
	if dir != "internal/feature/favorites" && dir != "internal/feature/search" {
		return
	}
	issue := func() {
		r.Violations = append(r.Violations, "saved change installed outside its publication: "+rel)
	}
	for _, decl := range file.Decls {
		// What a page of results keeps in the workspace file changes nothing.
		savesPlace := dir == "internal/feature/search" && slices.Contains([]string{"saved.go", "state.go"}, path.Base(rel))
		receiver := ""
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil && len(fn.Recv.List[0].Names) == 1 {
			receiver = fn.Recv.List[0].Names[0].Name
		}
		savesPlace = savesPlace && receiver != "" && slices.Contains([]string{"State", "Panel"}, strings.TrimPrefix(nodePublicationText(decl.(*ast.FuncDecl).Recv.List[0].Type), "*"))
		allowed := map[ast.Node]bool{}
		installs := 0
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.AssignStmt:
				if len(v.Lhs) == 2 && len(v.Rhs) == 1 && nodePublicationText(v.Lhs[0]) == "install" && v.Tok == token.DEFINE {
					if call, ok := v.Rhs[0].(*ast.CallExpr); ok && nodePublicationText(call.Fun) == "h.Save" {
						allowed[v.Lhs[0]], allowed[call.Fun] = true, true
						installs++
					}
				}
			case *ast.CallExpr:
				swap, ok := publicationSwap(v)
				if !ok {
					return true
				}
				for _, stmt := range swap.Body.List {
					if s, ok := stmt.(*ast.ExprStmt); ok {
						if call, ok := s.X.(*ast.CallExpr); ok && nodePublicationText(call) == "install()" {
							allowed[call.Fun] = true
							installs--
						}
					}
				}
			}
			return true
		})
		if installs != 0 {
			issue()
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.Ident:
				if v.Name == "install" && !allowed[v] {
					issue()
				}
			case *ast.SelectorExpr:
				if v.Sel.Name == "Save" && !allowed[v] && !(savesPlace && nodePublicationText(v.X) == receiver) {
					issue()
				}
			case *ast.InterfaceType:
				return false
			}
			return true
		})
	}
}

// publicationSwap is the closure that a CommitGuard of the command runs.
func publicationSwap(call *ast.CallExpr) (*ast.FuncLit, bool) {
	if nodePublicationText(call.Fun) != "e.Kernel.CommitGuard" || len(call.Args) != 4 {
		return nil, false
	}
	swap, ok := call.Args[3].(*ast.FuncLit)
	return swap, ok
}

// The pair is detached recovery data held only during the two concrete favorite
// publishers. It grants no UI, restore or arbitrary helper a storage capability.
func pairedPreferenceSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	const owner = "internal/app/paired_preferences.go"
	callers := func(name string) bool {
		return rel == "internal/app/favorites_host.go" && name == "saveFavorites" || rel == "internal/app/undo_commands.go" && name == "persistUndoFavorite"
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		name := ""
		ownedType := false
		if fn != nil {
			name = fn.Name.Name
		} else if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.TYPE && rel == owner && len(gen.Specs) == 1 {
			if typ, ok := gen.Specs[0].(*ast.TypeSpec); ok && typ.Name.Name == "pairedPreferenceSnapshot" {
				ownedType = true
				if st, ok := typ.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						for _, fieldName := range field.Names {
							if ast.IsExported(fieldName.Name) {
								r.Violations = append(r.Violations, "paired preference data exposes storage authority: "+rel)
							}
						}
						ast.Inspect(field.Type, func(n ast.Node) bool {
							if _, ok := n.(*ast.FuncType); ok {
								r.Violations = append(r.Violations, "paired preference data retains callback: "+rel)
							}
							return true
						})
					}
				}
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if id.Name == "markSequenceStepEffect" && !(rel == owner && name == "markPairedSequenceEffect" || rel == "internal/app/command_sequence_context.go" && (name == "captureSequenceContext" || name == id.Name)) {
					r.Violations = append(r.Violations, "helper/restore captures sequence effect publisher: "+rel+":"+name)
				}
				if id.Name == "pairedPreferenceSnapshot" && !(ownedType || rel == owner && fn != nil && (name == "preparePairedPreferenceSnapshot" || name == "writePairedPreferenceSnapshot")) {
					r.Violations = append(r.Violations, "paired preference data escapes concrete storage owner: "+rel+":"+name)
				}
				if id.Name == "markPairedSequenceEffect" && !callers(name) && !(rel == owner && name == id.Name) {
					r.Violations = append(r.Violations, "helper/restore captures paired sequence publisher: "+rel+":"+name)
				}
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if slices.Contains([]string{"preparePairedPreferenceSnapshot", "writePairedPreferenceSnapshot"}, sel.Sel.Name) && !callers(name) {
					r.Violations = append(r.Violations, "helper/restore captures paired preference writer: "+rel+":"+name)
				}
				if sel.Sel.Name == "saveFavorites" && !(rel == "internal/app/favorites_host.go" && name == "Save") {
					r.Violations = append(r.Violations, "helper/restore captures favorite paired publisher: "+rel+":"+name)
				}
			}
			return true
		})
	}
}
