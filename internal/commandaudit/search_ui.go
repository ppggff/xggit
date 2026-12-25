package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func searchSource(r *Report, rel string, file *ast.File) {
	view := strings.HasPrefix(rel, "internal/searchview/")
	renderer := strings.HasPrefix(rel, "internal/searchui/")
	port := strings.HasPrefix(rel, "internal/searchcommand/")
	domain := strings.HasPrefix(rel, "internal/searchread/")
	issue := func(reason string) { r.Violations = append(r.Violations, "Search boundary "+reason+": "+rel) }
	if !view && !renderer && !port && !domain {
		return
	}
	imports := map[string]string{}
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		imports[path[strings.LastIndex(path, "/")+1:]] = path
		allowed := []string{}
		switch {
		case view:
			allowed = []string{"slices", "github.com/egoist/mygo/ui"}
		case renderer:
			allowed = []string{"fmt", "slices", "sort", "unicode/utf8", "github.com/egoist/mygo/ui", "xggit/internal/searchview", "xggit/internal/searchcommand", "xggit/internal/viewui"}
		case port:
			allowed = []string{"xggit/internal/searchview"}
		case domain:
			allowed = []string{"context", "fmt", "slices", "strings", "xggit/internal/gitread"}
		}
		if columnLayoutUse(rel, imp) {
			continue
		}
		if imp.Name != nil || !slices.Contains(allowed, path) {
			issue("imports writable owner or executor")
		}
	}
	contracts := map[string][2][]string{}
	if renderer {
		contracts = map[string][2][]string{
			"New": {{}, {"*Runtime"}}, "Render": {{"*ui.Context", "searchview.Snapshot", "searchcommand.Client"}, {"Report"}}, "Source": {{"string"}, {"Source"}}, "Read": {{}, {"Report", "bool"}}, "Reading": {{"string"}, {"Report", "bool"}}, "ReleaseScenes": {{"[]string"}, {}}, "Reject": {{"string"}, {}}, "Focus": {{"*ui.Context", "string", "string"}, {"bool"}}, "Focused": {{"*ui.Context", "string", "string"}, {"bool"}}, "FocusWithin": {{"*ui.Context", "string", "string"}, {"bool"}}}
	}
	if view {
		contracts = map[string][2][]string{
			"NewDocument": {{"DocumentValues", "[]Row"}, {"Document"}}, "WithValues": {{"DocumentValues"}, {"Document"}}, "Values": {{}, {"DocumentValues"}}, "Len": {{}, {"int"}}, "Row": {{"int"}, {"Row", "bool"}}, "New": {{"Values", "Style", "Document", "Reading", "[]int", "[]Row", "[]Record", "[]MenuItem", "[]Label", "[]Icon"}, {"Snapshot"}}, "Style": {{}, {"Style"}}, "Document": {{}, {"Document"}}, "Reading": {{}, {"Reading"}}, "Selected": {{}, {"[]int"}}, "Context": {{}, {"[]Row"}}, "Records": {{}, {"[]Record"}}, "Menu": {{}, {"[]MenuItem"}}, "Text": {{"string"}, {"string"}}, "Icon": {{"string"}, {"*ui.SVG"}}, "NewMenu": {{"string", "[]MenuItem", "string"}, {"MenuSnapshot"}}, "Scope": {{}, {"string"}}, "Error": {{}, {"string"}}, "Items": {{}, {"[]MenuItem"}}}
	}
	if port {
		contracts = map[string][2][]string{"Bind": {{"func(searchview.Selection) SelectionResult", "func() searchview.MenuSnapshot", "func(MenuChoice) Result"}, {"Client"}}, "Select": {{"searchview.Selection"}, {"SelectionResult"}}, "Menu": {{}, {"searchview.MenuSnapshot"}}, "Choose": {{"MenuChoice"}, {"Result"}}}
	}
	if domain {
		contracts = map[string][2][]string{"Read": {{"context.Context", "*gitread.Repo", "Query"}, {"Result", "error"}}, "Filter": {{"[]gitread.Match", "[]Target"}, {"[]gitread.Match"}}, "Index": {{"[]gitread.Match"}, {"map[string]map[int]gitread.Match"}}, "ContextLines": {{"[]byte", "gitread.Match"}, {"[]string", "error"}}, "Validate": {{"[]string", "gitread.Match"}, {"error"}}}
	}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("retains global authority")
		}
		if fn, ok := decl.(*ast.FuncDecl); ok {
			expected, found := contracts[fn.Name.Name]
			if view && fn.Name.Name == "Values" && fn.Recv != nil && nodePublicationText(fn.Recv.List[0].Type) == "Snapshot" {
				expected, found = [2][]string{{}, {"Values"}}, true
			}
			if fn.Name.IsExported() && (!found || !closedRendererAPI(fn, imports, expected)) {
				issue("API leaks writable authority")
			}
			if view {
				guards := map[string][]string{
					"NewDocument": {"cloneRows(rows)"}, "Row": {"slices.Clone(row.Ranges)"}, "cloneRows": {"slices.Clone(rows)", "slices.Clone(out[i].Ranges)"},
					"New":     {"cloneReading(reading)", "slices.Clone(selected)", "cloneRows(context)", "slices.Clone(records)", "cloneMenu(menu)", "slices.Clone(labels)", "slices.Clone(icons)"},
					"Reading": {"cloneReading(s.reading)"}, "Selected": {"slices.Clone(s.selected)"}, "Context": {"cloneRows(s.context)"}, "Records": {"slices.Clone(s.records)"}, "Menu": {"cloneMenu(s.menu)"}, "Items": {"cloneMenu(m.items)"}, "NewMenu": {"cloneMenu(items)"}, "cloneReading": {"slices.Clone(v.Order)", "slices.Clone(v.Widths)"}, "cloneMenu": {"slices.Clone(items)", "cloneMenu(out[i].Children)"}}
				for _, guard := range guards[fn.Name.Name] {
					if !strings.Contains(nodePublicationText(fn.Body), guard) {
						issue("shared projection container in " + fn.Name.Name)
					}
				}
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt, *ast.ChanType, *ast.InterfaceType:
				issue("hides authority")
			case *ast.Ident:
				if slices.Contains([]string{"App", "page", "session", "prefs", "Store", "Binding", "UICommandRequest"}, x.Name) {
					issue("retains writable owner")
				}
			case *ast.TypeSpec:
				if columnLayoutAlias(x, imports) {
					break
				}
				if x.Assign.IsValid() {
					issue("aliases authority")
				}
				st, ok := x.Type.(*ast.StructType)
				if !ok {
					issue("hides non-value type")
					break
				}
				for _, field := range st.Fields.List {
					typ := settingsType(field.Type, imports)
					for _, name := range field.Names {
						allowed := slices.Contains([]string{"string", "int", "uint64", "bool", "float32", "stdwidgets.ListPosition", "ui.Color"}, typ)
						if renderer {
							allowed = allowed || x.Name.Name == "Runtime" && name.Name == "panes" && typ == "map[string]*native" || x.Name.Name == "Source" && name.Name == "runtime" && typ == "*Runtime" || x.Name.Name == "native" && map[string]string{"frame": "searchview.Snapshot", "commands": "searchcommand.Client", "menuCommands": "searchcommand.Client", "opening": "searchview.MenuSnapshot", "list": "ui.ListState", "selected": "ui.Selection[int]", "contextScroll": "ui.ScrollState", "contextElement": "ui.Element", "composing": "map[string]bool", "report": "Report"}[name.Name] == typ || x.Name.Name == "Input" && name.Name == "Element" && typ == "ui.Element" || x.Name.Name == "Report" && map[string]string{"Inputs": "[]Input", "Actions": "[]Action", "Order": "[]string", "Widths": "[]searchview.ColumnWidth"}[name.Name] == typ
						}
						if view {
							allowed = allowed || map[string]map[string]string{
								"Row": {"Ranges": "[]TextRange"}, "Document": {"values": "DocumentValues", "rows": "[]Row"}, "Values": {"Delivery": "Delivery", "Query": "Field", "RecordFilter": "Field", "Search": "Control", "ClearQuery": "Control", "RegexpControl": "Control", "Records": "Control", "Previous": "Control", "Next": "Control", "OpenResults": "Control", "Retry": "Control", "ClearRecords": "Control"}, "Icon": {"SVG": "*ui.SVG"}, "Reading": {"Order": "[]string", "Widths": "[]ColumnWidth"}, "Record": {"Replay": "Control", "Star": "Control", "Delete": "Control"}, "MenuItem": {"Children": "[]MenuItem"}, "Selection": {"Ranges": "[]Range"}, "MenuSnapshot": {"items": "[]MenuItem"}, "Snapshot": {"values": "Values", "style": "Style", "document": "Document", "reading": "Reading", "selected": "[]int", "context": "[]Row", "records": "[]Record", "menu": "[]MenuItem", "labels": "[]Label", "icons": "[]Icon"}}[x.Name.Name][name.Name] == typ
							if slices.Contains([]string{"Document", "Snapshot", "MenuSnapshot"}, x.Name.Name) && name.IsExported() {
								allowed = false
							}
						}
						if port {
							allowed = allowed || x.Name.Name == "Client" && map[string]string{"selectIntent": "func(searchview.Selection) searchcommand.SelectionResult", "describeMenu": "func() searchview.MenuSnapshot", "chooseMenu": "func(searchcommand.MenuChoice) searchcommand.Result"}[name.Name] == typ
							// Local named callback results may remain unqualified in the syntax tree.
							if x.Name.Name == "Client" {
								allowed = allowed || map[string]string{"selectIntent": "func(searchview.Selection) SelectionResult", "describeMenu": "func() searchview.MenuSnapshot", "chooseMenu": "func(MenuChoice) Result"}[name.Name] == typ
							}
						}
						if domain {
							allowed = allowed || x.Name.Name == "Query" && name.Name == "Subset" && typ == "[]Target" || x.Name.Name == "Result" && map[string]string{"Hits": "[]gitread.Match", "Index": "map[string]map[int]gitread.Match"}[name.Name] == typ
						}
						if !allowed {
							issue("projection or report leaks authority")
						}
					}
				}
			case *ast.SelectorExpr:
				if renderer && slices.Contains([]string{"Bind", "Window", "Services", "Application", "Use", "Provide", "ReadFile", "WriteFile", "OpenURL", "WriteClipboard", "NewBuffer", "NewState", "NewDiffState"}, x.Sel.Name) {
					issue("executes or binds outside semantic port")
				}
				if domain && slices.Contains([]string{"Open", "Bind", "Exec", "Execute", "WriteFile", "NewState", "NewBuffer", "Window", "Services"}, x.Sel.Name) {
					issue("domain acquires unrelated authority")
				}
			}
			return true
		})
	}
}
