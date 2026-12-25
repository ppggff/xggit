package commandaudit

import (
	"go/types"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// plainTypes are data although their own fields do not show it: values of other
// modules, and a text that never changes once it is made.
var plainTypes = []string{"time.Time", "github.com/egoist/mygo/ui/editor.Selection", "github.com/egoist/mygo/ui/editor.Token", "xggit/internal/readingcontrol.Text"}

// checkFeatureState keeps the state and the content of a feature plain data that
// only their package can change. State is one, and so is every structure that
// the engine holds directly. The engine itself may have slots and
// components, but neither a host nor a callback: those belong to one command.
func checkFeatureState(r *Report, packages []*appsource.Package) {
	for _, pkg := range packages {
		if !strings.HasPrefix(pkg.Path, "xggit/internal/feature/") {
			continue
		}
		issue := func(where, what string) {
			r.Violations = append(r.Violations, "feature state "+what+": "+strings.TrimPrefix(pkg.Path, "xggit/")+":"+where)
		}
		var plain func(where string, t types.Type, seen []types.Type)
		plain = func(where string, t types.Type, seen []types.Type) {
			if slices.ContainsFunc(seen, func(s types.Type) bool { return types.Identical(s, t) }) {
				return
			}
			seen = append(seen, t)
			if named, ok := types.Unalias(t).(*types.Named); ok && named.Obj().Pkg() != nil {
				if slices.Contains(plainTypes, typeName(t)) {
					return
				}
				if _, basic := t.Underlying().(*types.Basic); !basic && !strings.HasPrefix(named.Obj().Pkg().Path(), "xggit/") {
					issue(where, "holds something that acts")
					return
				}
			}
			switch v := t.Underlying().(type) {
			case *types.Basic:
				if v.Kind() == types.UnsafePointer || v.Kind() == types.Uintptr {
					issue(where, "holds an address")
				}
			case *types.Struct:
				for field := range v.Fields() {
					if len(seen) == 1 && field.Exported() {
						issue(where+"."+field.Name(), "can be changed from outside")
					}
					plain(where+"."+field.Name(), field.Type(), seen)
				}
			case *types.Array:
				plain(where, v.Elem(), seen)
			case *types.Slice:
				plain(where, v.Elem(), seen)
			case *types.Map:
				plain(where, v.Key(), seen)
				plain(where, v.Elem(), seen)
			case *types.Pointer:
				plain(where, v.Elem(), seen)
			default:
				issue(where, "holds something that acts")
			}
		}
		scope := pkg.Host.Scope()
		if state := scope.Lookup("State"); state != nil {
			plain("State", state.Type(), nil)
		}
		for _, name := range []string{"Engine", "Controller"} {
			engine, ok := scope.Lookup(name).(*types.TypeName)
			if !ok {
				continue
			}
			fields, ok := engine.Type().Underlying().(*types.Struct)
			if !ok {
				issue(name, "is no structure")
				continue
			}
			for field := range fields.Fields() {
				where, t := name+"."+field.Name(), field.Type()
				if field.Exported() && field.Name() != "State" {
					issue(where, "can be changed from outside")
				}
				named, _ := types.Unalias(t).(*types.Named)
				switch v := t.Underlying().(type) {
				case *types.Struct:
					if named == nil || named.Obj().Pkg() == pkg.Host && field.Name() != "State" {
						plain(where, t, nil)
					}
				case *types.Interface:
					if v.NumMethods() == 0 || servesFeature(v) {
						issue(where, "keeps a host")
					}
				case *types.Signature, *types.Chan:
					issue(where, "holds something that acts")
				case *types.Map, *types.Slice, *types.Array:
					if elem, ok := t.Underlying().(interface{ Elem() types.Type }); ok {
						if _, ok := elem.Elem().Underlying().(*types.Signature); ok {
							issue(where, "holds something that acts")
						}
					}
				}
			}
		}
	}
}

// servesFeature reports an interface that the application implements for the
// commands of a feature.
func servesFeature(v *types.Interface) bool {
	for m := range v.Methods() {
		if m.Name() == "StateToken" || m.Name() == "Closing" {
			return true
		}
	}
	return false
}
