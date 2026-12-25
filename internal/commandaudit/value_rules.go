package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

// valueRules reports the packages and files that hold saved values and the
// rules for them, which features and the application share. Each function in
// them is reviewed, as it was while the application had it.
func valueRules(rel string) bool {
	return strings.HasPrefix(rel, "internal/preferences/") || strings.HasPrefix(rel, "internal/bookmark/") || rel == "internal/avatar/settings.go"
}

// valueRulesSource keeps them to values: they cannot reach files, programs,
// the application or what is drawn.
func valueRulesSource(r *Report, rel string, file *ast.File) {
	if !valueRules(rel) {
		return
	}
	allowed := []string{"maps", "path/filepath", "slices", "strings"}
	for _, name := range []string{"avatar", "diagnostic", "diffreading", "historyview", "titlebar", "typeface", "updatecheck"} {
		allowed = append(allowed, "xggit/internal/"+name)
	}
	for _, imp := range file.Imports {
		if imp.Name != nil || !slices.Contains(allowed, literal(imp.Path)) {
			r.Violations = append(r.Violations, "value rules import authority: "+rel+":"+literal(imp.Path))
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && nodePublicationText(sel.X) == "filepath" && sel.Sel.Name != "IsAbs" {
			r.Violations = append(r.Violations, "value rules read the disk: "+rel+":"+sel.Sel.Name)
		}
		return true
	})
}
