package commandaudit

import (
	"go/ast"
	"strings"
)

// Context.Key replaces the next native identity; chaining it does not nest
// scopes. Keep scene/document identities in one comparable value instead.
func nativeKeySource(r *Report, rel string, file *ast.File) {
	parts := strings.Split(rel, "/")
	if len(parts) < 3 || parts[0] != "internal" || !strings.HasSuffix(parts[1], "ui") {
		return
	}
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		outer, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || outer.Sel.Name != "Key" {
			return true
		}
		prior, ok := outer.X.(*ast.CallExpr)
		if !ok {
			return true
		}
		inner, ok := prior.Fun.(*ast.SelectorExpr)
		if ok && inner.Sel.Name == "Key" {
			r.Violations = append(r.Violations, "native key overwrites an earlier scope: "+rel)
		}
		return true
	})
}
