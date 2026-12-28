package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func blameUISource(r *Report, rel string, file *ast.File) {
	view := strings.HasPrefix(rel, "internal/blameview/")
	if !view && !strings.HasPrefix(rel, "internal/blameui/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "Blame UI "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		aliases[path[strings.LastIndex(path, "/")+1:]] = path
		allowed := []string{"slices", "github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor"}
		if !view {
			allowed = append(allowed, "fmt", "strings", "xggit/internal/blameview")
		}
		if rel == "internal/blameui/runtime.go" {
			allowed = append(allowed, "xggit/internal/viewui")
		}
		if columnLayoutUse(rel, imp) {
			continue
		}
		if imp.Name != nil || !slices.Contains(allowed, path) {
			issue("imports business or execution authority")
		}
	}
	contracts := map[string][2][]string{
		"New":           {{}, {"*Runtime"}},
		"Render":        {{"*ui.Context", "blameview.Snapshot"}, {"Report"}},
		"Source":        {{"string"}, {"Source"}},
		"Read":          {{}, {"Report", "bool"}},
		"Reading":       {{"string"}, {"Report", "bool"}},
		"Focus":         {{"*ui.Context", "string"}, {"bool"}},
		"Focused":       {{"*ui.Context", "string"}, {"bool"}},
		"FocusWithin":   {{"*ui.Context", "string"}, {"bool"}},
		"Reject":        {{"string"}, {}},
		"ReleaseScenes": {{"[]string"}, {}},
	}
	if view {
		contracts = map[string][2][]string{
			"NewDocument": {{"DocumentValues", "[]Row"}, {"Document"}},
			"WithValues":  {{"DocumentValues"}, {"Document"}},
			"Resolve":     {{"Choice"}, {"Person", "bool"}},
			"Values":      {{}, {"DocumentValues"}}, "Len": {{}, {"int"}}, "Row": {{"int"}, {"Row", "bool"}},
			"New":     {{"Values", "Options", "Document", "Reading", "[]Label", "[]MenuItem"}, {"Snapshot"}},
			"Options": {{}, {"Options"}}, "Document": {{}, {"Document"}}, "Reading": {{}, {"Reading"}},
			"Text": {{"string"}, {"string"}}, "Menu": {{"int", "string"}, {"[]MenuItem"}},
		}
	}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("retains global authority")
		}
		if fn, ok := decl.(*ast.FuncDecl); ok {
			if view && fn.Recv != nil && nodePublicationText(fn.Recv.List[0].Type) == "Snapshot" && fn.Name.Name == "Values" {
				contracts["Values"] = [2][]string{{}, {"Values"}}
			}
			if fn.Name.IsExported() {
				contract, ok := contracts[fn.Name.Name]
				if !ok || !closedRendererAPI(fn, aliases, contract) {
					issue("API leaks writable authority")
				}
			}
			if view {
				required := map[string][]string{
					"NewDocument":  {"slices.Clone(rows)", "slices.Clone(rows[i].Tokens)"},
					"Row":          {"slices.Clone(row.Tokens)"},
					"New":          {"cloneReading(reading)", "slices.Clone(labels)", "cloneMenu(menu)"},
					"Reading":      {"cloneReading(s.reading)"},
					"Menu":         {"cloneMenu(s.menu)", "s.document.person(row, role)"},
					"Resolve":      {"s.Menu(key.Row, key.Role)", "item.Key == key && !item.Disabled && !item.Separator", "s.document.person(key.Row, key.Role)"},
					"cloneReading": {"slices.Clone(reading.Order)", "slices.Clone(reading.Widths)"},
					"cloneMenu":    {"slices.Clone(items)", "cloneMenu(items[i].Children)"},
				}
				for _, guard := range required[fn.Name.Name] {
					if !strings.Contains(nodePublicationText(fn.Body), guard) {
						issue("detached container guard missing " + fn.Name.Name)
					}
				}
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt, *ast.ChanType, *ast.InterfaceType:
				issue("hides authority")
			case *ast.Ident:
				if slices.Contains([]string{"App", "page", "session", "prefs", "Repo", "Store", "Binding", "UICommandRequest"}, x.Name) {
					issue("retains writable owner")
				}
			case *ast.TypeSpec:
				if columnLayoutAlias(x, aliases) {
					break
				}
				if x.Assign.IsValid() {
					issue("aliases authority")
				}
				st, ok := x.Type.(*ast.StructType)
				if !ok {
					issue("hides authority")
					break
				}
				for _, field := range st.Fields.List {
					typ := settingsType(field.Type, aliases)
					for _, name := range field.Names {
						allowed := slices.Contains([]string{"string", "int", "uint64", "bool", "float32", "stdwidgets.ListPosition"}, typ)
						if view {
							allowed = allowed || map[string]map[string]string{
								"Row":      {"Tokens": "[]editor.Token"},
								"Document": {"values": "DocumentValues", "rows": "[]Row"},
								"Values":   {"Delivery": "Delivery"},
								"Options":  {"Theme": "editor.Theme", "UpIcon": "*ui.SVG", "DownIcon": "*ui.SVG"},
								"Reading":  {"Order": "[]string", "Widths": "[]ColumnWidth"},
								"MenuItem": {"Children": "[]MenuItem", "Key": "Choice"},
								"Snapshot": {"values": "Values", "options": "Options", "document": "Document", "reading": "Reading", "labels": "[]Label", "menu": "[]MenuItem"},
							}[x.Name.Name][name.Name] == typ
							if slices.Contains([]string{"Document", "Snapshot"}, x.Name.Name) && name.IsExported() {
								allowed = false
							}
						} else {
							allowed = allowed || x.Name.Name == "Action" && name.Name == "Key" && typ == "blameview.Choice" || x.Name.Name == "Report" && map[string]string{"Order": "[]string", "Widths": "[]blameview.ColumnWidth", "Actions": "[]Action"}[name.Name] == typ
							if !name.IsExported() {
								allowed = allowed || x.Name.Name == "Runtime" && name.Name == "panes" && typ == "map[string]*native" || x.Name.Name == "native" && map[string]string{"frame": "blameview.Snapshot", "opening": "blameview.Snapshot", "openingItems": "[]blameview.MenuItem", "list": "ui.ListState", "anchor": "stdwidgets.ListAnchor", "actions": "[]Action"}[name.Name] == typ || x.Name.Name == "Source" && name.Name == "runtime" && typ == "*Runtime"
							}
						}
						if !allowed {
							issue("projection or report leaks authority")
						}
					}
				}
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && aliases[id.Name] == "xggit/internal/viewui" && x.Sel.Name != "CommitLinkColor" {
					fn, _ := decl.(*ast.FuncDecl)
					if fn == nil || fn.Name.Name != "toolbar" || x.Sel.Name != "ToolbarRow" {
						issue("uses an unreviewed shared rendering capability")
					}
				}
				if slices.Contains([]string{"Window", "Services", "Application", "Use", "Provide", "ReadFile", "WriteFile", "OpenURL", "WriteClipboard"}, x.Sel.Name) {
					issue("executes outside semantic port")
				}
				if id, ok := x.X.(*ast.Ident); ok && aliases[id.Name] == "github.com/egoist/mygo/ui/editor" && !slices.Contains([]string{"Token", "Theme"}, x.Sel.Name) {
					issue("acquires native editor business authority")
				}
			}
			return true
		})
	}
}
