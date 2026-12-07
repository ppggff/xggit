package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func operationsUISource(r *Report, rel string, file *ast.File) {
	if slices.Contains([]string{"internal/app/operations_host.go", "internal/app/operations_projection.go", "internal/app/operation_commands.go", "internal/app/panel_open_commands.go", "internal/app/log_read_commands.go"}, rel) {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			required := map[string][]string{
				"diagnosticReadValid":     {"v.operationStore == nil", "a.actions != v.operationStore", "a.actionView.session != v.operationBefore.Session", "a.operationControlKey() != v.operationBefore.Key"},
				"consumeOperationsReport": {"a.actions != f.store", "view.session != f.panelSession", "a.operationProjectionToken() != expected", "a.current() != f.owner", "f.owner.commandEpoch != f.ownerEpoch", "a.undoState(f.owner).Token != inverse.Token", "a.ExecuteUICommand(", "reading.Position.Row < 0", "math.IsNaN", "math.IsInf"},
				"operationsReadingValue":  {"scene == a.operationsScene()", "reading.Version == v.Version"},
				"refreshOperationEntries": {"a.actionView.entriesStore != a.actions", "a.actionView.entriesStore = a.actions"},
				"resolveOperationControl": {"a.actions != store", "view.session != before.Session", "a.operationControlKey() != before.Key"},
				"panelOpenKey":            {"a.actions == v.operationStore"},
				"resolvePanelOpen":        {"a.recordedCommandForm(args.Operation)", "v.operationStore = a.actions", "args.Target != \"\" || len(args.Fields) != 0", "v.close = append(v.close, \"operations\")"},
			}
			for _, text := range required[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), text) {
					r.Violations = append(r.Violations, "operations original owner, reading or inspection guard missing: "+rel+":"+fn.Name.Name)
				}
			}
		}
	}
	view, model, host := strings.HasPrefix(rel, "internal/operationsui/"), strings.HasPrefix(rel, "internal/operationsview/"), rel == "internal/app/operations_host.go"
	if !view && !model && !host {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "operations "+reason+": "+rel) }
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
			allowed = []string{"time", "github.com/egoist/mygo/ui", "xggit/internal/operationsview", "xggit/internal/viewui"}
		}
		if !host && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if host {
			if fn == nil || fn.Name.Name != "operationsView" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit:
					issue("assembly captures business closure")
				case *ast.CallExpr:
					if !slices.Contains([]string{"operationsui.New", "a.operationsProjection", "a.bindDiagnosticServices", "a.operationsUI.Render", "frame.model.Values", "a.consumeOperationsReport", "err.Error"}, nodePublicationText(x.Fun)) {
						issue("assembly executes unbounded helper")
					}
				case *ast.AssignStmt:
					if x.Tok != token.DEFINE {
						for _, lhs := range x.Lhs {
							if !slices.Contains([]string{"a.operationsUI", "a.actionView.readingScene", "a.error"}, nodePublicationText(lhs)) {
								issue("assembly writes business state")
							}
						}
					}
				}
				return true
			})
			continue
		}
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("UI retains global authority")
		}
		if fn != nil && fn.Name.IsExported() {
			contracts := map[string][2][]string{"New": {{"Values", "[]Row", "[]Icon", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Rows": {{}, {"[]Row"}}, "Icon": {{"string"}, {"Icon"}}, "Text": {{"string"}, {"string"}}}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Render": {{"*ui.Context", "operationsview.Snapshot"}, {"Report"}}, "Reading": {{}, {"string", "operationsview.Reading", "bool"}}}
			}
			contract, ok := contracts[fn.Name.Name]
			if !ok || !closedRendererAPI(fn, aliases, contract) {
				issue("API permits hidden authority")
			}
		}
		listKeyAny := map[*ast.Ident]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if x, ok := n.(*ast.AssignStmt); ok && view && len(x.Lhs) == 1 && len(x.Rhs) == 1 && nodePublicationText(x.Lhs[0]) == "r.list.Key" {
				lit, ok := x.Rhs[0].(*ast.FuncLit)
				if !ok || nodePublicationText(lit.Body) != "{\n\treturn v.Scene + \":\" + rows[i].ID\n}" {
					issue("list identity callback carries authority")
				} else {
					ast.Inspect(lit.Type.Results, func(n ast.Node) bool {
						if id, ok := n.(*ast.Ident); ok && id.Name == "any" {
							listKeyAny[id] = true
						}
						return true
					})
				}
			}
			return true
		})
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.InterfaceType, *ast.ChanType:
				issue("UI hides authority carrier")
			case *ast.GoStmt:
				issue("UI starts unowned async work")
			case *ast.Ident:
				if x.Name == "any" && !listKeyAny[x] || slices.Contains([]string{"error", "App", "session", "page", "prefs", "Store", "Repo", "Binding", "UICommandRequest"}, x.Name) {
					issue("UI retains business owner")
				}
			case *ast.StarExpr:
				if !(view && slices.Contains([]string{"Runtime", "ui.Context", "ui.Menu"}, settingsType(x.X, aliases)) || model && settingsType(x.X, aliases) == "ui.SVG") {
					issue("UI exposes writable pointer")
				}
			case *ast.Field:
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI stores callback")
				}
			case *ast.TypeSpec:
				if x.Assign.IsValid() {
					issue("UI aliases authority")
				}
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI aliases callback")
				}
				if fields, ok := x.Type.(*ast.StructType); ok {
					for _, field := range fields.Fields.List {
						text := settingsType(field.Type, aliases)
						allowed := slices.Contains([]string{"string", "bool", "uint8", "uint64", "float32", "ui.Color"}, text)
						if model {
							allowed = allowed || slices.Contains([]string{"Reading", "Inverse", "stdwidgets.ListPosition"}, text)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Row" && name.Name == "Tasks" && text == "[]Task" || x.Name.Name == "Icon" && name.Name == "Image" && text == "*ui.SVG" || x.Name.Name == "Snapshot" && !name.IsExported() && map[string]string{"values": "Values", "rows": "[]Row", "icons": "[]Icon", "labels": "map[string]string"}[name.Name] == text
							}
						} else {
							allowed = allowed || slices.Contains([]string{"operationsview.ActionKind", "operationsview.Reading", "[]Action", "[]Input"}, text)
							if len(field.Names) == 1 {
								name := field.Names[0]
								allowed = allowed || x.Name.Name == "Input" && name.Name == "Element" && text == "ui.Element" || x.Name.Name == "Runtime" && !name.IsExported() && map[string]string{"frame": "operationsview.Snapshot", "report": "Report", "list": "ui.ListState", "focus": "viewui.FocusGroup"}[name.Name] == text
							}
						}
						if !allowed {
							issue("projection or report leaks authority field")
						}
					}
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
					allowed := []string{"Color", "SVG", "ListPosition"}
					if view {
						allowed = []string{"Button", "ButtonBase", "Center", "Checkbox", "Column", "Context", "Element", "End", "Icon", "List", "ListState", "Menu", "MenuButton", "Modal", "RoleButton", "Row", "Spacer", "Text"}
					}
					if !slices.Contains(allowed, x.Sel.Name) {
						issue("renderer uses unreviewed SDK entry")
					}
				}
				if view && slices.Contains([]string{"Window", "Application", "Services", "WriteClipboard", "OpenURL", "FileDialog", "Exec", "Run", "ReadFile", "WriteFile", "Use", "Provide"}, x.Sel.Name) {
					issue("UI executes outside semantic port")
				}
			}
			return true
		})
		if fn != nil {
			required := map[string][]string{}
			if model {
				required = map[string][]string{"New": {"rows: cloneRows(rows)", "icons: slices.Clone(icons)", "labels: maps.Clone(labels)"}, "cloneRows": {"rows = slices.Clone(rows)", "rows[i].Tasks = slices.Clone(rows[i].Tasks)"}, "Rows": {"return cloneRows(s.rows)"}}
			} else {
				required = map[string][]string{"iconButton": {"c.Key(v.Token+\":\"+name+\":\"+label)"}, "resultMenu": {"c.Key(v.Token+\":result\")"}, "details": {"key := v.Token + \":\" + row.ID", "c.Key(key+\":inspect\")"}, "listView": {"c.Key(v.Token+\":\"+row.ID+\":expand\")"}, "Render": {"c.Key(v.Scene)", "c.Key(item.Value.Identity+\":\"+item.Value.Token)", "r.focus.Begin(c, v.Scene)", "defer r.focus.End()"}}
			}
			body := nodePublicationText(fn.Body)
			for _, text := range required[fn.Name.Name] {
				if !strings.Contains(body, text) {
					issue("projection clone or fixed native identity missing")
				}
			}
		}
	}
}
