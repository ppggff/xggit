package commandaudit

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// Submitting an installation through its original command/restore path also
// matters: a page helper must not bypass the receipt by calling a writer.
var rosterInstallCallers = map[string][]string{
	"session.installPlaceholder":  {"App.addUnavailable"},
	"pageOpenPlan.install":        {"App.addPage", "App.activateLifecyclePage", "App.applyVisit", "App.rebuildRecentTypedPage", "App.publishHistoryLocation", "App.publishFixedFileNavigation", "tagHost.Open", "App.openTodoPageDestination", "App.activateReadingTarget"},
	"workspaceTabs.install":       {"App.applyWorkspace", "closedPageInverse.applyInverse", "App.installCatalogClosingSnapshot"},
	"session.installSourcePages":  {"App.prepareCatalogSourceInstallation", "installSessionPages", "App.installCatalogSource"},
	"session.installWorktreeMain": {"pageOpenPlan.install", "preserveMergedReading", "App.switchWorktree", "App.publishRepositorySnapshotRead"},
	"App.installRepositoryOrder":  {"App.installSessionState", "App.installCatalogSource"},
	"App.selectRepository":        {"App.finishCatalogActivation", "App.addUnavailable", "App.openConfigured", "App.nextOpen", "App.publishRepositorySnapshotRead"},
	"App.installSessionState":     {"App.addUnavailable", "App.installSession", "App.openConfigured", "App.installCatalogActivation", "App.publishRepositorySnapshotRead"},
	"preserveMergedReading":       {"App.openConfigured", "App.publishRepositorySnapshotRead"},
}

// Nested writers run inside these reviewed task/publication continuations.
// Other callbacks (even in the same function), go and defer acquire no grant.
var rosterContinuations = map[string]string{
	"App.openConfigured":             "App.taskWithExecutor/return/App.publishReadLifecycle",
	"App.switchWorktree":             "App.taskNamed/return/App.publishReadLifecycle",
	"App.installCatalogActivation":   "App.publishReadLifecycle",
	"App.finishCatalogActivation":    "App.publishReadLifecycle",
	"App.installCatalogSource":       "swap",
	"App.publishFixedFileNavigation": "swap",
	"closedPageInverse.applyInverse": "App.commitInverse",
	"App.publishHistoryLocation":     "App.locationCommitTask/cmdkernel.Task.Commit",
	"App.applyVisit":                 "App.publishReadLifecycle",
	"App.openTodoPageDestination":    "App.publishReadLifecycle",
	"App.activateReadingTarget":      "App.publishReadLifecycle",
	"tagHost.Open":                   "cmdkernel.Execution.Commit",
	"App.applyWorkspace":             "cmdkernel.Execution.Commit",
	"App.rebuildRecentTypedPage":     "App.taskRepo/return",
}

func rosterContinuation(info *types.Info, stack []ast.Node, owner string, published map[types.Object]bool) bool {
	var scopes []string
	for i, node := range stack {
		switch node.(type) {
		case *ast.GoStmt, *ast.DeferStmt:
			return false
		case *ast.FuncLit:
			switch parent := stack[i-1].(type) {
			case *ast.CallExpr:
				method := hostMethod(info, parent.Fun)
				if method == "" {
					return false
				}
				scopes = append(scopes, method)
			case *ast.ReturnStmt:
				scopes = append(scopes, "return")
			case *ast.AssignStmt:
				id, ok := parent.Lhs[0].(*ast.Ident)
				if !ok || len(parent.Lhs) != 1 || !published[info.ObjectOf(id)] {
					return false
				}
				scopes = append(scopes, "swap")
			default:
				return false
			}
		}
	}
	if owner == "closedPageInverse.applyInverse" {
		return len(scopes) == 1 && scopes[0] == rosterContinuations[owner]
	}
	return len(scopes) == 0 || rosterContinuations[owner] == strings.Join(scopes, "/")
}

func hostMethod(info *types.Info, expr ast.Expr) string {
	selector, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	selection := info.Selections[selector]
	if selection == nil || selection.Kind() != types.MethodVal {
		return ""
	}
	fn := selection.Obj().(*types.Func)
	if fn.Pkg() == nil || !appsource.Owns(fn.Pkg().Path()) {
		return ""
	}
	return rosterFunction(fn)
}

// A local installation closure can be staged before publication. Catalog also
// invokes the closure inline when there are no effects to publish.
func localPublications(info *types.Info, decl ast.Decl, owner string) map[types.Object]bool {
	published := map[types.Object]bool{}
	escaped := map[types.Object]bool{}
	ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || len(stack) == 0 {
			return true
		}
		v, ok := info.Uses[id].(*types.Var)
		if !ok {
			return true
		}
		if _, ok := v.Type().Underlying().(*types.Signature); !ok {
			return true
		}
		switch parent := stack[len(stack)-1].(type) {
		case *ast.AssignStmt:
			if slices.Contains(parent.Lhs, ast.Expr(id)) {
				return true
			}
		case *ast.CallExpr:
			port := len(parent.Args) == 3 && parent.Args[2] == id && slices.Contains([]string{"cmdkernel.Execution.Commit", "cmdkernel.Task.Commit", "App.prepareUndoMove"}, hostMethod(info, parent.Fun))
			inline := owner == "App.installCatalogSource" && parent.Fun == id && len(parent.Args) == 0
			if port || inline {
				for _, ancestor := range stack {
					switch ancestor.(type) {
					case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt:
						escaped[v] = true
					}
				}
				if port {
					published[v] = true
				}
				return true
			}
		}
		escaped[v] = true
		return true
	})
	for v := range escaped {
		delete(published, v)
	}
	return published
}
