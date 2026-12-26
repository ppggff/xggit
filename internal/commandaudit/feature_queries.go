package commandaudit

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// queryReads are the methods with which a query looks something up. None of
// them changes anything or hands out what a caller could change.
var queryReads = []string{
	"(xggit/internal/feature/palette.Host).Window",
	"(xggit/internal/feature/palette.Window).Validate",
	"(xggit/internal/feature/sequence.Host).SequenceResult",

	"(xggit/internal/feature/cli.Host).Before",
	"(xggit/internal/feature/cli.Host).Specifications",
	"(xggit/internal/feature/cli.Host).Result",
	"(xggit/internal/feature/cli.Host).Status",
	"(xggit/internal/feature/cli.Host).Context",
	"(xggit/internal/feature/cli.ContextArgs).request",

	"(xggit/internal/feature/discussion.Host).Lookup",
	"(xggit/internal/feature/discussion.Observation).Answer",
	"(xggit/internal/feature/operations.Host).Store",
	"(*xggit/internal/operation.Store).ReceiptSnapshot",
	"(*xggit/internal/operation.ReceiptHistory).Summary",
}

// checkFeatureQueries refuses queries that do more than read. They run without
// a record or a receipt, so nothing else would show what they have done.
func checkFeatureQueries(r *Report, packages []*appsource.Package) {
	for _, pkg := range packages {
		answers := map[types.Object]bool{}
		for _, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 2 {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					fn, ok := pkg.Info.Uses[sel.Sel].(*types.Func)
					if ok && fn.FullName() == featurePackage+"."+queryConstructor {
						id, _ := call.Args[1].(*ast.Ident)
						answer, declared := pkg.Info.Uses[id].(*types.Func)
						if !declared {
							r.Violations = append(r.Violations, fmt.Sprintf("query is not answered by a declared function: %s:%d", pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename), pkg.FileSet.Position(call.Pos()).Line))
						}
						answers[answer] = true
					}
				}
				return true
			})
		}
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || !answers[pkg.Info.Defs[fn.Name]] {
					continue
				}
				rel := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
				ast.PreorderStack(fn.Body, nil, func(n ast.Node, stack []ast.Node) bool {
					if !queryUse(pkg.Info, n, stack) {
						r.Violations = append(r.Violations, "query does more than read: "+rel+":"+fn.Name.Name)
					}
					return true
				})
			}
		}
	}
}

func queryUse(info *types.Info, n ast.Node, stack []ast.Node) bool {
	if expr, ok := n.(ast.Expr); ok && info.Types[expr].IsValue() && queryOwner(info.TypeOf(expr)) && !called(expr, stack) {
		return false
	}
	switch v := n.(type) {
	case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt, *ast.SendStmt:
		return false
	case *ast.AssignStmt:
		return !slices.ContainsFunc(v.Lhs, func(lhs ast.Expr) bool { _, local := lhs.(*ast.Ident); return !local })
	case *ast.IncDecStmt:
		_, local := v.X.(*ast.Ident)
		return local
	case *ast.CallExpr:
		if info.Types[v.Fun].IsType() || info.Types[v.Fun].IsBuiltin() {
			return true
		}
		sel, ok := v.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		fn, ok := info.Uses[sel.Sel].(*types.Func)
		if !ok || !slices.Contains(queryReads, fn.FullName()) {
			return false
		}
		if fn.FullName() == "(xggit/internal/feature/palette.Host).Window" {
			// Only validation may consume the transient lookup context. In particular
			// a query must never return its resolver functions or native text index.
			if len(stack) < 2 {
				return false
			}
			use, ok := stack[len(stack)-1].(*ast.SelectorExpr)
			parent, call := stack[len(stack)-2].(*ast.CallExpr)
			return ok && call && use.X == v && use.Sel.Name == "Validate" && parent.Fun == use
		}
		return true
	case *ast.Ident:
		// Variables of the package outlive the query.
		o, ok := info.Uses[v].(*types.Var)
		return !ok || o.IsField() || o.Pkg() == nil || o.Parent() != o.Pkg().Scope()
	case *ast.SelectorExpr:
		if s := info.Selections[v]; s != nil && s.Kind() != types.FieldVal {
			call, ok := stack[len(stack)-1].(*ast.CallExpr)
			return ok && call.Fun == v
		}
	}
	return true
}

// queryOwner reports a value with methods that change something. A query may
// only call it, not keep it or return it.
func queryOwner(t types.Type) bool {
	name := typeName(t)
	return strings.HasPrefix(name, featurePackage+"/") && strings.HasSuffix(name, ".Host") || slices.ContainsFunc(queryReads, func(read string) bool {
		return strings.HasPrefix(read, "(*"+name+").") && name != "xggit/internal/operation.ReceiptHistory"
	})
}

func called(expr ast.Expr, stack []ast.Node) bool {
	sel, ok := stack[len(stack)-1].(*ast.SelectorExpr)
	return ok && sel.X == expr
}
