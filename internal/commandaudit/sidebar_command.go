package commandaudit

import (
	"go/ast"
	"go/token"
)

func navigationSidebarFactory(r *Report, rel string, file *ast.File) {
	for _, imp := range file.Imports {
		if literal(imp.Path) != "xggit/internal/navigationcommand" {
			continue
		}
		alias := "navigationcommand"
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		for _, decl := range file.Decls {
			fn, _ := decl.(*ast.FuncDecl)
			ast.Inspect(decl, func(n ast.Node) bool {
				s, ok := n.(*ast.SelectorExpr)
				if ok && nodePublicationText(s.X) == alias && s.Sel.Name == "BindSidebar" &&
					(rel != "internal/app/sidebar_command_port.go" || fn == nil || fn.Name.Name != "bindSidebarCommands") {
					r.Violations = append(r.Violations, "navigation command factory escapes Core assembly: "+rel)
				}
				return true
			})
		}
	}
}

func sidebarCommandSource(r *Report, rel string, file *ast.File) {
	issue := func(reason string) { r.Violations = append(r.Violations, "navigation "+reason+": "+rel) }
	for _, imp := range file.Imports {
		if literal(imp.Path) != "xggit/internal/navigationview" || imp.Name != nil {
			issue("command port imports authority")
		}
	}
	fields := map[string]map[string]string{
		"Target":      {"Area": "string", "Row": "string", "Index": "int"},
		"Description": {"Scope": "string", "Items": "[]navigationview.MenuItem"},
		"Sidebar":     {"describe": "func(Target) Description", "quick": "func(Target) []navigationview.QuickAction"},
	}
	contracts := map[string][2][]string{
		"BindSidebar":  {{"func(Target) Description", "func(Target) []navigationview.QuickAction"}, {"Sidebar"}},
		"Menu":         {{"Target"}, {"Description"}},
		"QuickActions": {{"Target"}, {"[]navigationview.QuickAction"}},
	}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("command port retains global authority")
		}
		if fn, ok := decl.(*ast.FuncDecl); ok {
			if contract, found := contracts[fn.Name.Name]; !found || !closedRendererAPI(fn, nil, contract) {
				issue("command port exposes generic execution")
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeSpec:
				st, ok := x.Type.(*ast.StructType)
				if !ok || x.Assign.IsValid() || fields[x.Name.Name] == nil {
					issue("command port hides authority")
					return true
				}
				for _, field := range st.Fields.List {
					if len(field.Names) == 0 {
						issue("command port hides authority")
					}
					for _, name := range field.Names {
						if fields[x.Name.Name][name.Name] != nodePublicationText(field.Type) {
							issue("command port retains extra capability")
						}
					}
				}
			case *ast.GoStmt, *ast.InterfaceType, *ast.ChanType:
				issue("command port hides authority")
			}
			return true
		})
	}
}
