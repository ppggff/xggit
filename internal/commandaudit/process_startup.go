package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
)

// processStartup keeps the order in which the application starts and quits: no
// store opens before the process that was restarted has gone, and receipts stay
// open until the next one has been created.
func processStartup(r *Report, rel string, file *ast.File) {
	if rel != "internal/app/app.go" {
		return
	}
	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Name.Name != "Run" {
			continue
		}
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
			r.Violations = append(r.Violations, "restart parent barrier must precede every application store: "+rel)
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
							r.Violations = append(r.Violations, "restart receipt store closes before native handoff: "+rel)
						}
					}
					return true
				})
			}
			return true
		})
	}
}
