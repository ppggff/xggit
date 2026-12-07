package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
)

// This component can retain actual native focus only. It cannot receive a
// business owner, closure, desired selection or an external mutable field.
func focusComponentSource(r *Report, rel string, file *ast.File) {
	if rel != "internal/viewui/focus.go" {
		return
	}
	issue := func() { r.Violations = append(r.Violations, "component focus carries authority: "+rel) }
	for _, imp := range file.Imports {
		if !slices.Contains([]string{"slices", "github.com/egoist/mygo/ui"}, literal(imp.Path)) || imp.Name != nil {
			issue()
		}
	}
	contracts := map[string][2][]string{"Begin": {{"*ui.Context", "string"}, {}}, "Bind": {{"*ui.Context", "ui.Element", "string", "bool"}, {"ui.Element"}}, "End": {{}, {}}}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue()
		}
		if fn, ok := decl.(*ast.FuncDecl); ok {
			contract, known := contracts[fn.Name.Name]
			if !known || !closedRendererAPI(fn, map[string]string{"ui": "github.com/egoist/mygo/ui"}, contract) || fn.Recv == nil || len(fn.Recv.List) != 1 || nodePublicationText(fn.Recv.List[0].Type) != "*FocusGroup" {
				issue()
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit, *ast.GoStmt, *ast.InterfaceType, *ast.ChanType:
				issue()
			case *ast.TypeSpec:
				if x.Name.Name != "FocusGroup" || x.Assign.IsValid() {
					issue()
				}
				fields, ok := x.Type.(*ast.StructType)
				if !ok {
					issue()
					break
				}
				count := 0
				for _, field := range fields.Fields.List {
					for _, name := range field.Names {
						count++
						if map[string]string{"scene": "string", "value": "string", "actual": "string", "seen": "[]string"}[name.Name] != nodePublicationText(field.Type) {
							issue()
						}
					}
				}
				if count != 4 {
					issue()
				}
			case *ast.CallExpr:
				if !slices.Contains([]string{"ui.FocusedValue", "append", "slices.Contains", "element.FocusBind", "element.Focus"}, nodePublicationText(x.Fun)) {
					issue()
				}
			}
			return true
		})
	}
}
