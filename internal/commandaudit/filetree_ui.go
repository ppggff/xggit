package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func fileTreeUISource(r *Report, rel string, file *ast.File) {
	if strings.HasPrefix(rel, "internal/filetreecommand/") {
		for _, imp := range file.Imports {
			if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
				continue
			}
			if imp.Name != nil || !slices.Contains([]string{"fmt", "xggit/internal/filetreeview"}, literal(imp.Path)) {
				r.Violations = append(r.Violations, "file tree action adapter imports authority: "+rel)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.TypeSwitchStmt, *ast.TypeAssertExpr:
				r.Violations = append(r.Violations, "file tree action adapter unwraps mounted port: "+rel)
			case *ast.GoStmt:
				r.Violations = append(r.Violations, "file tree action adapter starts unowned work: "+rel)
			}
			return true
		})
		return
	}
	view, model := strings.HasPrefix(rel, "internal/filetreeui/"), strings.HasPrefix(rel, "internal/filetreeview/")
	if !view && !model {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "file tree "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = path
		allowed := []string{"maps", "slices", "github.com/egoist/mygo/ui"}
		if view {
			allowed = []string{"fmt", "slices", "strings", "github.com/egoist/mygo/ui", "xggit/internal/filetreeview", "xggit/internal/filetreecommand", "xggit/internal/viewui"}
		}
		if columnLayoutUse(rel, imp) {
			continue
		}
		if imp.Name != nil || !slices.Contains(allowed, path) {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("UI retains global authority")
		}
		if fn != nil && fn.Name.IsExported() {
			contracts := map[string][2][]string{
				"New": {{"Values", "[]string", "[]Node", "Style", "[]Icon", "map[string]string"}, {"Snapshot"}}, "Reframe": {{"Values", "Style", "[]Icon", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Roots": {{}, {"[]string"}}, "Node": {{"string"}, {"Node", "bool"}}, "Children": {{"string"}, {"[]string"}}, "Keys": {{}, {"[]string"}}, "Style": {{}, {"Style"}}, "Icon": {{"string"}, {"Icon"}}, "Text": {{"string"}, {"string"}},
			}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Render": {{"*ui.Context", "filetreeview.Snapshot", "filetreecommand.Client"}, {"Report"}}, "ReleaseScenes": {{"[]string"}, {}}, "Reading": {{"string"}, {"Report", "bool"}}, "Focus": {{"*ui.Context", "string"}, {"bool"}}, "Focused": {{"*ui.Context", "string"}, {"bool"}}, "FocusWithin": {{"*ui.Context", "string"}, {"bool"}}, "Outcome": {{"string", "bool"}, {}}, "ColumnsOutcome": {{"string"}, {}}, "Source": {{"string"}, {"ReadingSource"}}, "Read": {{}, {"Report", "bool"}}}
			}
			contract, ok := contracts[fn.Name.Name]
			if !ok || !closedRendererAPI(fn, aliases, contract) {
				issue("API permits hidden authority")
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt:
				issue("UI starts unowned async work")
			case *ast.InterfaceType, *ast.ChanType:
				issue("UI hides authority carrier")
			case *ast.Ident:
				if slices.Contains([]string{"any", "error", "App", "session", "page", "prefs", "Store", "Repo", "Binding", "UICommandRequest"}, x.Name) {
					issue("UI retains business owner")
				}
			case *ast.Field:
				ast.Inspect(x.Type, func(n ast.Node) bool {
					if _, ok := n.(*ast.FuncType); ok {
						issue("UI stores callback")
					}
					return true
				})
			case *ast.TypeSpec:
				if columnLayoutAlias(x, aliases) {
					break
				}
				if x.Assign.IsValid() && !(view && x.Name.Name == "Action" && settingsType(x.Type, aliases) == "filetreecommand.Action") {
					issue("UI aliases authority")
				}
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI aliases callback")
				}
				if st, ok := x.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						typ := settingsType(field.Type, aliases)
						allowed := slices.Contains([]string{"string", "bool", "int", "uint8", "uint64", "float32", "ui.Color"}, typ)
						if model {
							allowed = allowed || slices.Contains([]string{"Control", "Field", "Stats", "Reading", "stdwidgets.ListPosition", "[]string", "[]MenuItem", "[]ColumnWidth"}, typ)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Icon" && name.Name == "Image" && typ == "*ui.SVG" || x.Name.Name == "Snapshot" && !name.IsExported() && map[string]string{"values": "Values", "roots": "[]string", "nodes": "map[string]Node", "style": "Style", "icons": "[]Icon", "labels": "map[string]string"}[name.Name] == typ
							}
						} else {
							allowed = allowed || slices.Contains([]string{"filetreeview.IntentKind", "filetreeview.Reading", "[]filetreeview.Expansion", "[]Action", "[]Input"}, typ)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Input" && name.Name == "Element" && typ == "ui.Element"
								if !name.IsExported() {
									native := map[string]map[string]string{"ReadingSource": {"runtime": "*Runtime"}, "Runtime": {"panes": "map[string]*pane"}, "pane": {"frame": "filetreeview.Snapshot", "values": "filetreeview.Values", "tree": "ui.OutlineState[string]", "columnResize": "stdwidgets.ColumnResize", "report": "Report", "opening": "[]filetreeview.MenuItem"}}
									allowed = allowed || native[x.Name.Name][name.Name] == typ
								}
							}
						}
						if !allowed {
							issue("projection or report leaks authority field")
						}
					}
				}
			case *ast.StarExpr:
				typ := settingsType(x.X, aliases)
				if !(model && typ == "ui.SVG" || view && slices.Contains([]string{"Runtime", "pane", "ui.Context", "ui.Menu"}, typ)) {
					issue("UI exposes writable pointer")
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "xggit/internal/filetreecommand" && x.Sel.Name != "Client" && x.Sel.Name != "Action" {
					issue("UI binds command authority")
				}
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
					allowed := []string{"Color", "SVG", "ListPosition"}
					if view {
						allowed = []string{"Context", "Menu", "Element", "OutlineState", "TableLayout", "Column", "Row", "Text", "RichText", "ButtonBase", "Icon", "MenuButton", "OutlineTable", "TableColumn", "Span", "Center", "End", "RoleButton", "InputEvent", "InputKeyDown", "InputPointerDown", "InputPointerUp", "KeyEnter", "KeyEscape", "KeyUp", "KeyDown"}
						if rel == "internal/filetreeui/view.go" && fn != nil && (fn.Name.Name == "outline" || fn.Name.Name == "filePrefix") {
							allowed = append(allowed, "OutlineRow")
						}
						if rel == "internal/filetreeui/view.go" && fn != nil && fn.Name.Name == "Render" {
							allowed = append(allowed, "RoleStatus")
						}
					}
					if !slices.Contains(allowed, x.Sel.Name) {
						issue("UI uses unreviewed SDK entry")
					}
				}
				if view && slices.Contains([]string{"Window", "Application", "Services", "OpenURL", "WriteClipboard", "Exec", "Run", "ReadFile", "WriteFile", "Use", "Provide", "AutoFocus"}, x.Sel.Name) {
					issue("UI executes outside semantic port")
				}
			}
			return true
		})
		if fn != nil && model {
			required := map[string][]string{"New": {"slices.Clone(roots)", "cloneNode(node)"}, "Reframe": {"cloneValues(values)", "slices.Clone(icons)", "maps.Clone(labels)"}, "Values": {"return cloneValues(s.values)"}, "Roots": {"return slices.Clone(s.roots)"}, "Node": {"cloneNode(node)"}, "Children": {"append([]string{}, node.Children...)"}, "cloneNode": {"slices.Clone(v.Children)"}, "cloneValues": {"slices.Clone(v.Expanded)", "cloneMenu(v.Arrange)", "cloneReading(v.Reading)"}, "cloneReading": {"slices.Clone(v.ColumnOrder)", "slices.Clone(v.ColumnWidths)"}}
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					issue("projection clone missing")
				}
			}
		}
	}
}
