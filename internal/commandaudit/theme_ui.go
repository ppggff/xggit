package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func themeUISource(r *Report, rel string, file *ast.File) {
	view, model, host := strings.HasPrefix(rel, "internal/themeui/"), strings.HasPrefix(rel, "internal/themeview/"), rel == "internal/app/theme_host.go"
	if !view && !model && !host {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "theme "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = path
		allowed := []string{"maps", "slices", "github.com/egoist/mygo/ui"}
		if view {
			allowed = []string{"fmt", "github.com/egoist/mygo/ui", "xggit/internal/themeview", "xggit/internal/viewui"}
		}
		if !host && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if host {
			if fn == nil || fn.Name.Name != "themeEditorView" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit:
					issue("assembly captures business closure")
				case *ast.CallExpr:
					if !slices.Contains([]string{"themeui.New", "a.themes.State.Open", "a.commandPanel.Open", "a.settings.State.Open", "a.themeFrame", "a.themeUI.Render", "frame.model.Values", "a.consumeThemeReport", "a.reportError", "err.Error"}, nodePublicationText(x.Fun)) {
						issue("assembly executes unbounded helper")
					}
				case *ast.AssignStmt:
					if x.Tok != token.DEFINE {
						for _, lhs := range x.Lhs {
							if !slices.Contains([]string{"a.themeUI", "a.themeReadingScene"}, nodePublicationText(lhs)) {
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
			contracts := map[string][2][]string{"New": {{"Values", "[]Row", "[]Choice", "[]Choice", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Rows": {{}, {"[]Row"}}, "Themes": {{}, {"[]Choice"}}, "Groups": {{}, {"[]Choice"}}, "Text": {{"string"}, {"string"}}}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Render": {{"*ui.Context", "themeview.Snapshot"}, {"Report"}}, "Reading": {{}, {"string", "themeview.Reading", "bool"}}}
			}
			contract, ok := contracts[fn.Name.Name]
			if !ok || !closedRendererAPI(fn, aliases, contract) {
				issue("API permits hidden authority")
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.InterfaceType, *ast.ChanType:
				issue("UI hides authority carrier")
			case *ast.GoStmt:
				issue("UI starts unowned async work")
			case *ast.Ident:
				if slices.Contains([]string{"any", "error", "App", "session", "page", "prefs", "Store", "Repo", "Binding", "UICommandRequest"}, x.Name) {
					issue("UI retains business owner")
				}
			case *ast.StarExpr:
				if !(view && slices.Contains([]string{"Runtime", "ui.Context", "ui.Menu"}, settingsType(x.X, aliases))) {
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
							allowed = allowed || slices.Contains([]string{"Reading", "Job"}, text)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Values" && name.Name == "Safe" && text == "Palette" || x.Name.Name == "Snapshot" && !name.IsExported() && map[string]string{"values": "Values", "rows": "[]Row", "themes": "[]Choice", "groups": "[]Choice", "labels": "map[string]string"}[name.Name] == text
							}
						} else {
							allowed = allowed || slices.Contains([]string{"themeview.ActionKind", "themeview.Reading", "[]Action", "[]Input"}, text)
							if len(field.Names) == 1 {
								name := field.Names[0]
								allowed = allowed || x.Name.Name == "Input" && name.Name == "Element" && text == "ui.Element" || x.Name.Name == "Runtime" && !name.IsExported() && map[string]string{"frame": "themeview.Snapshot", "report": "Report", "scroll": "ui.ScrollState"}[name.Name] == text
							}
						}
						if !allowed {
							issue("projection or report leaks authority field")
						}
					}
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
					allowed := []string{"Color", "Theme"}
					if view {
						allowed = []string{"DarkTheme", "LightTheme", "Box", "Button", "ButtonBase", "Center", "Checkbox", "ColorWell", "Column", "Context", "Element", "InputEvent", "InputKeyDown", "KeyDown", "KeyEnter", "KeyEscape", "KeyF", "KeyUp", "Cmd", "Menu", "MenuButton", "Modal", "PrimaryButton", "RoleButton", "Row", "Scroll", "ScrollState", "Start", "Text"}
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
				required = map[string][]string{"New": {"rows: slices.Clone(rows)", "themes: slices.Clone(themes)", "groups: slices.Clone(groups)", "labels: maps.Clone(labels)"}, "Rows": {"return slices.Clone(s.rows)"}, "Themes": {"return slices.Clone(s.themes)"}, "Groups": {"return slices.Clone(s.groups)"}}
			} else {
				required = map[string][]string{"quiet": {"c.Key(v.Token+\":\"+key)"}, "menu": {"c.Key(v.Token+\":\"+key)"}, "more": {"c.Key(v.Token+\":more\")"}, "Render": {"c.Key(v.Scene)", "if v.Safe.Dark", "c.SetTheme(safe)", "c.Key(v.Token+\":save\")", "c.Key(v.Scene+\":\"+row.ID+\":color\")"}}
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
