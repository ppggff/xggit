// navigation-inventory lists direct foreground reads and navigation state
// writes in the production App package. Run from the repository root.
package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

func main() {
	if err := report(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func report() error {
	pkg, err := appsource.Load(".")
	if err != nil {
		return err
	}
	var rows []string
	for _, f := range pkg.Files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			access := accesses(fn, pkg.Info)
			if len(access) != 0 {
				pos := pkg.FileSet.Position(fn.Pos())
				rows = append(rows, fmt.Sprintf("%s:%d\t%s\t%s", filepath.Base(pos.Filename), pos.Line, fn.Name.Name, strings.Join(access, ", ")))
			}
		}
	}
	for _, row := range rows {
		fmt.Println(row)
	}
	return nil
}

// The identity comes from the Go type checker even for a local alias, a slot
// reached through a struct, or a field mentioned in a keyed struct literal.
func field(t types.Type, name string) string {
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != appsource.Path {
		return ""
	}
	switch owner := n.Obj().Name(); owner {
	case "App":
		if name == "selected" || name == "sessions" || name == "current" {
			return owner + "." + name
		}
	case "workspaceTabs":
		if name == "repositories" || name == "pages" {
			return owner + "." + name
		}
	case "session":
		if name == "active" || name == "pages" || name == "workPages" || name == "current" {
			return owner + "." + name
		}
	}
	return ""
}

func accesses(fn *ast.FuncDecl, info *types.Info) []string {
	marks := map[string]bool{}
	markWrite := func(expr ast.Expr) {
		for {
			switch v := expr.(type) {
			case *ast.IndexExpr:
				expr = v.X
			case *ast.SliceExpr:
				expr = v.X
			case *ast.SelectorExpr:
				if sel := info.Selections[v]; sel != nil {
					if key := field(sel.Recv(), v.Sel.Name); key != "" {
						marks["write "+key] = true
					}
				}
				return
			default:
				return
			}
		}
	}
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.SelectorExpr:
			if sel := info.Selections[n]; sel != nil {
				if key := field(sel.Recv(), n.Sel.Name); key != "" && (n.Sel.Name == "current" || n.Sel.Name == "selected" || n.Sel.Name == "active") {
					marks["use "+key] = true
				}
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				markWrite(lhs)
			}
		case *ast.IncDecStmt:
			markWrite(n.X)
		case *ast.CallExpr:
			if callee, ok := n.Fun.(*ast.SelectorExpr); ok {
				if sel := info.Selections[callee]; sel != nil && sel.Obj().Pkg() != nil && sel.Obj().Pkg().Path() == "xggit/internal/workspacenav" {
					owner := "workspacenav.Tabs"
					if recv, ok := callee.X.(*ast.SelectorExpr); ok {
						if f := info.Selections[recv]; f != nil {
							if key := field(f.Recv(), recv.Sel.Name); key != "" {
								owner = key
							}
						}
					}
					switch callee.Sel.Name {
					case "Index", "Current":
						marks["use "+owner+"."+callee.Sel.Name] = true
					case "Install", "Append", "Reopen", "Replace", "CloseAt", "Select", "SelectAt":
						marks["write "+owner+"."+callee.Sel.Name] = true
					}
				}
			}
			if len(n.Args) == 0 {
				break
			}
			switch callee := n.Fun.(type) {
			case *ast.Ident:
				if _, ok := info.Uses[callee].(*types.Builtin); ok {
					switch callee.Name {
					case "clear", "copy", "delete", "append":
						markWrite(n.Args[0])
					}
				}
			case *ast.SelectorExpr:
				if obj := info.Uses[callee.Sel]; obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "slices" {
					switch obj.Name() {
					case "Delete", "DeleteFunc", "Insert", "Replace", "Reverse", "SortFunc", "SortStableFunc":
						markWrite(n.Args[0])
					}
				}
			}
		case *ast.CompositeLit:
			for _, elt := range n.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if id, ok := kv.Key.(*ast.Ident); ok {
					if key := field(info.TypeOf(n), id.Name); key != "" {
						marks["init "+key] = true
					}
				}
			}
		}
		return true
	})
	return slices.Sorted(maps.Keys(marks))
}
