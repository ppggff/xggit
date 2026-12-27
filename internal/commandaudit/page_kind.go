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
						if !table && choosesPageKind(pkg.Info, x) {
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
						if !table && (x.Op == token.LAND || x.Op == token.LOR) && groupsPageKinds(pkg.Info, x) {
							issue("groups page kinds outside their table")
						}
					case *ast.IfStmt:
						if other, ok := x.Else.(*ast.IfStmt); !table && ok && groupsPageKinds(pkg.Info, x.Cond, other.Cond) {
							issue("groups page kinds outside their table")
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
	return convertsPageKind(info, x.X) || convertsPageKind(info, x.Y)
}

// convertsPageKind reports a kind that is turned into another type.
func convertsPageKind(info *types.Info, e ast.Expr) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	return ok && len(call.Args) == 1 && info.Types[call.Fun].IsType() && isPageKind(info.TypeOf(call.Args[0]))
}

// choosesPageKind reports a switch over the kind, also over what the kind was
// converted to, and one without a tag that compares it in two cases or more.
func choosesPageKind(info *types.Info, x *ast.SwitchStmt) bool {
	if x.Tag != nil {
		return isPageKind(info.TypeOf(x.Tag)) || convertsPageKind(info, x.Tag)
	}
	compared := 0
	for _, stmt := range x.Body.List {
		for _, e := range stmt.(*ast.CaseClause).List {
			if v, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && v.Op == token.EQL && (isPageKind(info.TypeOf(v.X)) || isPageKind(info.TypeOf(v.Y))) {
				compared++
				break
			}
		}
	}
	return compared > 1
}

// An identity check can reject a stale page. Combining distinct constants
// for the same page describes a capability and belongs in pagekind.Traits.
func groupsPageKinds(info *types.Info, conditions ...ast.Expr) bool {
	var seen map[string]string
	var visit func(ast.Expr) bool
	visit = func(e ast.Expr) bool {
		switch x := ast.Unparen(e).(type) {
		case *ast.UnaryExpr:
			return x.Op == token.NOT && visit(x.X)
		case *ast.BinaryExpr:
			switch x.Op {
			case token.LAND, token.LOR:
				return visit(x.X) || visit(x.Y)
			case token.EQL, token.NEQ:
				if !isPageKind(info.TypeOf(x.X)) || !isPageKind(info.TypeOf(x.Y)) {
					return false
				}
				subject, kind := x.X, x.Y
				if info.Types[subject].Value != nil {
					subject, kind = kind, subject
				}
				value := info.Types[kind].Value
				if value == nil || info.Types[subject].Value != nil {
					return false
				}
				key := nodePublicationText(ast.Unparen(subject))
				if first, ok := seen[key]; ok {
					return first != value.ExactString()
				}
				if seen == nil {
					seen = map[string]string{}
				}
				seen[key] = value.ExactString()
			}
		}
		return false
	}
	for _, cond := range conditions {
		if visit(cond) {
			return true
		}
	}
	return false
}
