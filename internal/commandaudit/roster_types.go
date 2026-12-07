package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"

	"xggit/internal/appsource"
)

// Go permits a live owner pointer to be converted to a defined type of the
// same layout. Also follow concrete owner types through local generic helpers.
type rosterShapes struct {
	owners     []types.Type
	parameters map[types.Type]bool
	addressed  map[*types.Var]bool
}

func (g rosterShapes) replacesOwner(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if g.parameters[t] {
		return true
	}
	if _, ok := t.Underlying().(*types.Struct); ok {
		for _, owner := range g.owners {
			if types.IdenticalIgnoreTags(t.Underlying(), owner.Underlying()) {
				return true
			}
		}
	}
	return false
}

func workspaceRosterShapes(pkg *appsource.Package) rosterShapes {
	g := rosterShapes{parameters: map[types.Type]bool{}, addressed: map[*types.Var]bool{}}
	for expr := range pkg.Info.Types {
		if u, ok := expr.(*ast.UnaryExpr); ok && u.Op == token.AND {
			if v := localRosterVar(pkg.Info, u.X); v != nil {
				g.addressed[v] = true
			}
		}
	}
	for _, name := range []string{"App", "session"} {
		if obj := pkg.Host.Scope().Lookup(name); obj != nil {
			g.owners = append(g.owners, obj.Type())
		}
	}
	type binding struct{ arg, param types.Type }
	var bindings []binding
	for id, inst := range pkg.Info.Instances {
		fn, ok := pkg.Info.Uses[id].(*types.Func)
		if !ok || fn.Pkg() != pkg.Host {
			continue
		}
		params := fn.Signature().TypeParams()
		for i := 0; i < params.Len(); i++ {
			bindings = append(bindings, binding{inst.TypeArgs.At(i), params.At(i)})
		}
	}
	// Each method on a generic type declares its own receiver type parameters.
	for _, sel := range pkg.Info.Selections {
		fn, ok := sel.Obj().(*types.Func)
		if !ok || fn.Pkg() != pkg.Host {
			continue
		}
		params := fn.Origin().Signature().RecvTypeParams()
		if params.Len() == 0 {
			continue
		}
		recv := types.Unalias(fn.Signature().Recv().Type())
		if ptr, ok := recv.(*types.Pointer); ok {
			recv = types.Unalias(ptr.Elem())
		}
		named, ok := recv.(*types.Named)
		if !ok || named.TypeArgs().Len() != params.Len() {
			continue
		}
		for i := 0; i < params.Len(); i++ {
			bindings = append(bindings, binding{named.TypeArgs().At(i), params.At(i)})
		}
	}
	// A generic wrapper can forward its type argument to another helper.
	for changed := true; changed; {
		changed = false
		for _, b := range bindings {
			if !g.parameters[b.param] && g.replacesOwner(b.arg) {
				g.parameters[b.param] = true
				changed = true
			}
		}
	}
	return g
}
