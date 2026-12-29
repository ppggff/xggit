package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"xggit/internal/appsource"
)

// A prepared reading may outlive the event that created it. Constrain the
// executable field even when a new caller is outside the UI call graph.
// The declaring methods are reviewed separately, including their branches.
var readingOperations = map[string][]string{
	"App.prepareHistoryCommand":        {"applyHistoryLoad", "applyHistoryFold", "applyReferenceScope", "applyHistoryConfiguration", "applyHistoryInputs", "applyHistoryStep", "applyFileReadingOptions", "applyMainHistory", "openIdentitySearch", "openRelatedReferences"},
	"App.preparePageRequest":           {"applyPageRequest"},
	"App.prepareVisit":                 {"applyRecentVisit"},
	"App.prepareDiscussionRead":        {"applyTodoOpen", "openCollaborationLocation"},
	"App.resolveFixedFileNavigation":   {"applyFixedFileNavigation"},
	"App.prepareShowIntent":            {"applyCLIShow"},
	"App.prepareDisplay":               {"applyReadingPresentation"},
	"App.resolveCatalogWrite":          {"applyCatalogWrite"},
	"catalogHost.ActivateCatalogEntry": {"applyCatalogActivation"},
	"catalogHost.RebindCatalogSource":  {"applyCatalogSource"},
}

func checkReadingOperations(r *Report, p *appsource.Package) {
	intent := p.Host.Scope().Lookup("readLifecycleIntent")
	if intent == nil {
		return
	}
	slot, _, _ := types.LookupFieldOrMethod(intent.Type(), true, p.Host, "operation")
	if slot == nil {
		return
	}
	for _, file := range p.Files {
		for _, decl := range file.Decls {
			owner := ""
			if fn, ok := decl.(*ast.FuncDecl); ok {
				if f, ok := p.Info.Defs[fn.Name].(*types.Func); ok {
					owner = rosterFunction(f)
				}
			}
			ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
				switch x := n.(type) {
				case *ast.CompositeLit:
					if receiverName(p.Info.TypeOf(x)) != "readLifecycleIntent" || len(x.Elts) == 0 {
						return true
					}
					if _, keyed := x.Elts[0].(*ast.KeyValueExpr); keyed {
						return true
					}
				case *ast.Ident:
					if p.Info.Uses[x] != slot || reviewedReadingUse(p, owner, x, stack) {
						return true
					}
				default:
					return true
				}
				pos := p.FileSet.PositionFor(n.Pos(), false)
				r.Violations = append(r.Violations, "unreviewed reading operation in "+owner+": "+p.File(pos.Filename))
				return true
			})
		}
	}
}

func reviewedReadingUse(p *appsource.Package, owner string, id *ast.Ident, stack []ast.Node) bool {
	parent := stack[len(stack)-1]
	var value ast.Expr
	switch s := parent.(type) {
	case *ast.KeyValueExpr:
		if s.Key != id {
			return false
		}
		value = s.Value
	case *ast.SelectorExpr:
		switch at := stack[len(stack)-2].(type) {
		case *ast.AssignStmt:
			if len(at.Lhs) != 1 || len(at.Rhs) != 1 || at.Lhs[0] != s {
				return false
			}
			value = at.Rhs[0]
		case *ast.BinaryExpr:
			return owner == "App.applyReadLifecycle" && at.Op == token.EQL && at.X == s && p.Info.Types[at.Y].IsNil()
		case *ast.CallExpr:
			ret, _ := stack[len(stack)-3].(*ast.ReturnStmt)
			return owner == "App.applyReadLifecycle" && at.Fun == s && ret != nil && len(ret.Results) == 1 && ret.Results[0] == at
		default:
			return false
		}
	default:
		return false
	}
	if owner == "App.beginReadLifecycle" {
		return p.Info.Types[value].IsNil()
	}
	// Only the two audited adapters construct closures. Other values must
	// be method expressions on the host itself, never a bound widget method.
	if call, ok := ast.Unparen(value).(*ast.CallExpr); ok {
		fn := resolvedTargetFunc(p.Info, call.Fun)
		if fn == nil || fn.Pkg() != p.Host || fn.Signature().Recv() != nil || len(call.Args) != 1 {
			return false
		}
		if fn.Name() == "visitStep" {
			return owner == "App.prepareVisit" && slices.Contains([]string{"1", "-1"}, nodePublicationText(call.Args[0]))
		}
		if fn.Name() != "readValue" {
			return false
		}
		value = call.Args[0]
	}
	sel, ok := ast.Unparen(value).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	method := p.Info.Selections[sel]
	return method != nil && method.Kind() == types.MethodExpr && method.Obj().Pkg() == p.Host && receiverName(method.Recv()) == "App" && slices.Contains(readingOperations[owner], method.Obj().Name())
}
