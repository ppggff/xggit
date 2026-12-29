package commandaudit

import (
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

var undoExecutionFunctions = []string{"resolveUndoReplay", "undoReplayGuard", "beginUndoReplay", "commitInverse", "prepareInverse", "applyInverse", "undoReplayTaskGuard", "prepareUndoMove", "persistUndoPublication", "applyUndoReplay", "prepareUndoHistoryPublication", "installUndoHistoryState", "persistUndoFavorite"}
var retiredUndoFunctions = []string{"newUndoReplayExecution", "replayUndo", "finishFilterReplay", "replayReferenceScope", "publishUndoReplay", "pendingUndoCheckpoint", "checkpointPage"}

// Only explicit execution owners can retain inverse intent or its publishers.
// Shared UI/application coupling is still tracked separately by phase H.
func undoAuthorityOwner(rel, name string) bool {
	switch rel {
	case "internal/app/undo_commands.go":
		return slices.Contains([]string{"undoOf", "Replay", "businessTarget", "resolveUndoReplay", "undoReplayGuard", "beginUndoReplay", "release", "undoReplayTaskGuard", "prepareUndoMove", "persistUndoPublication", "applyUndoReplay", "commitInverse"}, name)
	case "internal/app/command_domain_route.go":
		return name == "coordinateUndo"
	case "internal/app/favorites_inverse.go":
		return name == "prepareInverse" || name == "applyInverse" || name == "persistUndoFavorite"
	case "internal/app/history_inverse.go":
		return name == "prepareInverse" || name == "applyInverse" || name == "requestedUndoFilter" || name == "prepareUndoHistoryPublication" || name == "installUndoHistoryState"
	case "internal/app/workspace_inverse.go":
		return name == "prepareInverse" || name == "applyInverse"
	case "internal/app/task_guard.go":
		return name == "typedTaskGuard"
	case "internal/app/history_read_result.go":
		return name == "publishCommandHistoryResult"
	}
	return false
}

func undoSource(r *Report, rel string, file *ast.File) {
	inverseRegistrySource(r, rel, file)
	pairedPreferenceSource(r, rel, file)
	pairedStorageSource(r, rel, file)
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
					if it, ok := typ.Type.(*ast.InterfaceType); ok && rel == "internal/app/undo.go" {
						for _, method := range it.Methods.List {
							if len(method.Names) != 1 {
								continue
							}
							if typ.Name.Name == "inverseAction" && method.Names[0].Name == "prepareInverse" || typ.Name.Name == "inversePlan" && method.Names[0].Name == "applyInverse" {
								ast.Inspect(method.Type, func(n ast.Node) bool {
									if id, ok := n.(*ast.Ident); ok && id.Name == "undoReplayIntent" {
										allowed[id] = true
									}
									return true
								})
							}
						}
					}
					if st, ok := typ.Type.(*ast.StructType); ok {
						for _, field := range st.Fields.List {
							for _, name := range field.Names {
								if owned && ast.IsExported(name.Name) {
									r.Violations = append(r.Violations, "inverse intent exposes state: "+rel)
								}
								if rel == "internal/app/undo.go" && typ.Name.Name == "undoRuntime" && name.Name == "current" {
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
				if id, ok := n.(*ast.Ident); ok && id.Name == "coordinateUndo" {
					r.Violations = append(r.Violations, "global captures inverse coordinator: "+rel)
				}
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
			if id, ok := n.(*ast.Ident); ok && id.Name == "coordinateUndo" && !(rel == "internal/app/undo_commands.go" && name == "Replay" || rel == "internal/app/command_domain_route.go" && name == "coordinateUndo") {
				r.Violations = append(r.Violations, "helper captures inverse coordinator: "+key)
			}
			if id, ok := n.(*ast.Ident); ok && id.Name == "undoReplayIntent" && (!undoAuthorityOwner(rel, name) || ui) {
				r.Violations = append(r.Violations, "UI/helper/restore retains inverse intent: "+key)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {

				if slices.Contains([]string{"PreparePairedSnapshot", "RecoverPairedSnapshot", "ClearPairedSnapshot", "HasPairedSnapshot", "writePreferenceData"}, sel.Sel.Name) {
					// pairedStorageSource also checks the exact calls, order and branches.
					allowed := rel == "internal/feature/workspace/persistence.go" && (name == "Recover" && slices.Contains([]string{"HasPairedSnapshot", "RecoverPairedSnapshot", "ClearPairedSnapshot"}, sel.Sel.Name) || name == "SaveNow" && sel.Sel.Name == "ClearPairedSnapshot") ||
						rel == "internal/app/paired_preferences.go" && (name == "preparePairedPreferenceSnapshot" && sel.Sel.Name == "HasPairedSnapshot" || name == "writePairedPreferenceSnapshot" && slices.Contains([]string{"PreparePairedSnapshot", "ClearPairedSnapshot", "writePreferenceData"}, sel.Sel.Name)) || rel == "internal/app/app.go" && name == "persistPrefs" && slices.Contains([]string{"HasPairedSnapshot", "writePreferenceData"}, sel.Sel.Name)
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
			checkUndoRuntime(r, n, rel, name)
			if (rel == "internal/app/undo_commands.go" || rel == "internal/app/ui_state.go") && name == "undoState" {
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
			if name == "capturePendingUndo" {
				// A local alias of the real session would silently publish before
				// the paired write, even if the method were called in the right place.
				const detached = "{ candidate := &session{undo: undo.FromStacks[undoCommand](loadUndo(next.Undo), loadUndo(next.Redo)), undoRun: undoRuntime{progress: s.undoRun.progress.ForCheckpoint()}} candidate.pushUndo(cmd) stacks := candidate.undo.Save() next.Undo, next.Redo = undo.SaveEntries(stacks.Undo), undo.SaveEntries(stacks.Redo) }"
				if rel != "internal/app/undo_checkpoint.go" || strings.Join(strings.Fields(nodePublicationText(f.Body)), " ") != detached {
					r.Violations = append(r.Violations, "inverse stack insert bypasses detached candidate: "+rel+":"+name)
				}
			}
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
				if sel.Sel.Name == "pushUndo" && !(rel == "internal/app/undo_receipts.go" && name == "consumeUndoReceipt" || rel == "internal/app/undo_checkpoint.go" && name == "capturePendingUndo" && selectorText(sel.X) == "candidate") {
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
					if call, ok := v.Rhs[0].(*ast.CallExpr); ok && savedChangeCall(rel, decl, call) {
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

// The record store can publish a saved list only from the matching Apply.
// No other method of the joint search host is a settings writer.
func savedChangeCall(rel string, decl ast.Decl, call *ast.CallExpr) bool {
	if path.Dir(rel) == "internal/feature/favorites" {
		return nodePublicationText(call.Fun) == "h.Save"
	}
	fn, ok := decl.(*ast.FuncDecl)
	return ok && rel == "internal/feature/search/manage.go" && fn.Name.Name == "Apply" && fn.Recv != nil && len(fn.Recv.List) == 1 && nodePublicationText(fn.Recv.List[0].Type) == "*manage" && nodePublicationText(call) == "h.SavedSearches().Save(next)"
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
		return rel == "internal/app/favorites_host.go" && name == "saveFavorites" || rel == "internal/app/favorites_inverse.go" && name == "persistUndoFavorite"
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
				if id.Name == "markSequenceStepEffect" || id.Name == "MarkPaired" && !(rel == owner && name == "markPairedSequenceEffect" || rel == "internal/feature/sequence/effects.go" && fn != nil && fn.Name == id) {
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

// The immutable stacks and in-flight task have separate writers. Taking
// an address of a runtime member would let a later callback replace it.
func checkUndoRuntime(r *Report, n ast.Node, rel, name string) {
	check := func(e ast.Expr, address bool) {
		if e == nil {
			return
		}
		if _, ok := ast.Unparen(e).(*ast.SelectorExpr); !ok {
			return
		}
		text := selectorText(e)
		if !strings.Contains(text, ".undoRun.") && !strings.HasSuffix(text, ".undoRun") {
			return
		}
		if !address && text == "s.undoRun.progress" {
			expected := map[string]string{
				"internal/app/undo_commands.go:applyUndoReplay": "Begin()",
				"internal/app/undo_commands.go:release":         "Finished(e.Kernel.Result.Status)",
				"internal/app/undo_commands.go:prepareUndoMove": "Moved()",
				"internal/app/undo.go:pushUndo":                 "Pushed(accepted)",
			}[rel+":"+name]
			if expected != "" && nodePublicationText(n) == "s.undoRun.progress = s.undoRun.progress."+expected {
				return
			}
			r.Violations = append(r.Violations, "inverse progress must follow the original execution: "+rel+":"+name)
			return
		}
		if !address {
			switch rel {
			case "internal/app/undo_commands.go":
				if name == "applyUndoReplay" || name == "release" || name == "prepareUndoMove" {
					return
				}
			case "internal/app/undo.go":
				if name == "bindUndoRead" && text == "s.undoRun.cancel" {
					return
				}
			}
		}
		r.Violations = append(r.Violations, "inverse task state escaped its owner: "+rel+":"+name)
	}
	switch x := n.(type) {
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			check(x.X, true)
		}
	case *ast.AssignStmt:
		for _, e := range x.Lhs {
			check(e, false)
		}
	case *ast.IncDecStmt:
		check(x.X, false)
	case *ast.RangeStmt:
		check(x.Key, false)
		check(x.Value, false)
	}
}

// The inverse table has one initializer and no writers afterwards. A helper
// cannot retain its lookup method and bypass the normal preparation path.
func inverseRegistrySource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	for _, decl := range file.Decls {
		where := strings.TrimPrefix(rel, "internal/app/") + ":"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			where += fn.Name.Name
		}
		ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || len(stack) == 0 {
				return true
			}
			parent := stack[len(stack)-1]
			switch id.Name {
			case "registerInverses":
				if fn, ok := parent.(*ast.FuncDecl); ok && fn.Name == id && where == "command_domain_route.go:registerInverses" {
					return true
				}
				if call, ok := parent.(*ast.CallExpr); ok && call.Fun == id && where == "command_registry.go:init" {
					return true
				}
			case "inverseRegistry":
				if spec, ok := parent.(*ast.ValueSpec); ok && where == "undo_registry.go:" && len(spec.Names) == 1 && spec.Names[0] == id && len(spec.Values) == 0 {
					return true
				}
				if a, ok := parent.(*ast.AssignStmt); ok && where == "command_registry.go:init" && len(a.Lhs) == 1 && a.Lhs[0] == id && len(a.Rhs) == 1 {
					if call, ok := a.Rhs[0].(*ast.CallExpr); ok && selectorText(call.Fun) == "registerInverses" {
						return true
					}
				}
				if sel, ok := parent.(*ast.SelectorExpr); ok && sel.X == id && len(stack) >= 2 {
					call, direct := stack[len(stack)-2].(*ast.CallExpr)
					if direct && call.Fun == sel {
						switch where {
						case "command_registry.go:registerCommands":
							if sel.Sel.Name == "AcceptsCommand" {
								return true
							}
						case "command_metadata.go:commandDefinitionInfo":
							if sel.Sel.Name == "CommandPolicy" {
								return true
							}
						case "undo.go:undoReady", "undo_commands.go:resolveUndoReplay", "undo_receipts.go:consumeUndoReceipt", "workspace_undo_codec.go:loadUndo":
							if sel.Sel.Name == "Lookup" {
								return true
							}
						}
					}
				}
			default:
				return true
			}
			r.Violations = append(r.Violations, "inverse registry used outside its binding: "+where)
			return true
		})
	}
}

// A feature may complete a paired snapshot only in the two synchronous
// storage paths. Forbid exporting a method value or moving the clear out
// of the successful save branch.
func pairedStorageSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/feature/") {
		return
	}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		var want []string
		if ok && fn.Recv == nil && rel == "internal/feature/workspace/persistence.go" {
			switch fn.Name.Name {
			case "Recover":
				want = []string{"st.HasPairedSnapshot()", "st.RecoverPairedSnapshot(data, settings)", "st.Save(data)", "st.ClearPairedSnapshot()"}
			case "SaveNow":
				want = []string{"st.Save(data)", "st.ClearPairedSnapshot()"}
			}
		}
		var got []string
		var saved *ast.IfStmt
		deny := func() { r.Violations = append(r.Violations, "unowned or unordered paired storage: "+rel) }
		ast.PreorderStack(d, nil, func(n ast.Node, parents []ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || !(slices.Contains([]string{"HasPairedSnapshot", "RecoverPairedSnapshot", "ClearPairedSnapshot", "PreparePairedSnapshot"}, sel.Sel.Name) || want != nil && sel.Sel.Name == "Save") {
				return true
			}
			call, direct := parents[len(parents)-1].(*ast.CallExpr)
			if !direct || call.Fun != sel || slices.ContainsFunc(parents, func(n ast.Node) bool {
				switch n.(type) {
				case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt:
					return true
				}
				return false
			}) {
				deny()
				return true
			}
			got = append(got, nodePublicationText(call))
			if want == nil {
				return true
			}
			switch sel.Sel.Name {
			case "Save":
				if len(parents) >= 3 {
					saved, _ = parents[len(parents)-3].(*ast.IfStmt)
				}
				if saved == nil || saved.Init != parents[len(parents)-2] || nodePublicationText(saved.Cond) != "err != nil" {
					deny()
				}
			case "ClearPairedSnapshot":
				if saved == nil {
					deny()
					return true
				}
				if fn.Name.Name == "Recover" {
					branch, ok := saved.Else.(*ast.IfStmt)
					if !ok || len(parents) < 3 || branch != parents[len(parents)-3] || branch.Init != parents[len(parents)-2] {
						deny()
					}
				} else {
					body := fn.Body.List
					if len(body) != 2 || body[0] != saved || len(saved.Body.List) != 1 || nodePublicationText(saved.Body.List[0]) != "return false, err" || nodePublicationText(body[1]) != "return true, st.ClearPairedSnapshot()" {
						deny()
					}
				}
			}
			return true
		})
		if !slices.Equal(got, want) {
			deny()
		}
	}
}
