package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

var processOwnedTypes = map[string]bool{"restartState": true, "restartAuthority": true, "restartIntent": true, "restartHost": true, "nativeRestartHost": true}
var processCoreFunctions = map[string]bool{"restartPending": true, "restartProjectionToken": true, "restartUIState": true, "restartDisabled": true, "resolveRestart": true, "restartIntentCurrent": true, "restartTaskGuard": true, "publishRestartFact": true, "applyRestart": true, "prepareApplicationClose": true, "beginRestartShutdown": true, "restartSurvivesShutdown": true, "recordRestartWorkspaceRelease": true, "finishRestartAtQuit": true, "settleRestart": true, "releaseRestart": true}

func processCapability(name string) bool {
	return processOwnedTypes[name] || slices.Contains([]string{"restarts", "authority", "restart", "Launch", "OnQuit", "RequestQuit", "RequestUpdateRelaunch", "Relaunch", "NewNative", "WaitForRestartParent", "awaitRestartStartup", "initRestart", "resolveRestart", "restartIntentCurrent", "restartTaskGuard", "publishRestartFact", "applyRestart", "prepareApplicationClose", "beginRestartShutdown", "restartSurvivesShutdown", "recordRestartWorkspaceRelease", "finishRestartAtQuit", "settleRestart", "releaseRestart"}, name)
}
func processQueryFunction(name string) bool {
	return slices.Contains([]string{"restartPending", "restartProjectionToken", "restartUIState", "restartDisabled"}, name)
}
func processCapabilityOwner(rel, name, capability string) bool {
	if capability == "Relaunch" {
		return rel == "internal/app/native_process_host.go" && name == "RequestUpdateRelaunch"
	}
	if capability == "RequestUpdateRelaunch" {
		return rel == "internal/app/restart_commands.go" && name == "applyRestart"
	}
	if rel == "internal/app/restart_commands.go" && processCoreFunctions[name] {
		if processQueryFunction(name) {
			return capability == "restarts" || capability == "authority"
		}
		return true
	}
	if rel == "internal/app/native_process_host.go" {
		switch name {
		case "OnQuit":
			return capability == "OnQuit" || capability == "nativeRestartHost"
		case "RequestUpdateRelaunch":
			return capability == "nativeRestartHost"
		case "RequestQuit":
			return capability == "RequestQuit" || capability == "nativeRestartHost"
		case "awaitRestartStartup":
			return capability == "awaitRestartStartup" || capability == "WaitForRestartParent"
		case "initRestart":
			return slices.Contains([]string{"initRestart", "NewNative", "restarts", "authority", "restartAuthority", "nativeRestartHost"}, capability)
		}
	}
	if rel == "internal/app/app.go" && name == "Run" {
		return slices.Contains([]string{"awaitRestartStartup", "initRestart", "prepareApplicationClose", "beginRestartShutdown", "recordRestartWorkspaceRelease"}, capability)
	}
	if rel == "internal/app/auxiliary_commands.go" {
		switch name {
		case "resolveAuxiliary":
			return capability == "resolveRestart"
		case "newAuxiliaryExecution":
			return capability == "restart" || capability == "releaseRestart"
		case "applyAuxiliary":
			return capability == "restart" || capability == "applyRestart"
		}
	}
	if rel == "internal/app/command_routes.go" && name == "buildFormalCommandRoutes" {
		return capability == "restart"
	}
	if rel == "internal/app/ui_command_execution.go" {
		return name == "cancelUICommands" && capability == "restartSurvivesShutdown"
	}
	return false
}
func processTypes(r *Report, rel string, gen *ast.GenDecl, aliases map[string]string) {
	allowed := map[ast.Node]bool{}
	if gen.Tok == token.TYPE {
		for _, spec := range gen.Specs {
			t, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			owned := rel == "internal/app/restart_commands.go" && slices.Contains([]string{"restartState", "restartAuthority", "restartIntent", "restartHost"}, t.Name.Name) || rel == "internal/app/native_process_host.go" && t.Name.Name == "nativeRestartHost"
			if owned {
				allowed[t.Name] = true
			}
			if st, ok := t.Type.(*ast.StructType); ok {
				if owned {
					for _, field := range st.Fields.List {
						for _, name := range field.Names {
							if ast.IsExported(name.Name) {
								r.Violations = append(r.Violations, "process authority exposes public field: "+rel+":"+t.Name.Name)
							}
						}
					}
				}
				for _, field := range st.Fields.List {
					if len(field.Names) != 1 {
						continue
					}
					name := field.Names[0].Name
					expected := ""
					if rel == "internal/app/app.go" && t.Name.Name == "App" && name == "restarts" {
						expected = "restartState"
					}
					if rel == "internal/app/auxiliary_commands.go" && t.Name.Name == "auxiliaryIntent" && name == "restart" {
						expected = "restartIntent"
					}
					if owned {
						switch t.Name.Name {
						case "restartAuthority":
							expected = map[string]string{"service": "Service", "host": "restartHost"}[name]
						case "restartState":
							expected = map[string]string{"authority": "restartAuthority", "current": "restartIntent"}[name]
						case "restartIntent":
							expected = map[string]string{"authority": "restartAuthority", "plan": "Plan"}[name]
						}
					}
					expression := field.Type
					if pointer, ok := expression.(*ast.StarExpr); ok {
						expression = pointer.X
					}
					if id, ok := expression.(*ast.Ident); ok && id.Name == expected {
						allowed[id] = true
					}
					if sel, ok := expression.(*ast.SelectorExpr); ok && sel.Sel.Name == expected {
						if alias, ok := sel.X.(*ast.Ident); ok && aliases[alias.Name] == "xggit/internal/appexec" {
							allowed[sel] = true
						}
					}
				}
			}
		}
	}
	ast.Inspect(gen, func(node ast.Node) bool {
		if id, ok := node.(*ast.Ident); ok && processOwnedTypes[id.Name] && !allowed[id] {
			r.Violations = append(r.Violations, "app declaration leaks process authority: "+rel+":"+id.Name)
		}
		if sel, ok := node.(*ast.SelectorExpr); ok {
			if alias, ok := sel.X.(*ast.Ident); ok && aliases[alias.Name] == "xggit/internal/appexec" && slices.Contains([]string{"Native", "Service", "Plan"}, sel.Sel.Name) && !allowed[sel] {
				r.Violations = append(r.Violations, "app declaration exposes process execution port: "+rel+":"+sel.Sel.Name)
			}
		}
		if gen.Tok == token.VAR {
			if id, ok := node.(*ast.Ident); ok && id.Name == "awaitRestartStartup" {
				r.Violations = append(r.Violations, "global captures process startup barrier: "+rel)
			}
			if sel, ok := node.(*ast.SelectorExpr); ok && processCapability(sel.Sel.Name) {
				r.Violations = append(r.Violations, "global captures process authority: "+rel+":"+sel.Sel.Name)
			}
		}
		return true
	})
}
func processSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		alias := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		aliases[alias] = path
		if path == "xggit/internal/appexec" && alias == "." {
			r.Violations = append(r.Violations, "dot import hides process authority: "+rel)
		}
	}
	for _, declaration := range file.Decls {
		if gen, ok := declaration.(*ast.GenDecl); ok {
			processTypes(r, rel, gen, aliases)
			continue
		}
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		key := rel + ":" + fn.Name.Name
		uiSignature := false
		ast.Inspect(fn.Type, func(node ast.Node) bool {
			if sel, ok := node.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok {
					path := aliases[id.Name]
					if path == "github.com/egoist/mygo/ui" || strings.HasPrefix(path, "github.com/egoist/mygo/ui/") || path == "github.com/egoist/mygo" && slices.Contains([]string{"Window", "MenuItem", "InputEvent"}, sel.Sel.Name) {
						uiSignature = true
					}
				}
			}
			return true
		})
		ast.Inspect(fn, func(node ast.Node) bool {
			capability := ""
			if id, ok := node.(*ast.Ident); ok && (processOwnedTypes[id.Name] || id.Name == "awaitRestartStartup") {
				capability = id.Name
			}
			if sel, ok := node.(*ast.SelectorExpr); ok {
				if processCapability(sel.Sel.Name) {
					if sel.Sel.Name != "NewNative" {
						capability = sel.Sel.Name
					} else if alias, ok := sel.X.(*ast.Ident); ok && aliases[alias.Name] == "xggit/internal/appexec" {
						capability = sel.Sel.Name
					}
				}
				if alias, ok := sel.X.(*ast.Ident); ok && aliases[alias.Name] == "xggit/internal/appexec" && slices.Contains([]string{"Native", "Service", "Plan"}, sel.Sel.Name) {
					capability = sel.Sel.Name
				}
			}
			if capability != "" && (!processCapabilityOwner(rel, fn.Name.Name, capability) || uiSignature) {
				r.Violations = append(r.Violations, "UI/helper/restore captures process authority: "+key+":"+capability)
			}
			if rel == "internal/app/restart_commands.go" && processQueryFunction(fn.Name.Name) {
				if sel, ok := node.(*ast.SelectorExpr); ok && slices.Contains([]string{"invokeCommand", "ExecuteUICommand", "executeUICommand", "userOperation", "runTask", "fileTask", "save", "persistPrefs", "checkpoint", "commit"}, sel.Sel.Name) {
					r.Violations = append(r.Violations, "process state query invokes business publication: "+key)
				}
				checkWrite := func(expression ast.Expr) {
					switch v := expression.(type) {
					case *ast.SelectorExpr:
						if base, ok := v.X.(*ast.Ident); !ok || base.Name != "value" || !slices.Contains([]string{"Token", "Pending", "RequestID", "Phase", "Unavailable"}, v.Sel.Name) {
							r.Violations = append(r.Violations, "process state query writes model: "+key)
						}
					case *ast.IndexExpr, *ast.StarExpr:
						r.Violations = append(r.Violations, "process state query writes shared storage: "+key)
					}
				}
				if assign, ok := node.(*ast.AssignStmt); ok {
					for _, lhs := range assign.Lhs {
						checkWrite(lhs)
					}
				}
				if change, ok := node.(*ast.IncDecStmt); ok {
					checkWrite(change.X)
				}
			}
			return true
		})
		if rel == "internal/app/app.go" && fn.Name.Name == "Run" {
			var barrier token.Pos
			var firstCall token.Pos
			var firstStore token.Pos
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok {
					if firstCall == 0 || call.Pos() < firstCall {
						firstCall = call.Pos()
					}
					if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "awaitRestartStartup" {
						barrier = call.Pos()
					}
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && slices.Contains([]string{"load", "loadWorkspace", "loadCatalog", "loadCommandDefinitions", "initUpdates", "initRestart", "Open", "StartDisk"}, sel.Sel.Name) {
						if firstStore == 0 || call.Pos() < firstStore {
							firstStore = call.Pos()
						}
					}
				}
				return true
			})
			if (firstCall != 0 && (barrier == 0 || barrier > firstCall)) || firstStore != 0 && (barrier == 0 || barrier > firstStore) {
				r.Violations = append(r.Violations, "restart parent barrier must precede every application store: "+key)
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "OnClosed" {
					return true
				}
				for _, arg := range call.Args {
					ast.Inspect(arg, func(inner ast.Node) bool {
						if nested, ok := inner.(*ast.SelectorExpr); ok && nested.Sel.Name == "Close" {
							if owner, ok := nested.X.(*ast.SelectorExpr); ok && owner.Sel.Name == "actions" {
								r.Violations = append(r.Violations, "restart receipt store closes before native handoff: "+key)
							}
						}
						return true
					})
				}
				return true
			})
		}
	}
}
