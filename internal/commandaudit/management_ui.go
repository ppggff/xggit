package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// The shared chrome composes two already closed renderers. Business state and
// execution remain in App; the only public input is detached presentation data.
func managementUISource(r *Report, rel string, file *ast.File) {
	if strings.HasPrefix(rel, "internal/managementview/") && !strings.HasSuffix(rel, "_test.go") {
		for _, decl := range file.Decls {
			types, ok := decl.(*ast.GenDecl)
			if !ok || types.Tok != token.TYPE {
				r.Violations = append(r.Violations, "management row contains executable code or imports: "+rel)
				continue
			}
			for _, spec := range types.Specs {
				row := spec.(*ast.TypeSpec)
				fields, ok := row.Type.(*ast.StructType)
				if !ok || row.Assign.IsValid() || row.TypeParams != nil || !slices.Contains([]string{"RepositoryRow", "DraftRow", "GrantRow"}, row.Name.Name) {
					r.Violations = append(r.Violations, "management row must be a detached record: "+rel)
					continue
				}
				for _, f := range fields.Fields.List {
					if len(f.Names) == 0 || !slices.Contains([]string{"string", "bool"}, nodePublicationText(f.Type)) {
						r.Violations = append(r.Violations, "management row contains non-scalar value: "+rel)
					}
				}
			}
		}
		return
	}
	if !strings.HasPrefix(rel, "internal/managementui/") || strings.HasSuffix(rel, "_test.go") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "management "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = path
		if name == "." || name == "_" || !slices.Contains([]string{"strings", "strconv", "slices", "github.com/egoist/mygo/ui", "xggit/internal/settingsui", "xggit/internal/settingsview", "xggit/internal/connectionui", "xggit/internal/connectionview", "xggit/internal/viewui", "xggit/internal/managementview"}, path) {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		if global, ok := decl.(*ast.GenDecl); ok && global.Tok == token.VAR {
			issue("UI retains global authority")
		}
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.IsExported() &&
			(fn.Name.Name != "Render" || !closedRendererAPI(fn, aliases, [2][]string{{"*ui.Context", "Model", "*settingsui.Runtime", "*connectionui.Runtime"}, {"Report"}})) {
			issue("API permits hidden authority")
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt, *ast.InterfaceType, *ast.ChanType:
				issue("unowned work or authority")
			case *ast.Ident:
				if slices.Contains([]string{"any", "App", "session", "page", "Store", "Repo", "UICommandRequest"}, x.Name) {
					issue("UI retains business owner")
				}
			case *ast.Field:
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI stores callback")
				}
			case *ast.TypeSpec:
				if x.Assign.IsValid() {
					issue("UI aliases authority")
				}
				if fields, ok := x.Type.(*ast.StructType); ok {
					for _, field := range fields.Fields.List {
						if !slices.Contains([]string{"string", "[]string", "bool", "Labels", "[]managementview.RepositoryRow", "[]managementview.DraftRow", "[]managementview.GrantRow", "settingsview.Snapshot", "connectionview.Snapshot", "settingsui.Report", "connectionui.Report"}, settingsType(field.Type, aliases)) {
							issue("model or report exposes authority")
						}
					}
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" &&
					!slices.Contains([]string{"Context", "Modal", "Column", "Row", "Box", "Text", "Button", "PrimaryButton", "ButtonBase", "RoleButton", "Start", "End", "Stretch", "Center", "Checkbox", "Segmented", "Menu", "MenuButton", "Scroll", "Local", "TextInput"}, x.Sel.Name) {
					issue("unreviewed SDK entry")
				}
				if slices.Contains([]string{"Window", "Application", "Services", "Use", "Provide", "Exec", "Run", "ReadFile", "WriteFile"}, x.Sel.Name) {
					issue("UI executes outside semantic port")
				}
			}
			return true
		})
	}
}
