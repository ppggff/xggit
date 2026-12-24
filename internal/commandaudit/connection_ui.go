package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func connectionUISource(r *Report, rel string, file *ast.File) {
	view := strings.HasPrefix(rel, "internal/connectionui/")
	model := strings.HasPrefix(rel, "internal/connectionview/")
	host := rel == "internal/app/connection_host.go" || rel == "internal/app/catalog_host.go" || rel == "internal/app/repository_browser_host.go"
	if !view && !model && !host {
		return
	}
	aliases := map[string]string{}
	issue := func(reason string) { r.Violations = append(r.Violations, "connection "+reason+": "+rel) }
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
			allowed = []string{"strconv", "github.com/egoist/mygo/ui", "xggit/internal/connectionview", "xggit/internal/viewui"}
		}
		if !host && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if host {
			if fn == nil || !slices.Contains([]string{"welcome", "sshOpenView", "repositoryBrowserView"}, fn.Name.Name) {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit:
					issue("assembly captures business closure")
				case *ast.CallExpr:
					if !slices.Contains([]string{"connectionui.New", "a.connections.State.Open", "a.sshFrame", "a.welcomeFrame", "a.connectionComponent", "a.connectionComponent().SSH", "a.connectionComponent().Welcome", "a.consumeConnectionReport", "a.repositoryBrowserProjection", "a.repoBrowserUI.Browser", "a.consumeRepositoryBrowser", "err.Error"}, nodePublicationText(x.Fun)) {
						issue("assembly executes unbounded helper")
					}
				case *ast.AssignStmt:
					if x.Tok != token.DEFINE {
						for _, lhs := range x.Lhs {
							if !slices.Contains([]string{"a.repoBrowserUI", "a.error"}, nodePublicationText(lhs)) {
								issue("assembly writes business state")
							}
						}
					}
				}
				return true
			})
			continue
		}
		if global, ok := decl.(*ast.GenDecl); ok && global.Tok == token.VAR {
			issue("UI retains global authority")
		}
		if fn != nil && fn.Name.IsExported() {
			contracts := map[string][2][]string{"New": {{"Values", "[]Field", "[]Row", "[]Button", "[]Menu", "map[string]string", "[]Icon"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Fields": {{}, {"[]Field"}}, "Rows": {{}, {"[]Row"}}, "Buttons": {{}, {"[]Button"}}, "Menus": {{}, {"[]Menu"}}, "Text": {{"string"}, {"string"}}, "Icon": {{"string"}, {"Icon"}}}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "SSH": {{"*ui.Context", "connectionview.Snapshot"}, {"Report"}}, "Catalog": {{"*ui.Context", "connectionview.Snapshot"}, {"Report"}}, "Welcome": {{"*ui.Context", "connectionview.Snapshot"}, {"Report"}}, "CatalogReading": {{}, {"string", "connectionview.Reading", "bool"}}, "CatalogContent": {{"*ui.Context", "connectionview.Snapshot", "float32", "float32"}, {"Report"}}}
			}
			if view {
				contracts["Browser"] = [2][]string{{"*ui.Context", "connectionview.Snapshot"}, {"Report"}}
			}
			contract, known := contracts[fn.Name.Name]
			if !known || !closedRendererAPI(fn, aliases, contract) {
				issue("API permits hidden authority")
			}
		}
		// List.Key is an SDK component callback. Its only interface result is this
		// closed string identity; no interface/callback crosses the public UI API.
		listKeyAny := map[*ast.Ident]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if assign, ok := n.(*ast.AssignStmt); ok && view && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 && nodePublicationText(assign.Lhs[0]) == "r.list.Key" {
				lit, ok := assign.Rhs[0].(*ast.FuncLit)
				if !ok || nodePublicationText(lit.Body) != "{\n\treturn v.RowsToken + \":\" + rows[i].ID\n}" {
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
		linkCalls := map[*ast.SelectorExpr]bool{}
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
			case *ast.TypeSpec:
				if x.Assign.IsValid() {
					issue("UI aliases authority")
				}
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI aliases callback")
				}
				if model {
					if fields, ok := x.Type.(*ast.StructType); ok {
						for _, field := range fields.Fields.List {
							text := settingsType(field.Type, aliases)
							allowed := slices.Contains([]string{"string", "bool", "uint8", "uint64", "float32", "ActionKind", "FieldKind", "Reading", "Style", "Job", "stdwidgets.ListPosition", "ui.Color"}, text)
							if len(field.Names) == 1 {
								name := field.Names[0].Name
								allowed = allowed || x.Name.Name == "Icon" && name == "Image" && text == "*ui.SVG" || (x.Name.Name == "Field" || x.Name.Name == "Menu") && name == "Choices" && text == "[]Choice" || x.Name.Name == "Snapshot" && map[string]string{"values": "Values", "fields": "[]Field", "rows": "[]Row", "buttons": "[]Button", "menus": "[]Menu", "labels": "map[string]string", "icons": "[]Icon"}[name] == text
							}
							if !allowed {
								issue("projection leaks authority field")
							}
						}
					}
				}
			case *ast.Field:
				if _, ok := x.Type.(*ast.FuncType); ok && !(view && fn != nil && fn.Name.Name == "row" && len(x.Names) == 1 && x.Names[0].Name == "body") {
					issue("UI stores callback")
				}
			case *ast.StarExpr:
				text := settingsType(x.X, aliases)
				if !(view && slices.Contains([]string{"Runtime", "ui.Context", "ui.Menu"}, text) || model && text == "ui.SVG") {
					issue("UI exposes writable pointer")
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
					allowed := []string{"Color", "SVG", "ListPosition"}
					if view {
						allowed = []string{"Button", "ButtonBase", "Box", "Center", "Checkbox", "Column", "Context", "Element", "End", "Icon", "List", "ListState", "Menu", "MenuButton", "Modal", "PrimaryButton", "RoleButton", "Row", "Scroll", "ScrollState", "Stretch", "Tabs", "Text", "Start", "Span", "SpaceBetween", "RoleStatus"}
					}
					browserCursor := rel == "internal/connectionui/browser.go" && slices.Contains([]string{"KeyDown", "KeyUp"}, x.Sel.Name)
					if !slices.Contains(allowed, x.Sel.Name) && !linkCalls[x] && !browserCursor {
						issue("renderer uses unreviewed SDK entry")
					}
				}
				if view && slices.Contains([]string{"Window", "Application", "Services", "WriteClipboard", "OpenURL", "FileDialog", "Exec", "Run", "ReadFile", "WriteFile", "Use", "Provide"}, x.Sel.Name) {
					issue("UI executes outside semantic port")
				}
			case *ast.CallExpr:
				if view {
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
						if sel.Sel.Name == "Value" {
							issue("UI executes outside semantic port")
						}
						if pkg, ok := sel.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" && sel.Sel.Name == "Link" {
							linkCalls[sel] = true
							if len(x.Args) != 3 || nodePublicationText(x.Args[2]) != "\"\"" {
								issue("link widget bypasses the semantic port")
							}
						}
					}
				}
			}
			return true
		})
		if model && fn != nil {
			body := nodePublicationText(fn.Body)
			required := map[string][]string{
				"cloneFields": {"fields = slices.Clone(fields)", "fields[i].Choices = slices.Clone(fields[i].Choices)", "return fields"}, "cloneMenus": {"menus = slices.Clone(menus)", "menus[i].Choices = slices.Clone(menus[i].Choices)", "return menus"},
				"New":    {"fields: cloneFields(fields)", "rows: slices.Clone(rows)", "buttons: slices.Clone(buttons)", "menus: cloneMenus(menus)", "labels: maps.Clone(labels)", "icons: slices.Clone(icons)"},
				"Fields": {"return cloneFields(s.fields)"}, "Rows": {"return slices.Clone(s.rows)"}, "Buttons": {"return slices.Clone(s.buttons)"}, "Menus": {"return cloneMenus(s.menus)"},
			}
			for _, text := range required[fn.Name.Name] {
				if !strings.Contains(body, text) {
					issue("projection shares container")
				}
			}
		}
		if view && fn != nil {
			required := map[string][]string{"menu": {"c.Key(v.PanelToken+\":\"+v.DraftToken+\":\"+key)"}, "Welcome": {"c.Key(v.RowsToken+\":\"+row.ID)"}, "catalogList": {"v.RowsToken + \":\" + rows[i].ID"}, "SSH": {"c.Key(v.Scene)", "c.Key(v.DraftToken+\":probe\")", "c.Key(v.DraftToken+\":open\")"}, "catalog": {"c.Key(v.Scene)"}, "catalogEditor": {"v.PanelToken + \":\" + v.DraftToken + \":\" + button.Key"}}
			for _, text := range required[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), text) {
					issue("native control lacks fixed target identity")
				}
			}
		}
	}
}
