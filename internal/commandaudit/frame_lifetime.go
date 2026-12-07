package commandaudit

import (
	"go/ast"
	"strings"
)

// An already-mounted OutlineState contains a frame still read by native AX
// until the next draw. Only the explicitly detached detail copy may replace
// that state wholesale. In-place component resets are separately reviewed.
func checkFileTreeFrameLifetime(r *Report, rel string, fn *ast.FuncDecl) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, target := range a.Lhs {
			for {
				switch e := target.(type) {
				case *ast.ParenExpr:
					target = e.X
				case *ast.StarExpr:
					target = e.X
				case *ast.UnaryExpr:
					target = e.X
				default:
					goto unwrapped
				}
			}
		unwrapped:
			sel, ok := target.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "tree" {
				continue
			}
			owner, _ := sel.X.(*ast.Ident)
			if rel == "internal/app/detail_state.go" && fn.Name.Name == "rememberDetail" && owner != nil && owner.Name == "snapshot" {
				continue
			}
			r.Violations = append(r.Violations, "mounted file tree replaced wholesale: "+rel+":"+fn.Name.Name)
		}
		return true
	})
}
