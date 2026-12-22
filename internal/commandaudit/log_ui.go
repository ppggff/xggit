package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// Native editor pointers are private component instances, created from cloned
// text/reading. They cannot enter the closed public rendering API or projection.
func logUISource(r *Report, rel string, file *ast.File) {
	view, model := strings.HasPrefix(rel, "internal/logui/"), strings.HasPrefix(rel, "internal/logview/")
	host, reading := rel == "internal/app/log_host.go", rel == "internal/app/log_component_reading.go"
	if !view && !model && !host && !reading {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "log "+reason+": "+rel) }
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
		allowed := []string{"maps", "slices", "github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor"}
		if view {
			allowed = []string{"fmt", "unicode/utf8", "github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor", "xggit/internal/logview", "xggit/internal/viewui"}
		}
		if (view || model) && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if host || reading {
			if fn == nil {
				continue
			}
			if host && slices.Contains([]string{"diagnosticsView", "diagnosticDetailView"}, fn.Name.Name) {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.FuncLit:
						issue("assembly captures business closure")
					case *ast.CallExpr:
						if !slices.Contains([]string{"logui.New", "a.bindDiagnosticServices", "a.logProjection", "a.logUI.Console", "a.logUI.Detail", "frame.model.Values", "a.consumeLogReport", "a.diagnosticDetailView", "a.diagnosticNativeBody", "frame.model.Detail", "a.registerNativeKeyboard", "err.Error"}, nodePublicationText(x.Fun)) {
							issue("assembly executes unbounded helper")
						}
					case *ast.AssignStmt:
						if x.Tok != token.DEFINE {
							for _, lhs := range x.Lhs {
								if !slices.Contains([]string{"a.logUI", "a.diagnostic.readingScene", "a.error"}, nodePublicationText(lhs)) {
									issue("assembly writes business state")
								}
							}
						}
					}
					return true
				})
			}
			if reading && fn.Name.Name == "mergeDiagnosticComponentReading" {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if x, ok := n.(*ast.AssignStmt); ok {
						for _, lhs := range x.Lhs {
							if !slices.Contains([]string{"business.Selections", "business.X", "business.Y", "business.AnchorLine", "business.AnchorOffset"}, nodePublicationText(lhs)) {
								issue("component reading writes semantic state")
							}
						}
					}
					if x, ok := n.(*ast.CallExpr); ok && nodePublicationText(x.Fun) != "slices.Clone" {
						issue("component reading calls business helper")
					}
					return true
				})
				if !strings.Contains(nodePublicationText(fn.Body), "return business") || !strings.Contains(nodePublicationText(fn.Body), "slices.Clone(component.Selections)") {
					issue("component reading returns semantic payload")
				}
			}
			if reading && fn.Name.Name == "installDiagnosticComponentReading" {
				body := nodePublicationText(fn.Body)
				for _, guard := range []string{"reading.Identity != d.nativeReaderKey", "reading.Version != d.readerVersion", "d.nativeReaderSection != diagnosticSectionKey(d.detailSection)", "d.nativeReaderRecord != diagnosticKey(d.detail)", "selection.Anchor > ed.Len()", "math.IsNaN", "a.installDiagnosticReading(diagnosticSectionKey(d.detailSection), mergeDiagnosticComponentReading(d.detailReading[diagnosticSectionKey(d.detailSection)], value))"} {
					if !strings.Contains(body, guard) {
						issue("component installer loses identity or range guard")
					}
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.AssignStmt:
						for _, lhs := range x.Lhs {
							if _, ok := lhs.(*ast.Ident); !ok {
								issue("component installer writes business state")
							}
						}
					case *ast.CallExpr:
						if !slices.Contains([]string{"fmt.Errorf", "float64", "math.IsNaN", "math.IsInf", "diagnosticKey", "diagnosticSectionKey", "ed.Len", "a.installDiagnosticReading", "mergeDiagnosticComponentReading"}, nodePublicationText(x.Fun)) {
							issue("component installer calls business helper")
						}
					}
					return true
				})
			}
			continue
		}
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("UI retains global authority")
		}
		if fn != nil && fn.Name.IsExported() {
			contracts := map[string][2][]string{"New": {{"Values", "Detail", "Body", "[]Row", "[]FilterField", "[]Icon", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Detail": {{}, {"Detail"}}, "Body": {{}, {"Body"}}, "Rows": {{}, {"[]Row"}}, "Filters": {{}, {"[]FilterField"}}, "Icon": {{"string"}, {"Icon"}}, "Text": {{"string"}, {"string"}}}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Console": {{"*ui.Context", "logview.Snapshot"}, {"Report"}}, "Detail": {{"*ui.Context", "logview.Snapshot"}, {"Report"}}, "ConsoleReading": {{}, {"string", "Reading", "bool"}}, "BodyReading": {{"string"}, {"BodyReading", "bool"}}, "FocusBody": {{"string", "string", "uint64"}, {"bool"}}}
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
				if !ok || nodePublicationText(lit.Body) != "{\n\treturn v.Scene + \":\" + rows[i].Key\n}" {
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
				if x.Name == "any" && !listKeyAny[x] || slices.Contains([]string{"error", "App", "session", "page", "prefs", "Store", "Repo", "UICommandRequest"}, x.Name) {
					issue("UI retains business owner " + x.Name)
				}
			case *ast.TypeSpec:
				if x.Assign.IsValid() {
					issue("UI aliases authority")
				}
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI aliases callback")
				}
				if fields, ok := x.Type.(*ast.StructType); ok && model {
					for _, field := range fields.Fields.List {
						text := settingsType(field.Type, aliases)
						allowed := slices.Contains([]string{"string", "bool", "uint8", "uint64", "float32", "ActionKind", "Style", "stdwidgets.ListPosition", "ui.Color"}, text)
						if len(field.Names) == 1 {
							name := field.Names[0].Name
							allowed = allowed || x.Name.Name == "Icon" && name == "Image" && text == "*ui.SVG" || x.Name.Name == "FilterField" && name == "Choices" && text == "[]Choice" || x.Name.Name == "Body" && map[string]string{"Reading": "stdreader.ReadingState", "Theme": "editor.Theme"}[name] == text || x.Name.Name == "Snapshot" && map[string]string{"values": "Values", "detail": "Detail", "body": "Body", "rows": "[]Row", "filters": "[]FilterField", "icons": "[]Icon", "labels": "map[string]string"}[name] == text
						}
						if !allowed {
							issue("projection leaks authority field")
						}
					}
				}
				if fields, ok := x.Type.(*ast.StructType); ok && view {
					for _, field := range fields.Fields.List {
						text := settingsType(field.Type, aliases)
						allowed := slices.Contains([]string{"string", "bool", "uint64", "logview.ActionKind", "ReaderIntent", "stdwidgets.ListPosition", "stdreader.ReadingState", "Reading", "BodyReading", "logview.Values", "logview.Detail", "[]Action", "[]Input"}, text)
						if len(field.Names) == 1 {
							name := field.Names[0].Name
							allowed = allowed || x.Name.Name == "Input" && name == "Element" && text == "ui.Element" || x.Name.Name == "Runtime" && !field.Names[0].IsExported() && map[string]string{"frame": "logview.Snapshot", "report": "Report", "list": "ui.ListState", "editors": "map[string]*stdreader.State", "readerVersion": "map[string]uint64", "bodyFocus": "map[string]uint64", "consoleRows": "[]logview.Row"}[name] == text
						}
						// Presentation of one condition; it never leaves this package.
						allowed = allowed || x.Name.Name == "filterChip" && text == "float32"
						if !allowed {
							issue("component report leaks native authority")
						}
					}
				}
			case *ast.Field:
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI stores callback")
				}
			case *ast.StarExpr:
				text := settingsType(x.X, aliases)
				if !(view && slices.Contains([]string{"Runtime", "ui.Context", "ui.Menu", "stdreader.State", "stdreader.FindBar", "stdreader.GoToLineBar", "composing", "f.Query()", "f.CaseSensitive()", "f.WholeWord()", "f.Regexp()", "f.InSelection()", "g.Text()"}, text) || model && (text == "ui.SVG" || text == "value.GoToOrigin" && fn != nil && fn.Name.Name == "cloneReading")) {
					issue("UI exposes writable pointer " + text)
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok {
					path := aliases[pkg.Name]
					if path == "github.com/egoist/mygo/ui" {
						allowed := []string{"Color", "SVG", "ListPosition"}
						if view {
							allowed = []string{"SpaceBetween", "Span", "Button", "ButtonBase", "Color", "ListPosition", "Center", "Checkbox", "Column", "Context", "Element", "End", "Font", "Icon", "InputEvent", "InputKeyDown", "List", "ListState", "Local", "Menu", "MenuButton", "Modal", "Modifiers", "Tabs", "RGBA", "RoleButton", "RoleDialog", "RoleStatus", "RoleToolbar", "Row", "Spacer", "Text", "ToggleBase", "Stretch", "Start", "Cmd", "Ctrl", "Shift", "Alt", "Key", "KeyEscape", "KeyEnter", "KeyF", "KeyG", "KeyE", "KeyH", "KeyL", "KeyK"}
						}
						if !slices.Contains(allowed, x.Sel.Name) {
							issue("renderer uses unreviewed SDK entry " + x.Sel.Name)
						}
					}
					if path == "github.com/egoist/mygo/ui/editor" {
						allowed := []string{"ReadingState", "Theme"}
						if view {
							allowed = []string{"ReadingState", "State", "FindBar", "GoToLineBar", "NewBuffer", "LanguageFor", "Binding", "NoCommand", "View"}
						}
						if !slices.Contains(allowed, x.Sel.Name) {
							issue("renderer uses unreviewed editor entry")
						}
					}
				}
				if view && slices.Contains([]string{"Window", "Application", "Services", "WriteClipboard", "OpenURL", "FileDialog", "Exec", "Run", "ReadFile", "WriteFile", "Use", "Provide"}, x.Sel.Name) {
					issue("UI executes outside semantic port")
				}
			}
			return true
		})
		if fn != nil {
			body := nodePublicationText(fn.Body)
			required := map[string][]string{}
			if model {
				required = map[string][]string{"cloneReading": {"slices.Clone(value.Selections)", "slices.Clone(value.FindScope)", "slices.Clone(value.Folds)", "origin := *value.GoToOrigin", "value.GoToOrigin = &origin"}, "cloneFilters": {"filters = slices.Clone(filters)", "filters[i].Choices = slices.Clone(filters[i].Choices)"}, "New": {"body.Reading = cloneReading(body.Reading)", "rows: slices.Clone(rows)", "filters: cloneFilters(filters)", "icons: slices.Clone(icons)", "labels: maps.Clone(labels)"}, "Body": {"value.Reading = cloneReading(value.Reading)"}, "Rows": {"return slices.Clone(s.rows)"}, "Filters": {"return cloneFilters(s.filters)"}}
			} else {
				required = map[string][]string{"button": {"c.Key(v.Token+\":\"+d.ReaderToken+\":\"+name)"}, "menu": {"c.Key(v.Token+\":\"+d.Token+\":\"+key)"}, "Console": {"c.Key(v.Scene)", "c.Key(v.Token+\":follow\")"}, "Detail": {"c.Key(d.Scene)", `c.Key(d.Token+":"+d.ReaderToken+":sections")`, `c.Key(d.Token+":"+d.ReaderToken+":copy-record")`, `c.Key(d.Token+":"+d.ReaderToken+":copy-section")`}, "bodyView": {"buffer := editor.NewBuffer(body.Text)", "ed.RestoreReading(body.Reading)", "r.readerVersion[key] != d.ReaderVersion", "ed.Bindings = []editor.Binding", "Key: ui.KeyE, Command: editor.NoCommand", "Key: ui.KeyL, Command: editor.NoCommand", "Key: ui.KeyH, Command: editor.NoCommand"}}
			}
			for _, text := range required[fn.Name.Name] {
				if !strings.Contains(body, text) {
					issue("projection clone or fixed native identity missing")
				}
			}
		}
	}
}
