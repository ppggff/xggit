package commandaudit

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"xggit/internal/appsource"
)

// Workers return their installation callback to the UI thread. Match the
// signature as well as named workers so a new scheduler wrapper needs no entry.
func isReadWorker(sig *types.Signature) bool {
	if sig == nil || sig.Params().Len() != 1 || sig.Results().Len() != 2 {
		return false
	}
	n, ok := types.Unalias(sig.Params().At(0).Type()).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "context" || n.Obj().Name() != "Context" {
		return false
	}
	callback, ok := sig.Results().At(0).Type().Underlying().(*types.Signature)
	return ok && callback.Params().Len() == 0 && callback.Results().Len() == 0 && types.Identical(sig.Results().At(1).Type(), types.Universe.Lookup("error").Type())
}

func isPageEvent(t types.Type) bool {
	switch n := types.Unalias(t).(type) {
	case *types.Pointer:
		return isPageEvent(n.Elem())
	case *types.Slice:
		return isPageEvent(n.Elem())
	case *types.Named:
		obj := n.Obj()
		if obj.Pkg() == nil || !pageComponent(obj.Pkg().Path()) {
			return false
		}
		switch obj.Name() {
		case "Report", "Action", "Input", "Selection", "MenuRequest", "MenuChoice", "Target", "Event", "Intent":
			return true
		}
	}
	return false
}

func resolvedTargetFunc(info *types.Info, expr ast.Expr) *types.Func {
	switch n := ast.Unparen(expr).(type) {
	case *ast.Ident:
		f, _ := info.Uses[n].(*types.Func)
		if f != nil && f.Signature().Recv() == nil {
			return f
		}
	case *ast.IndexExpr:
		return resolvedTargetFunc(info, n.X)
	case *ast.IndexListExpr:
		return resolvedTargetFunc(info, n.X)
	case *ast.SelectorExpr:
		if s := info.Selections[n]; s != nil {
			f, _ := s.Obj().(*types.Func)
			if f != nil {
				return f.Origin()
			}
		} else if f, _ := info.Uses[n.Sel].(*types.Func); f != nil {
			return f // qualified by its package
		}
	}
	return nil
}

func ambientSelection(fn *types.Func) bool {
	if fn == nil || fn.Signature().Recv() == nil {
		return false
	}
	recv := receiverName(fn.Signature().Recv().Type())
	return (recv == "App" || recv == "session") && fn.Name() == "current" || recv == "workspacenav.Tabs" && (fn.Name() == "Current" || fn.Name() == "At" || fn.Name() == "Index")
}

// Equality can verify that the bound instance is still displayed. It does
// not give the delivery code a replacement instance to read or write.
func comparedSelection(expr ast.Expr, stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch p := stack[i].(type) {
		case *ast.ParenExpr:
			expr = p
		case *ast.CallExpr:
			if ast.Unparen(p.Fun) != ast.Unparen(expr) {
				return false
			}
			expr = p
		case *ast.BinaryExpr:
			return p.Op == token.EQL || p.Op == token.NEQ
		default:
			return false
		}
	}
	return false
}

// Record local function values and aliases by their compiler objects; names
// can be shadowed and a callback can be defined outside its worker literal.
type localTargetValues map[types.Object][]ast.Expr

func targetDefinitions(info *types.Info, files []*ast.File) localTargetValues {
	values := localTargetValues{}
	add := func(names, exprs []ast.Expr) {
		if len(exprs) == 0 || (len(names) != len(exprs) && len(exprs) != 1) {
			return
		}
		for i, name := range names {
			if id, ok := name.(*ast.Ident); ok && id.Name != "_" {
				obj := info.ObjectOf(id)
				values[obj] = append(values[obj], exprs[min(i, len(exprs)-1)])
			}
		}
	}
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				add(x.Lhs, x.Rhs)
			case *ast.ValueSpec:
				var ids []ast.Expr
				for _, id := range x.Names {
					ids = append(ids, id)
				}
				add(ids, x.Values)
			}
			return true
		})
	}
	return values
}

// A navigation command sometimes needs the current selection for handoff or
// to describe its receipt. Grant those uses at their actual port only.
func navigationReadException(info *types.Info, owner string, expr ast.Expr, stack []ast.Node) bool {
	if owner != "App.openConfigured" && owner != "App.switchWorktree" && owner != "App.consumeFileBodyReport" {
		return false
	}
	if len(stack) < 2 {
		return false
	}
	call, ok := stack[len(stack)-1].(*ast.CallExpr)
	if !ok || call.Fun != expr {
		return false
	}
	switch parent := stack[len(stack)-2].(type) {
	case *ast.AssignStmt:
		// Repository replacement hands off the live editor before installing
		// discovered data. The read itself stays bound to its original repo.
		return owner == "App.openConfigured" && len(parent.Lhs) == 1 && nodePublicationText(parent.Lhs[0]) == "previous" && hostMethod(info, call.Fun) == "App.current"
	case *ast.CallExpr:
		if owner == "App.consumeFileBodyReport" {
			fn := resolvedTargetFunc(info, parent.Fun)
			return fn != nil && fn.Pkg() != nil && appsource.Owns(fn.Pkg().Path()) && rosterFunction(fn) == "renderedDetailPage" && len(stack) >= 3 && isEquality(stack[len(stack)-3])
		}
		return (hostMethod(info, parent.Fun) == "App.lifecycleValue" || hostMethod(info, parent.Fun) == "App.allowCommentPublication" || hostMethod(info, parent.Fun) == "App.history") && len(parent.Args) > 1 && parent.Args[1] == call
	case *ast.SelectorExpr:
		if owner != "App.openConfigured" || parent.Sel.Name != "restorePending" || len(stack) < 4 {
			return false
		}
		query, ok := stack[len(stack)-3].(*ast.CallExpr)
		not, ok2 := stack[len(stack)-4].(*ast.UnaryExpr)
		return ok && ok2 && query.Fun == parent && not.Op == token.NOT
	}
	return false
}

func isEquality(n ast.Node) bool {
	b, ok := n.(*ast.BinaryExpr)
	return ok && (b.Op == token.EQL || b.Op == token.NEQ)
}

// These edges cross from a delivery into a separately reviewed navigation
// transaction or a projection. New callers still undergo the full check.
var deliveryPorts = map[string][]string{
	"App.describeSidebarMenu":         {"App.newNavigationMenuPlan", "App.navigationReferenceMenu", "App.navigationGroupMenu", "App.navigationScopeMenu"},
	"App.sidebarReferenceKey":         {"sidebarReferenceTarget"},
	"App.syncReadingSettings":         {"App.reconcileAutomation"},
	"App.bindSidebarCommands":         {"App.describeSidebarMenu", "App.sidebarQuickActions"},
	"App.publishFixedFileNavigation":  {"App.coordinatePanelClose"},
	"App.applyCollaboration":          {"App.collaborationOwner"},
	"App.openConfigured":              {"App.switchWorktree", "App.restoreSession", "session.updateWorktreeRepository"},
	"App.applyCatalogWrite":           {"App.continueCatalogWrite"},
	"App.applyCatalogSource":          {"App.acceptCatalogSource"},
	"App.applyCatalogActivation":      {"App.installCatalogActivation"},
	"App.choose":                      {"App.openConfigured"},
	"App.readRepositorySnapshot":      {"App.publishRepositorySnapshotRead"},
	"App.openCollaborationLocation":   {"App.addPage"},
	"App.rebuildRecentTypedPage":      {"App.activateLifecyclePage"},
	"App.stepVisit":                   {"App.applyVisit"},
	"App.consumeNavigatorReport":      {"App.executeNavigator"},
	"App.resolveSidebarAction":        {"App.sidebarQuickActions", "App.describeSidebarMenu"},
	"App.badgeNavigationItems":        {"App.navigationReferenceMenu"},
	"App.sidebarReferenceReadCurrent": {"sidebarReferenceTarget"},
	"App.markdownProjection":          {"App.textLifetime"},
}

// A draft request is assembled by the feature. Both owner arguments
// are checked at the call site by checkEventRoutes.
func discussionDraft(fn *types.Func) bool {
	return fn.Pkg() != nil && fn.Pkg().Path() == "xggit/internal/feature/discussion" && rosterFunction(fn) == "DraftRequest"
}
func deliveryBoundary(owner, target string) bool {
	if _, installer := rosterInstallCallers[target]; installer {
		return true
	}
	switch target {
	case "App.ExecuteUICommand", "App.invokeRawCommand", "App.submitCollaboration", // stable command admission
		"App.sidebarProjectionToken", "App.navigatorToken", "App.sidebarScene", "App.pageHeaderScene", "sidebarMode", "App.uiStateToken", "App.UIState", "App.navigationMenuToken", "App.foregroundPage", "App.navigationFocus", // read-only observation
		"App.runTask", "App.taskRepo", "App.taskNamed", "App.taskWithExecutor", // workers are independent roots
		"App.addPage", "App.activateLifecyclePage", "App.preparePageOpen", // workspace navigation admission
		"App.typedTaskGuard", "App.undoBusinessTarget",
		"App.checkpoint", "App.saveWorkspace", "App.registerNativeInput", "App.handoffCollaborationInput": // persistence and native input
		return true
	}
	return slices.Contains(deliveryPorts[owner], target)
}

// targetPackage is one package of the call graph.
type targetPackage struct {
	*appsource.Package
	defs localTargetValues
}

type targetFunction struct {
	pkg  *targetPackage
	decl *ast.FuncDecl
}

// targetKey names a function alike from its own and from an importing package,
// where the compiler gives it another object.
func targetKey(fn *types.Func) string {
	if fn == nil || fn.Pkg() == nil {
		return ""
	}
	return fn.Pkg().Path() + ":" + rosterFunction(fn)
}

// targetValue returns the variable that an expression reads, also one of
// another package.
func targetValue(info *types.Info, expr ast.Expr) *types.Var {
	switch n := ast.Unparen(expr).(type) {
	case *ast.Ident:
		v, _ := info.ObjectOf(n).(*types.Var)
		return v
	case *ast.SelectorExpr:
		if info.Selections[n] == nil {
			v, _ := info.Uses[n.Sel].(*types.Var)
			return v
		}
	}
	return nil
}

// pageBehaviorValues lists the functions the table of page kinds holds for each
// of its abilities.
func pageBehaviorValues(pkg *targetPackage) map[string][]ast.Expr {
	values := map[string][]ast.Expr{}
	for _, file := range pkg.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					if name := pageBehaviorField(pkg.Info, lhs); name != "" && len(x.Rhs) == len(x.Lhs) {
						values[name] = append(values[name], x.Rhs[i])
					}
				}
			case *ast.CompositeLit:
				if rosterTypeName(pkg.Info.TypeOf(x)) == pageBehaviorType {
					for _, e := range x.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							name := kv.Key.(*ast.Ident).Name
							values[name] = append(values[name], kv.Value)
						}
					}
				}
			}
			return true
		})
	}
	return values
}

const pageBehaviorType = "pageBehavior"

func pageBehaviorField(info *types.Info, expr ast.Expr) string {
	x, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok || info.Selections[x] == nil || info.Selections[x].Kind() != types.FieldVal || receiverName(info.TypeOf(x.X)) != pageBehaviorType {
		return ""
	}
	return x.Sel.Name
}

// Reading the table runs nothing. A function runs where its ability is used.
func readsPageBehavior(fn *types.Func) bool {
	results := fn.Signature().Results()
	return results.Len() == 1 && rosterTypeName(results.At(0).Type()) == pageBehaviorType
}

func checkPageTargets(r *Report, packages []*appsource.Package) {
	functions := map[string]targetFunction{}
	var graph []*targetPackage
	for _, p := range packages {
		pkg := &targetPackage{p, targetDefinitions(p.Info, p.Files)}
		graph = append(graph, pkg)
		for _, file := range p.Files {
			for _, decl := range file.Decls {
				checkPayloadDeclaration(pkg, r, decl)
				if f, ok := decl.(*ast.FuncDecl); ok {
					functions[targetKey(p.Info.Defs[f.Name].(*types.Func))] = targetFunction{pkg, f}
				}
			}
		}
	}
	// values lists what is assigned to a variable, with the package to read it in.
	values := func(pkg *targetPackage, v *types.Var) (*targetPackage, []ast.Expr) {
		if v == nil || v.Pkg() == nil || v.Pkg().Path() == pkg.Path {
			return pkg, pkg.defs[v]
		}
		for _, other := range graph {
			if other.Path == v.Pkg().Path() {
				return other, other.defs[other.Host.Scope().Lookup(v.Name())]
			}
		}
		return pkg, nil
	}
	// Walk the call graph from event handlers and read workers to the
	// reviewed ports. Visit an event path even if a worker reached it first.
	type inspection struct {
		root  ast.Node
		event bool
	}
	behaviors := map[string][]ast.Expr{}
	var behaviorPackage *targetPackage
	for _, pkg := range graph {
		if values := pageBehaviorValues(pkg); len(values) > 0 {
			behaviorPackage, behaviors = pkg, values
		}
	}
	seen := map[inspection]bool{}
	seenCallbacks := map[inspection]bool{}
	var inspect func(*targetPackage, ast.Node, string, bool)
	var callback func(*targetPackage, ast.Expr, string, bool)
	callback = func(pkg *targetPackage, expr ast.Expr, owner string, event bool) {
		info := pkg.Info
		expr = ast.Unparen(expr)
		if seenCallbacks[inspection{expr, event}] {
			return
		}
		switch x := expr.(type) {
		case *ast.FuncLit:
			inspect(pkg, x, owner, event)
		case *ast.CallExpr:
			fn := resolvedTargetFunc(info, x.Fun)
			if f, ok := functions[targetKey(fn)]; ok {
				inspect(f.pkg, f.decl, rosterFunction(fn), event)
			}
		default:
			fn := resolvedTargetFunc(info, expr)
			if f, ok := functions[targetKey(fn)]; ok {
				inspect(f.pkg, f.decl, rosterFunction(fn), event)
				return
			}
			seenCallbacks[inspection{expr, event}] = true
			from, assigned := values(pkg, targetValue(info, expr))
			for _, v := range assigned {
				callback(from, v, owner, event)
			}
		}
	}
	inspect = func(pkg *targetPackage, root ast.Node, owner string, event bool) {
		info, defs := pkg.Info, pkg.defs
		diagnose := func(n ast.Node, reason string) { pkg.diagnose(r, n, reason) }
		key := inspection{root, event}
		if seen[key] {
			return
		}
		seen[key] = true
		ast.PreorderStack(root, nil, func(node ast.Node, stack []ast.Node) bool {
			if event {
				checkEventRoutes(info, node, defs, diagnose)
			}
			switch n := node.(type) {
			case *ast.CallExpr:
				if v := targetValue(info, n.Fun); v != nil {
					callback(pkg, n.Fun, owner, event)
				}
			case *ast.ReturnStmt:
				for _, v := range n.Results {
					if sig, ok := info.TypeOf(v).Underlying().(*types.Signature); ok && sig.Params().Len() == 0 && sig.Results().Len() == 0 {
						callback(pkg, v, owner, event)
					}
				}
			case *ast.SelectorExpr, *ast.Ident:
				expr := node.(ast.Expr)
				for _, v := range behaviors[pageBehaviorField(info, expr)] {
					callback(behaviorPackage, v, owner, event)
				}
				fn := resolvedTargetFunc(info, expr)
				if ambientSelection(fn) {
					if !comparedSelection(expr, stack) && !navigationReadException(info, owner, expr, stack) {
						diagnose(expr, owner+" obtains "+rosterFunction(fn))
					}
				} else if f, ok := functions[targetKey(fn)]; ok {
					if !readsPageBehavior(fn) && !discussionDraft(fn) && !deliveryBoundary(owner, rosterFunction(fn)) {
						inspect(f.pkg, f.decl, rosterFunction(fn), event)
					}
				}
			}
			return true
		})
	}

	for _, pkg := range graph {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				owner := "<package>"
				if f, ok := decl.(*ast.FuncDecl); ok {
					owner = rosterFunction(pkg.Info.Defs[f.Name].(*types.Func))
				}
				ast.Inspect(decl, func(n ast.Node) bool {
					var sig *types.Signature
					switch n := n.(type) {
					case *ast.FuncDecl:
						sig = pkg.Info.Defs[n.Name].(*types.Func).Signature()
					case *ast.FuncLit:
						sig = pkg.Info.TypeOf(n).(*types.Signature)
					default:
						return true
					}
					var pageEvent bool
					for param := range sig.Params().Variables() {
						t := param.Type()
						if isPageEvent(t) {
							pageEvent = true
							if route := eventRoute(t, map[types.Type]bool{}); route != "" {
								pkg.diagnose(r, n, "page event carries route "+route)
							}
						}
					}
					if pageEvent || isReadWorker(sig) {
						inspect(pkg, n, owner, pageEvent)
					}
					return true
				})
			}
		}
	}
}

func (p *targetPackage) diagnose(r *Report, n ast.Node, reason string) {
	pos := p.FileSet.PositionFor(n.Pos(), false)
	r.Violations = append(r.Violations, fmt.Sprintf("unbound page target: %s:%d: %s", p.File(pos.Filename), pos.Line, reason))
}
