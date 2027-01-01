package commandaudit

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// executionUses are the only ways in which a feature works with the execution
// of its command. Admission, tasks and settlement stay with the application.
var executionUses = []string{"CheckContext", "RequireEffects", "RequirePlan", "CommitGuard", "CommitRelated"}

// checkFeatureExecutions refuses features that read or change an execution
// other than through executionUses.
func checkFeatureExecutions(r *Report, packages []*appsource.Package) {
	for _, pkg := range packages {
		if pkg.Path == appsource.Path {
			checkPreparedAccess(r, pkg)
			continue
		}
		for _, file := range pkg.Files {
			rel := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
			if featureName(rel) == "" && !featureSupport(rel) {
				continue
			}
			ast.PreorderStack(file, nil, func(n ast.Node, stack []ast.Node) bool {
				expr, ok := n.(ast.Expr)
				if ok && (!executionUse(pkg.Info, expr, stack) || pkg.Info.Types[expr].IsValue() && executionType(pkg.Info.TypeOf(expr)) && !keepsExecutionType(pkg.Info, expr, stack)) {
					r.Violations = append(r.Violations, "feature changes an execution directly: "+rel+":"+rosterOwner(stack))
				}
				return true
			})
		}
	}
}

// Only the route builders and the guarded methods may touch the callbacks
// or the identity of a started command. Use the actual field declarations so
// that type aliases and embedded preparations do not grant access.
func checkPreparedAccess(r *Report, pkg *appsource.Package) {
	private := map[types.Object]bool{}
	var protected []*types.Struct
	for _, name := range []string{"preparedCommand", "preparedAction"} {
		obj := pkg.Host.Scope().Lookup(name)
		if obj == nil {
			continue
		}
		if s, ok := obj.Type().Underlying().(*types.Struct); ok {
			protected = append(protected, s)
			for f := range s.Fields() {
				private[f] = f.Name() != "invocation"
			}
		}
	}
	if len(protected) == 0 {
		return
	}
	// Copying a whole value can restore the callbacks of a consumed action.
	// Check the underlying struct as well as named and promoted fields.
	unguarded := func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && private[pkg.Info.Uses[id]] {
			return true
		}
		e, ok := n.(ast.Expr)
		if !ok {
			return false
		}
		value := pkg.Info.Types[e]
		if !value.IsValue() || value.Type == nil {
			return false
		}
		s, ok := value.Type.Underlying().(*types.Struct)
		return ok && slices.ContainsFunc(protected, func(t *types.Struct) bool { return types.Identical(t, s) })
	}
	for _, file := range pkg.Files {
		rel := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
		for _, decl := range file.Decls {
			owner := "package"
			if fn, ok := decl.(*ast.FuncDecl); ok {
				if f, ok := pkg.Info.Defs[fn.Name].(*types.Func); ok {
					owner = rosterFunction(f)
				}
				if rel == "internal/app/command_routes.go" && slices.Contains([]string{"prepareTypedCommand", "preparedCommand.readyFor", "preparedCommand.start", "preparedCommand.apply"}, owner) ||
					rel == bindingFile && slices.Contains([]string{"prepareFeatureIntent", "availabilityContext.readingPage"}, owner) {
					continue
				}
			}
			for n := range ast.Preorder(decl) {
				if unguarded(n) {
					r.Violations = append(r.Violations, "unguarded prepared command access: "+rel+":"+owner)
					break
				}
			}
		}
	}
}

func rosterOwner(stack []ast.Node) string {
	for _, n := range stack {
		if fn, ok := n.(*ast.FuncDecl); ok {
			return fn.Name.Name
		}
	}
	return "package"
}

func executionType(t types.Type) bool {
	if t == nil {
		return false
	}
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Name() == "Execution" && slices.Contains([]string{kernelPackage, executionPackage}, named.Obj().Pkg().Path())
}

// fieldOfExecution also finds a field that an embedding struct promotes.
func fieldOfExecution(f *types.Var) bool {
	if f.Pkg() == nil || !slices.Contains([]string{kernelPackage, executionPackage}, f.Pkg().Path()) {
		return false
	}
	o := f.Pkg().Scope().Lookup("Execution")
	if o == nil {
		return false
	}
	fields, ok := o.Type().Underlying().(*types.Struct)
	return ok && slices.Contains(slices.Collect(fields.Fields()), f)
}

func executionUse(info *types.Info, expr ast.Expr, stack []ast.Node) bool {
	switch v := expr.(type) {
	case *ast.StarExpr:
		return !info.Types[v].IsValue() || !executionType(info.TypeOf(v))
	case *ast.CompositeLit:
		return !executionType(info.TypeOf(v))
	case *ast.Ident:
		// Selected names are judged where they are selected.
		if sel, ok := stack[len(stack)-1].(*ast.SelectorExpr); ok && sel.Sel == v && info.Selections[sel] != nil {
			return true
		}
		switch o := info.Uses[v].(type) {
		case *types.Func:
			return !handlesExecution(o)
		case *types.TypeName:
			// Another name or a wrapper would hide the execution from this check.
			if !executionType(o.Type()) {
				return true
			}
			for i, n := range stack {
				if f, ok := n.(*ast.FuncType); ok {
					return i+1 < len(stack) && stack[i+1] == f.Params
				}
			}
			return false
		}
	case *ast.SelectorExpr:
		s := info.Selections[v]
		if s == nil {
			return true
		}
		if f, ok := s.Obj().(*types.Func); ok {
			return !handlesExecution(f) || slices.Contains(executionUses, f.Name()) && f.Pkg().Path() == kernelPackage
		}
		if f, ok := s.Obj().(*types.Var); !ok || !fieldOfExecution(f) {
			return true
		}
		sel, ok := stack[len(stack)-1].(*ast.SelectorExpr)
		return ok && v.Sel.Name == "Kernel" && info.Selections[sel] != nil && info.Selections[sel].Kind() == types.MethodVal
	}
	return true
}

// keepsExecutionType reports whether an execution is used where it is still
// seen as one. Behind an interface or a type parameter this check loses it.
func keepsExecutionType(info *types.Info, expr ast.Expr, stack []ast.Node) bool {
	switch p := stack[len(stack)-1].(type) {
	case *ast.ParenExpr, *ast.SelectorExpr, *ast.BinaryExpr, *ast.ExprStmt:
		return true
	case *ast.StarExpr:
		return true // judged by executionUse
	case *ast.CallExpr:
		sig, ok := info.TypeOf(p.Fun).(*types.Signature)
		if !ok || instantiated(info, p.Fun) {
			return false
		}
		i := slices.Index(p.Args, expr)
		return i >= 0 && i < sig.Params().Len() && executionType(sig.Params().At(i).Type())
	case *ast.AssignStmt:
		if i := slices.Index(p.Rhs, expr); i >= 0 && len(p.Lhs) == len(p.Rhs) {
			id, blank := p.Lhs[i].(*ast.Ident)
			return blank && id.Name == "_" || executionType(info.TypeOf(p.Lhs[i]))
		}
		return slices.Contains(p.Lhs, expr)
	case *ast.ValueSpec:
		return p.Type == nil || executionType(info.TypeOf(p.Type))
	case *ast.Field:
		return true
	}
	return false
}

func instantiated(info *types.Info, fun ast.Expr) bool {
	switch f := ast.Unparen(fun).(type) {
	case *ast.IndexExpr, *ast.IndexListExpr:
		return true
	case *ast.SelectorExpr:
		return info.Instances[f.Sel].Type != nil
	case *ast.Ident:
		return info.Instances[f].Type != nil
	}
	return false
}

// handlesExecution reports a function of the command kernel or of cmdexec that
// takes, returns or belongs to an execution.
func handlesExecution(f *types.Func) bool {
	if f.Pkg() == nil || !slices.Contains([]string{kernelPackage, executionPackage}, f.Pkg().Path()) {
		return false
	}
	sig := f.Signature()
	if sig.Recv() != nil && executionType(sig.Recv().Type()) {
		return true
	}
	for _, list := range []*types.Tuple{sig.Params(), sig.Results()} {
		for v := range list.Variables() {
			if executionType(v.Type()) {
				return true
			}
		}
	}
	return false
}

// The About window opens two fixed pages, for the window that offered them.
func checkAboutLinks(r *Report, packages []*appsource.Package) {
	required := map[string][]string{
		"prepareLink": {"args.Token != token", "v.url = buildinfo.RepositoryURL", "v.url = buildinfo.RepositoryURL + \"/releases\""},
		"Apply":       {"v.token != h.About().Token(h.Run())", "open(v.url)", "e.Kernel.CommitGuard("},
	}
	for _, pkg := range packages {
		if pkg.Path != featurePackage+"/about" {
			continue
		}
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || required[fn.Name.Name] == nil {
					continue
				}
				if !slices.ContainsFunc(required[fn.Name.Name], func(text string) bool { return !strings.Contains(nodePublicationText(fn.Body), text) }) {
					delete(required, fn.Name.Name)
				}
			}
		}
		if len(required) != 0 {
			r.Violations = append(r.Violations, "updates About link or original action guard missing: "+strings.TrimPrefix(pkg.Path, "xggit/"))
		}
	}
}
