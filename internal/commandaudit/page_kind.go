package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"

	"xggit/internal/appsource"
)

const pageKindPackage = "xggit/internal/pagekind"

// pageKindTable is the only function that may choose between kinds of page.
// Elsewhere code asks for a trait or a behavior, or names the one kind it is.
const pageKindTable, pageKindFile = "behaviorOf", "internal/app/page_kinds.go"

// pageBehaviorUses names the one function that runs each ability that reads or
// installs something. What the table holds for it is called from nowhere else.
var pageBehaviorUses = map[string]string{
	"view": "workspace", "refresh": "refreshPage", "restore": "continueRestoredPageRead", "reopen": "rebuildRecentTypedPage",
}

func isPageKind(t types.Type) bool {
	if t == nil {
		return false
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == pageKindPackage && named.Obj().Name() == "Kind"
}

// checkPageKinds keeps the kinds of page in their two tables: the traits in
// pagekind and the behavior in the application.
func checkPageKinds(r *Report, packages []*appsource.Package) {
	for _, pkg := range packages {
		if pkg.Path == pageKindPackage {
			continue
		}
		held := map[*types.Func]string{}
		for ability, values := range pageBehaviorValues(&targetPackage{Package: pkg}) {
			for _, v := range values {
				if fn := resolvedTargetFunc(pkg.Info, v); fn != nil && pageBehaviorUses[ability] != "" {
					held[fn] = ability
				} else if fn == nil {
					r.Violations = append(r.Violations, "page kind table holds something other than a function: "+ability)
				}
			}
		}
		for _, file := range pkg.Files {
			rel := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
			for _, decl := range file.Decls {
				fn, _ := decl.(*ast.FuncDecl)
				name := ""
				if fn != nil {
					name = fn.Name.Name
				}
				table := fn != nil && fn.Recv == nil && name == pageKindTable && rel == pageKindFile
				filling := fn != nil && rel == pageKindFile && readsPageBehavior(pkg.Info.Defs[fn.Name].(*types.Func))
				issue := func(reason string) {
					r.Violations = append(r.Violations, "page kind "+reason+" in "+name+": "+rel)
				}
				ast.Inspect(decl, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.BasicLit:
						if x.Kind == token.STRING && isPageKind(pkg.Info.TypeOf(x)) {
							issue("written as text " + x.Value)
						}
					case *ast.SwitchStmt:
						if x.Tag != nil && isPageKind(pkg.Info.TypeOf(x.Tag)) && !table {
							issue("branches outside its table")
						}
					case *ast.CompositeLit:
						if m, ok := pkg.Info.TypeOf(x).Underlying().(*types.Map); ok && isPageKind(m.Key()) && len(x.Elts) > 0 {
							issue("gains another table")
						}
					case *ast.SelectorExpr:
						if filling {
							break
						}
						if ability := pageBehaviorField(pkg.Info, x); pageBehaviorUses[ability] != "" && pageBehaviorUses[ability] != name {
							issue("runs its " + ability + " outside " + pageBehaviorUses[ability])
						}
						if fn := resolvedTargetFunc(pkg.Info, x); fn != nil && held[fn] != "" {
							issue("goes around its table with " + fn.Name())
						}
					case *ast.BinaryExpr:
						if pageKindAsText(pkg.Info, x) {
							issue("compared as text")
						}
					}
					return true
				})
			}
		}
	}
}

// pageKindAsText finds a comparison that turns the kind back into a string.
func pageKindAsText(info *types.Info, x *ast.BinaryExpr) bool {
	if x.Op != token.EQL && x.Op != token.NEQ {
		return false
	}
	for _, side := range []ast.Expr{x.X, x.Y} {
		call, ok := ast.Unparen(side).(*ast.CallExpr)
		if ok && len(call.Args) == 1 && info.Types[call.Fun].IsType() && isPageKind(info.TypeOf(call.Args[0])) {
			return true
		}
	}
	return false
}
