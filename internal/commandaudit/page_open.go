package commandaudit

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

const navigationPackage = "xggit/internal/workspacenav"

// Permissions name actual receiver fields and methods, resolved by go/types.
// Plans own detached Tabs values. Only install publishes them to live owners.
var rosterWrites = map[string][]string{
	"pageOpenPlan.install":            {"session.pages.Append", "session.pages.Select"},
	"session.installPlaceholder":      {"session.pages.assign"},
	"session.installWorktreeMain":     {"session.pages.Replace", "session.pages.Select"},
	"session.installSourcePages":      {"session.pages.Install"},
	"App.selectRepository":            {"App.sessions.Select"},
	"App.installRepositoryOrder":      {"App.sessions.Install"},
	"App.installSessionState":         {"session.pages.Append"},
	"preserveMergedReading":           {"session.pages.Select"},
	"workspaceTabs.after":             {"workspaceTabs.repositories.assign", "workspaceTabs.pages.assign"},
	"workspaceTabs.closeRepositories": {"workspaceTabs.repositories.assign"},
	"workspaceTabs.closePage":         {"workspaceTabs.pages.assign"},
	"workspaceTabs.reopenPage":        {"workspaceTabs.pages.assign"},
	"App.workspaceTabs":               {"workspaceTabs.pages.assign"},
	"workspaceTabs.install":           {"App.sessions.assign", "session.pages.assign"},
}

const (
	kernelPackage    = "xggit/internal/cmdkernel"
	executionPackage = "xggit/internal/cmdexec"
)

// Kernel types that rules name.
var kernelTypes = []string{"Execution", "Guard", "Owner", "Task"}

func rosterTypeName(t types.Type) string {
	if t == nil {
		return ""
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return ""
	}
	obj := named.Obj()
	if path := obj.Pkg().Path(); path == navigationPackage && obj.Name() == "Tabs" {
		return "workspacenav.Tabs"
	} else if path == kernelPackage && slices.Contains(kernelTypes, obj.Name()) {
		return "cmdkernel." + obj.Name()
	} else if path == executionPackage {
		return "cmdexec." + obj.Name()
	} else if appsource.Owns(path) {
		return obj.Name()
	}
	return ""
}

func receiverName(t types.Type) string {
	if pointer, ok := types.Unalias(t).(*types.Pointer); ok {
		t = pointer.Elem()
	}
	return rosterTypeName(t)
}

func rosterFunction(f *types.Func) string {
	if recv := f.Signature().Recv(); recv != nil {
		return receiverName(recv.Type()) + "." + f.Name()
	}
	return f.Name()
}

func rosterField(info *types.Info, expr ast.Expr) string {
	field, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	sel := info.Selections[field]
	if sel == nil || sel.Kind() != types.FieldVal {
		return ""
	}
	return receiverName(sel.Recv()) + "." + sel.Obj().Name()
}

func readRosterMethod(name string) bool {
	switch name {
	case "At", "All", "Len", "Index", "IndexOf", "Contains", "Current", "Selection", "Snapshot", "Lifetime":
		return true
	}
	return false
}

func localRosterVar(info *types.Info, expr ast.Expr) *types.Var {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return nil
	}
	obj, ok := info.Uses[id].(*types.Var)
	if ok && obj.Parent() != obj.Pkg().Scope() {
		return obj
	}
	return nil
}

func rosterAssignment(info *types.Info, shapes rosterShapes, owner string, lhs ast.Expr, stack []ast.Node, published map[types.Object]bool) string {
	target := ast.Unparen(lhs)
	if id, ok := target.(*ast.Ident); ok && (id.Name == "_" || info.Defs[id] != nil) {
		return ""
	}
	if shapes.replacesOwner(info.TypeOf(target)) {
		if v := localRosterVar(info, target); v != nil && !shapes.addressed[v] {
			return ""
		}
		return "replace workspace owner"
	}
	if rosterTypeName(info.TypeOf(target)) == "workspacenav.Tabs" {
		// Value copies have independent membership and selection.
		if localRosterVar(info, target) != nil {
			return ""
		}
		field := rosterField(info, target)
		if slices.Contains(rosterWrites[owner], field+".assign") && rosterContinuation(info, stack, owner, published) {
			return ""
		}
		// sidebarContext binds its copied session value. A pointer parameter or
		// field of a live owner cannot qualify for this projection.
		if sel, ok := target.(*ast.SelectorExpr); ok && owner == "sidebarContext" && field == "session.pages" && rosterTypeName(info.TypeOf(sel.X)) == "session" && localRosterVar(info, sel.X) != nil {
			return ""
		}
		return "replace Tabs"
	}
	return ""
}

// A workspace transition can edit only its own value parameters, never a
// borrowed owner, a selector, a stored method value or a later continuation.
func workspacePlanWrite(pkg *appsource.Package, decl ast.Decl, sel *ast.SelectorExpr, stack []ast.Node, method string) bool {
	if pkg.Path != "xggit/internal/feature/workspace" || pkg.File(pkg.FileSet.PositionFor(sel.Pos(), false).Filename) != "internal/feature/workspace/tabs.go" {
		return false
	}
	fn, ok := decl.(*ast.FuncDecl)
	if !ok || fn.Recv != nil {
		return false
	}
	parameter := localRosterVar(pkg.Info, sel.X)
	if parameter == nil || rosterTypeName(parameter.Type()) != "workspacenav.Tabs" {
		return false
	}
	for _, node := range stack {
		switch node.(type) {
		case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt:
			return false
		}
	}
	for _, field := range fn.Type.Params.List {
		for _, id := range field.Names {
			if pkg.Info.Defs[id] != parameter {
				continue
			}
			switch fn.Name.Name {
			case "Next":
				return (id.Name == "repositories" || id.Name == "pages") && method == "Select"
			case "Remove", "Closed":
				return id.Name == "tabs" && method == "CloseAt"
			case "Reopened":
				return id.Name == "tabs" && method == "Reopen"
			}
		}
	}
	return false
}

func checkRosterDecl(r *Report, pkg *appsource.Package, shapes rosterShapes, decl ast.Decl) {
	info := pkg.Info
	owner := "<package>"
	if fn, ok := decl.(*ast.FuncDecl); ok {
		owner = rosterFunction(info.Defs[fn.Name].(*types.Func))
	}
	var published map[types.Object]bool
	if rosterContinuations[owner] == "swap" {
		published = localPublications(info, decl, owner)
	}
	report := func(node ast.Node, operation string) {
		if operation == "" {
			return
		}
		pos := pkg.FileSet.PositionFor(node.Pos(), false)
		r.Violations = append(r.Violations, fmt.Sprintf("unreviewed workspace navigation: %s:%d: %s: %s", pkg.File(pos.Filename), pos.Line, owner, operation))
	}
	calls := map[ast.Expr]bool{}
	receiptCallbacks := map[ast.Expr]bool{}
	checkInstaller := func(expr ast.Expr, fn *types.Func, stack []ast.Node) {
		if fn.Pkg() == nil || !appsource.Owns(fn.Pkg().Path()) {
			return
		}
		target := rosterFunction(fn)
		if allowed, found := rosterInstallCallers[target]; found {
			if !slices.Contains(allowed, owner) || !rosterContinuation(info, stack, owner, published) || !calls[expr] && !(target == "pageOpenPlan.install" && receiptCallbacks[expr]) {
				report(expr, target)
			}
		}
	}
	ast.PreorderStack(decl, nil, func(node ast.Node, stack []ast.Node) bool {
		switch n := node.(type) {
		case *ast.CallExpr:
			callee := ast.Unparen(n.Fun)
			calls[callee] = true
			if len(n.Args) >= 5 && hostMethod(info, callee) == "App.publishReadLifecycle" {
				receiptCallbacks[ast.Unparen(n.Args[4])] = true
			}
		case *ast.Ident:
			if fn, ok := info.Uses[n].(*types.Func); ok && fn.Signature().Recv() == nil {
				checkInstaller(n, fn, stack)
			}
		case *ast.SelectorExpr:
			sel := info.Selections[n]
			if sel == nil || sel.Kind() == types.FieldVal {
				break
			}
			fn := sel.Obj().(*types.Func)
			checkInstaller(n, fn, stack)
			if receiverName(fn.Signature().Recv().Type()) == "workspacenav.Tabs" && !readRosterMethod(fn.Name()) {
				if calls[n] && workspacePlanWrite(pkg, decl, n, stack, fn.Name()) {
					break
				}
				operation := rosterField(info, n.X) + "." + fn.Name()
				if !calls[n] || !slices.Contains(rosterWrites[owner], operation) || !rosterContinuation(info, stack, owner, published) {
					report(n, "Tabs."+fn.Name())
				}
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && rosterTypeName(info.TypeOf(n.X)) == "workspacenav.Tabs" {
				report(n, "borrow writable Tabs")
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				report(lhs, rosterAssignment(info, shapes, owner, lhs, stack, published))
			}
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				for _, lhs := range []ast.Expr{n.Key, n.Value} {
					if lhs != nil {
						report(lhs, rosterAssignment(info, shapes, owner, lhs, stack, published))
					}
				}
			}
		}
		return true
	})
}

func checkAppRosters(r *Report, root string) error {
	packages, err := appsource.LoadOwned(root)
	if err != nil {
		return err
	}
	covered := map[string]bool{}
	start := len(r.Violations)
	inspect := func(pkg *appsource.Package) {
		checkWorkspaceAuthority(r, pkg)
		shapes := workspaceRosterShapes(pkg)
		for _, file := range pkg.Files {
			name := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
			covered[name] = true
			for _, decl := range file.Decls {
				checkRosterDecl(r, pkg, shapes, decl)
			}
		}
	}
	checkPageTargets(r, packages)
	checkFeatureExecutions(r, packages)
	if err := checkCommandConsumers(r, root, packages); err != nil {
		return err
	}
	checkFeatureQueries(r, packages)
	checkFeatureControllers(r, packages)
	checkFeatureState(r, packages)
	checkPageReads(r, packages)
	checkPageKinds(r, packages)
	checkAboutLinks(r, packages)
	for _, pkg := range packages {
		inspect(pkg)
	}
	// The native soak build substitutes one host source. Require coverage for
	// future build-specific files too, rather than silently skipping new writes.
	var omitted []string
	for _, pkg := range packages {
		for _, name := range pkg.IgnoredGoFiles {
			if !strings.HasSuffix(name, "_test.go") {
				omitted = append(omitted, pkg.File(name))
			}
		}
	}
	if len(omitted) > 0 {
		packages, err := appsource.LoadOwned(root, "xggit_log_soak")
		if err != nil {
			return err
		}
		checkPageTargets(r, packages)
		checkFeatureExecutions(r, packages)
		if err := checkCommandConsumers(r, root, packages); err != nil {
			return err
		}
		checkFeatureQueries(r, packages)
		checkFeatureControllers(r, packages)
		checkFeatureState(r, packages)
		checkPageReads(r, packages)
		checkPageKinds(r, packages)
		checkAboutLinks(r, packages)
		for _, pkg := range packages {
			inspect(pkg)
		}
		for _, name := range omitted {
			if !covered[name] {
				r.Violations = append(r.Violations, "workspace navigation build coverage missing: "+name)
			}
		}
	}
	// Common files can resolve to different receivers under the two builds.
	slices.Sort(r.Violations[start:])
	r.Violations = append(r.Violations[:start], slices.Compact(r.Violations[start:])...)
	return nil
}
