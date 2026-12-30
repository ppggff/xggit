package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// The whole settings renderer has a closed value API. Private layout closures
// stay inside this package; no host callback or business owner can enter it.
func settingsUISource(r *Report, rel string, file *ast.File) {
	view := strings.HasPrefix(rel, "internal/settingsui/")
	model := strings.HasPrefix(rel, "internal/settingsview/")
	host := rel == "internal/app/settings_host.go"
	if !view && !model && !host {
		return
	}
	aliases := map[string]string{}
	issue := func(reason string) { r.Violations = append(r.Violations, "settings "+reason+": "+rel) }
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = path
		allowed := []string{"maps", "slices", "strings", "github.com/egoist/mygo/ui", "xggit/internal/viewstate"}
		if view {
			allowed = []string{"strconv", "strings", "time", "github.com/egoist/mygo/ui", "xggit/internal/settingsview", "xggit/internal/viewstate", "xggit/internal/viewui"}
		}
		if !host && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if host {
			if fn != nil {
				switch fn.Name.Name {
				case "ensureSettingsUI":
					if strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") != "{ if a.settingsUI == nil { a.settingsUI = settingsui.New() } }" {
						issue("mount executes outside initialization")
					}
				case "keepSettingsScene":
					if strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") != "{ a.settingsReadingScene = scene }" {
						issue("scene update changes more than its identity")
					}
				}
			}
			if fn == nil || fn.Name.Name != "settingsView" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit:
					issue("assembly captures business closure")
				case *ast.CallExpr:
					if !slices.Contains([]string{"a.ensureSettingsUI", "a.keepSettingsScene", "a.settings.State.Open", "a.settingsFrame", "a.settingsUI.Render", "frame.model.Values", "a.consumeSettingsReport", "a.reportError", "err.Error"}, nodePublicationText(x.Fun)) {
						issue("assembly executes unbounded helper")
					}
				case *ast.AssignStmt:
					if x.Tok != token.DEFINE {
						issue("assembly writes business state")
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
			contracts := map[string][2][]string{"Categories": {{}, {"[]Choice"}}, "NormalizeCategory": {{"string"}, {"string"}}, "New": {{"Values", "[]Field", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Fields": {{}, {"[]Field"}}, "Text": {{"string"}, {"string"}}}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Render": {{"*ui.Context", "settingsview.Snapshot"}, {"Report"}}, "Reading": {{}, {"string", "settingsview.Reading", "bool"}}, "Content": {{"*ui.Context", "settingsview.Snapshot", "float32"}, {"Report"}},
					"UsesReport": {{}, {"bool"}}, "Gesture": {{"settingsview.Values"}, {"string"}},
				}
			}
			contract, known := contracts[fn.Name.Name]
			if !known || !closedRendererAPI(fn, aliases, contract) {
				issue("API permits hidden authority")
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.InterfaceType, *ast.ChanType:
				issue("UI hides authority carrier")
			case *ast.CallExpr:
				if view {
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Value" {
						issue("UI executes outside semantic port")
					}
				}
			case *ast.GoStmt:
				issue("UI starts unowned async work")
			case *ast.Ident:
				if slices.Contains([]string{"any", "error", "App", "session", "page", "prefs", "Store", "Repo", "Binding", "UICommandRequest"}, x.Name) {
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
							allowed := slices.Contains([]string{"string", "bool", "uint64", "float32", "float64", "Kind", "Reading", "Git", "Style", "ui.Color", "viewstate.NumberInput"}, text)
							if len(field.Names) == 1 {
								name := field.Names[0].Name
								allowed = allowed || x.Name.Name == "Values" && name == "CLIReportVersion" && text == "ReportVersion"
								allowed = allowed || x.Name.Name == "Field" && name == "Options" && text == "[]Choice" || x.Name.Name == "Snapshot" && (name == "values" && text == "Values" || name == "fields" && text == "[]Field" || name == "labels" && text == "map[string]string")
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
				if !(view && slices.Contains([]string{"Runtime", "ui.Context", "ui.Menu"}, text)) {
					issue("UI exposes writable pointer")
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
					allowed := []string{"Color"}
					if view {
						allowed = []string{"Button", "ButtonBase", "Start", "Center", "Checkbox", "Column", "Context", "Element", "End", "Menu", "MenuButton", "Modal", "PrimaryButton", "RoleButton", "Row", "Scroll", "ScrollState", "Segmented", "Stretch", "Tabs", "Span", "Text"}
					}
					if rel == "internal/settingsui/search.go" && fn != nil && fn.Name.Name == "searchBar" {
						allowed = append(allowed, "KeyDown", "KeyUp", "KeyEnter", "KeyEscape", "InputEvent", "InputKeyDown")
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
		if model && fn != nil {
			body := nodePublicationText(fn.Body)
			switch fn.Name.Name {
			case "cloneField":
				if body != "{\n\tfield.Options = slices.Clone(field.Options)\n\treturn field\n}" {
					issue("projection shares nested options")
				}
			case "New":
				for _, required := range []string{"fields = slices.Clone(fields)", "fields[i] = cloneField(fields[i])", "labels: maps.Clone(labels)"} {
					if !strings.Contains(body, required) {
						issue("projection shares constructor container")
					}
				}
			case "Fields":
				for _, required := range []string{"fields := slices.Clone(s.fields)", "fields[i] = cloneField(fields[i])", "return fields"} {
					if !strings.Contains(body, required) {
						issue("projection returns shared container")
					}
				}
			}
		}
		if view && fn != nil {
			required := map[string][]string{"searchBar": {"r.pendingSearchToken = v.FormToken", "r.pendingSearchToken == v.FormToken", "edit.Element.Composing()"}, "menu": {"c.Key(values.FormToken+\":\"+field.Name+\":menu\")"}, "render": {"c.Key(v.Scene)", `c.Key(v.FormToken+":settings-tabs")`, "c.Key(v.FormToken+\":apply\")"}, "git": {"c.Key(v.FormToken+\":probe\")"}}
			for _, text := range required[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), text) {
					issue("native control lacks fixed form identity")
				}
			}
		}
	}
}
func settingsType(expr ast.Expr, aliases map[string]string) string {
	text := nodePublicationText(expr)
	for alias, path := range aliases {
		text = strings.ReplaceAll(text, alias+".", path[strings.LastIndex(path, "/")+1:]+".")
	}
	return text
}
