package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// plainTypes are data although their own fields do not show it: values of other
// modules, and a text that never changes once it is made.
var plainTypes = []string{"time.Time", "hash/maphash.Seed", "github.com/egoist/mygo/ui/editor.Selection", "github.com/egoist/mygo/ui/editor.Token", "xggit/internal/readingcontrol.Text"}

// checkFeatureState keeps the state and the content of a feature plain data that
// only their package can change. State is one, and so is every structure that
// the engine holds directly. The engine itself may have slots and
// components, but neither a host nor a callback: those belong to one command.
func checkFeatureState(r *Report, packages []*appsource.Package) {
	checkFeatureVariables(r, packages)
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
				// The immutable document holds detached patch data and three
				// unexported, frozen text indexes. An editor buffer elsewhere,
				// including on State itself, may retain editing authority.
				if pkg.Path == "xggit/internal/feature/body" {
					switch typeName(t) {
					case "github.com/egoist/mygo/ui/editor.Buffer":
						if slices.Contains([]string{"State.model.source", "State.model.old", "State.model.next"}, where) {
							return
						}
					case "github.com/egoist/mygo/ui/editor.DiffLineRange", "github.com/egoist/mygo/ui/editor.DiffHunk", "github.com/egoist/mygo/ui/editor.PatchHunk", "github.com/egoist/mygo/ui/editor.FilePatch":
						return
					}
				}
				if slices.Contains(plainTypes, typeName(t)) {
					return
				}
				if _, basic := t.Underlying().(*types.Basic); !basic && !strings.HasPrefix(named.Obj().Pkg().Path(), "xggit/") && !plainReadingLayout(pkg.Path, where, typeName(t)) {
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
		checkBorrowedCollections(pkg, issue)
		scope := pkg.Host.Scope()
		names := []string{"State"}
		if pkg.Path == "xggit/internal/feature/pages" {
			names = append(names, "Primary", "PendingDetail")
		}
		switch pkg.Path {
		case "xggit/internal/feature/history":
			names = append(names, "Observation")
		case "xggit/internal/feature/undo":
			names = append(names, "Queue", "Delivery")
		case "xggit/internal/feature/avatars":
			names = append(names, "Authors")
		case "xggit/internal/feature/external":
			names = append(names, "Window", "Repository")
		}
		if pkg.Path == "xggit/internal/feature/workspace" {
			names = append(names, "Offline", "Deferred", "InputState")
		}
		for _, root := range names {
			state := scope.Lookup(root)
			if state == nil {
				continue
			}
			// A type parameter by itself does not reveal which data a
			// stack keeps. Inspect the concrete type of each use,
			// including inferred types and local aliases.
			if named, ok := types.Unalias(state.Type()).(*types.Named); ok && named.TypeParams().Len() > 0 {
				checked := map[types.Type]bool{}
				for _, client := range packages {
					for _, value := range client.Info.Types {
						if value.Type == nil {
							continue
						}
						t, ok := types.Unalias(value.Type).(*types.Named)
						if !ok || typeName(t) != typeName(named) || checked[t] || t.TypeArgs().Len() == 0 {
							continue
						}
						// A method receiver State[T] still has the defining
						// package's abstract parameter. Concrete internal uses
						// and every caller's instantiation are checked below.
						if client.Path == pkg.Path && t.TypeArgs().Len() == 1 {
							if _, abstract := t.TypeArgs().At(0).(*types.TypeParam); abstract {
								continue
							}
						}
						checked[t] = true
						plain(root, t, nil)
					}
				}
				if len(checked) == 0 {
					issue(root, "has no checked concrete use")
				}
			} else {
				plain(root, state.Type(), nil)
			}
			for m := range methodsOf(state.Type()) {
				if _, inPlace := m.Signature().Recv().Type().(*types.Pointer); inPlace && m.Exported() {
					issue(root+"."+m.Name(), "is changed in place")
				}
			}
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

func methodsOf(t types.Type) iter.Seq[*types.Func] {
	if named, ok := types.Unalias(t).(*types.Named); ok {
		return named.Methods()
	}
	return func(func(*types.Func) bool) {}
}

// checkFeatureVariables keeps the variables of the feature packages as they were
// declared. What a feature remembers belongs in its State or Engine, where the
// application can save it and a command can be judged by it.
func checkFeatureVariables(r *Report, packages []*appsource.Package) {
	owned := func(v types.Object) bool {
		_, ok := v.(*types.Var)
		return ok && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() && (v.Pkg().Path() == "xggit/internal/feature" || strings.HasPrefix(v.Pkg().Path(), "xggit/internal/feature/"))
	}
	for _, pkg := range packages {
		issue := func(v types.Object, what string) {
			r.Violations = append(r.Violations, "feature variable "+what+": "+strings.TrimPrefix(v.Pkg().Path(), "xggit/")+":"+v.Name())
		}
		// changed follows an element or a field back to the variable it is in.
		changed := func(x ast.Expr) {
			for {
				switch v := ast.Unparen(x).(type) {
				case *ast.IndexExpr:
					x = v.X
				case *ast.SliceExpr:
					x = v.X
				case *ast.StarExpr:
					x = v.X
				case *ast.SelectorExpr:
					if used := pkg.Info.Uses[v.Sel]; used != nil && owned(used) {
						issue(used, "changes")
						return
					}
					x = v.X
				case *ast.Ident:
					if used := pkg.Info.Uses[v]; used != nil && owned(used) {
						issue(used, "changes")
					}
					return
				default:
					return
				}
			}
		}
		for _, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.ValueSpec:
					for _, name := range x.Names {
						if v := pkg.Info.Defs[name]; v != nil && name.Name != "_" && owned(v) && len(x.Values) == 0 {
							issue(v, "has no value")
						}
					}
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						changed(lhs)
					}
				case *ast.IncDecStmt:
					changed(x.X)
				case *ast.RangeStmt:
					if x.Tok == token.ASSIGN {
						changed(x.Key)
						changed(x.Value)
					}
				case *ast.UnaryExpr:
					if x.Op == token.AND {
						changed(x.X)
					}
				case *ast.CallExpr:
					if id, ok := x.Fun.(*ast.Ident); ok && len(x.Args) > 0 && slices.Contains([]string{"delete", "clear", "copy"}, id.Name) {
						changed(x.Args[0])
					}
				}
				return true
			})
		}
	}
}

// A page snapshot retains the previous column order, widths and selected
// diff range. Check every nested field of these two external value types,
// so a future callback or component inside either one fails the same gate.
func plainReadingLayout(pkg, path, name string) bool {
	var prefixes []string
	switch pkg {
	case "xggit/internal/feature/pages":
		prefixes = []string{"Primary.slot.next.saved.Reading.", "PendingDetail.slot.next.Reading.Reading."}
	case "xggit/internal/feature/undo":
		prefixes = []string{"State.past.Stored.Closed.Reading.", "State.future.Stored.Closed.Reading."}
	case "xggit/internal/feature/workspace":
		for _, root := range []string{"State.records.", "Offline.record."} {
			for _, entry := range []string{"Pages", "WorkPages", "Trail.Visits", "Undo.Closed", "Redo.Closed"} {
				prefixes = append(prefixes, root+entry+".Reading.")
			}
		}
	}
	for _, prefix := range prefixes {
		field, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		switch name {
		case "github.com/egoist/mygo/ui.TableLayout":
			return slices.Contains([]string{"Columns", "FilesColumns", "MatchesColumns", "BlameColumns"}, field)
		case "github.com/egoist/mygo/ui/editor.DiffLineRange":
			return field == "Diff.Selected"
		}
	}
	return false
}

// checkBorrowedCollections rejects a method that publishes the receiver's own
// map or slice. Indexing, reslicing and conversions between collection types
// can all preserve the original storage. A clone or a read-only view can be
// returned instead. Nested values also need their feature's isolation tests.
func checkBorrowedCollections(pkg *appsource.Package, issue func(string, string)) {
	for _, file := range pkg.Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() || len(fn.Recv.List[0].Names) != 1 || fn.Body == nil {
				continue
			}
			receiver := pkg.Info.Defs[fn.Recv.List[0].Names[0]]
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				ret, ok := n.(*ast.ReturnStmt)
				if !ok {
					return true
				}
				for _, e := range ret.Results {
					if borrowedCollection(pkg.Info, e, receiver) {
						issue(FunctionName(pkg.FileSet, fn), "returns writable storage")
					}
				}
				return true
			})
		}
	}
}

func borrowedCollection(info *types.Info, e ast.Expr, receiver types.Object) bool {
	switch info.TypeOf(e).Underlying().(type) {
	case *types.Map, *types.Slice:
	default:
		return false
	}
	for {
		switch v := ast.Unparen(e).(type) {
		case *ast.Ident:
			return info.Uses[v] == receiver
		case *ast.SelectorExpr:
			e = v.X
		case *ast.StarExpr:
			e = v.X
		case *ast.IndexExpr:
			e = v.X
		case *ast.SliceExpr:
			e = v.X
		case *ast.CallExpr:
			if !info.Types[v.Fun].IsType() || len(v.Args) != 1 {
				return false
			}
			switch info.TypeOf(v.Args[0]).Underlying().(type) {
			case *types.Map, *types.Slice:
				e = v.Args[0]
			default:
				return false
			}
		default:
			return false
		}
	}
}
