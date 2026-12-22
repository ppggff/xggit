package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

// updateCheckSource keeps the check schedule free of execution authority. The
// package boundary hides its state; this only limits what it may reach.
func updateCheckSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/updatecheck/") {
		return
	}
	issue := func(reason string) {
		r.Violations = append(r.Violations, "update check schedule "+reason+": "+rel)
	}
	allowed := []string{"crypto/sha256", "encoding/json", "fmt", "os", "path/filepath", "slices", "time",
		"xggit/internal/buildinfo", "xggit/internal/durablefile", "xggit/internal/selfupdate"}
	for _, imp := range file.Imports {
		if imp.Name != nil || !slices.Contains(allowed, literal(imp.Path)) {
			issue("imports authority")
		}
	}
	permitted := map[string][]string{
		"selfupdate":  {"ValidVersion"},
		"durablefile": {"Write"},
		"os":          {"ReadFile", "Lstat", "IsNotExist", "SameFile", "FileInfo"},
	}
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); ok {
			if names, limited := permitted[pkg.Name]; limited && !slices.Contains(names, sel.Sel.Name) {
				issue("uses " + pkg.Name + "." + sel.Sel.Name)
			}
		}
		return true
	})
}
