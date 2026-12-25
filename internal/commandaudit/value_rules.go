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
	return strings.HasPrefix(rel, "internal/preferences/") || strings.HasPrefix(rel, "internal/bookmark/") || strings.HasPrefix(rel, "internal/sourceaccess/") || rel == "internal/avatar/settings.go"
}

// valueRulesSource keeps them to values: they cannot reach files, programs,
// the application or what is drawn.
func valueRulesSource(r *Report, rel string, file *ast.File) {
	if !valueRules(rel) {
		return
	}
	if strings.HasPrefix(rel, "internal/sourceaccess/") {
		sourceAccess(r, rel, file)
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

// sourceAccess may say what would run Git for a source, but not run it.
func sourceAccess(r *Report, rel string, file *ast.File) {
	allowed := map[string][]string{"crypto/sha256": {"Sum256"}, "encoding/json": {"Marshal"}, "fmt": {"Errorf", "Sprintf"}, "xggit/internal/gitread": {"SSHConfig", "Executor"}, "xggit/internal/repocatalog": nil}
	names := map[string][]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		uses, ok := allowed[path]
		if imp.Name != nil || !ok {
			r.Violations = append(r.Violations, "value rules import authority: "+rel+":"+path)
		}
		if uses != nil {
			names[path[strings.LastIndex(path, "/")+1:]] = uses
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if uses, ok := names[nodePublicationText(sel.X)]; ok && !slices.Contains(uses, sel.Sel.Name) {
				r.Violations = append(r.Violations, "source access reaches past its values: "+rel+":"+sel.Sel.Name)
			}
		}
		return true
	})
}
