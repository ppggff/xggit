package commandaudit

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// The form, history of runs and sequence execution must derive their choices
// from the declaration. Registration names commands. A native action may name
// its destination. Comparing an installed ID to choose behavior is forbidden.
func checkCommandConsumers(r *Report, root string, packages []*appsource.Package) error {
	files := map[string]bool{"internal/app/page_command_target.go": true}
	roster, err := os.ReadFile(filepath.Join(root, "internal/structure/files.txt"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for line := range strings.Lines(string(roster)) {
		fields := strings.Fields(line)
		if len(fields) == 3 && (fields[1] == "palette" || fields[1] == "sequence") {
			files["internal/app/"+fields[0]] = true
		}
	}
	ids := make(map[string]bool, len(r.Commands))
	for _, d := range r.Commands {
		ids[d.ID] = true
	}
	for _, pkg := range packages {
		for _, file := range pkg.Files {
			rel := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
			consumer := files[rel] || featureName(rel) == "palette" || featureName(rel) == "sequence"
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				// Shared admission, handoff and activation read policy from a
				// registered command even outside palette and sequence packages.
				if !consumer && !slices.Contains([]string{"applyPanelOpen", "navigatorActivation", "executeUICommand", "applyAuxiliary", "applyWindowIntent", "publishWindowIntent", "loadMessageIntent", "OpenMessage", "navigatorCandidateIdentity", "lifecycleInvocation", "buildCommandAvailabilityProfiles"}, fn.Name.Name) {
					continue
				}
				if comparesCommand(pkg.Info, fn, ids) {
					r.Violations = append(r.Violations, fmt.Sprintf("command consumer branches on an installed ID: %s:%s", rel, fn.Name.Name))
				}
			}
		}
	}
	return nil
}

func comparesCommand(info *types.Info, fn *ast.FuncDecl, ids map[string]bool) bool {
	value := func(e ast.Expr) string {
		if v := info.Types[e].Value; v != nil && v.Kind() == constant.String {
			return constant.StringVal(v)
		}
		return ""
	}
	for node := range ast.Preorder(fn) {
		switch x := node.(type) {
		case *ast.BinaryExpr:
			if (x.Op == token.EQL || x.Op == token.NEQ) && (ids[value(x.X)] || ids[value(x.Y)]) {
				return true
			}
		case *ast.CaseClause:
			for _, v := range x.List {
				if ids[value(v)] {
					return true
				}
			}
		case *ast.CallExpr:
			if len(x.Args) != 2 {
				continue
			}
			// Resolve aliases of strings.HasPrefix through go/types.
			var name *ast.Ident
			switch called := x.Fun.(type) {
			case *ast.SelectorExpr:
				name = called.Sel
			case *ast.Ident:
				name = called
			}
			f, _ := info.Uses[name].(*types.Func)
			if f == nil || f.FullName() != "strings.HasPrefix" {
				continue
			}
			if prefix := value(x.Args[1]); prefix != "" {
				for id := range ids {
					if strings.HasPrefix(id, prefix) {
						return true
					}
				}
			}
		}
	}
	return false
}
