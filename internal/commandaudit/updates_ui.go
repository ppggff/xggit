package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func updatesUISource(r *Report, rel string, file *ast.File) {
	view, model, host := strings.HasPrefix(rel, "internal/updatesui/"), strings.HasPrefix(rel, "internal/updatesview/"), rel == "internal/app/updates_host.go"
	aboutHost := rel == "internal/app/about_host.go"
	if rel == "internal/feature/about/actions.go" || rel == "internal/feature/updates/view.go" {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "ResolveAction" {
				continue
			}
			required := []string{`action.Source != "button"`, `action.Source != "internal"`, "action.Kind != updatesview.Close", "p.Resolve(h, action.Kind, action.Scene, action.Token, action.Key)"}
			if rel == "internal/feature/about/actions.go" {
				required = []string{"!s.Open()", "v.Token != s.Token(run)", "action.Scene != v.Scene", "action.Token != v.Token", "action.Kind == v.Project.Kind", "action.Key == v.Project.Key", "action.Kind == v.Releases.Kind", "action.Key == v.Releases.Key", `action.Source == "link"`, "ProjectionToken: v.Token", "Target: action.Key, Token: v.Token"}
			}
			for _, text := range required {
				if !strings.Contains(nodePublicationText(fn.Body), text) {
					r.Violations = append(r.Violations, "updates action is not tied to its original control: "+rel)
				}
			}
		}
		return
	}
	if !view && !model && !host && !aboutHost {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "updates "+reason+": "+rel) }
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
			allowed = []string{"strings", "time", "github.com/egoist/mygo/ui", "xggit/internal/updatesview"}
			if rel == "internal/updatesui/view.go" && imp.Name == nil {
				allowed = append(allowed, "github.com/egoist/mygo/ui/markdown")
			}
		}
		if !host && !aboutHost && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if aboutHost && fn != nil {
			required := map[string][]string{
				"aboutAppMenu":        {"a.invokeCommand(\"app.about\", \"menu\", cmdexec.Empty{})"},
				"consumeAboutActions": {"a.closing", "a.about.state.ResolveAction(a.commandRun(), frame.Values(), action)", "a.ExecuteUICommand(UICommandRequest{", "ID: command.ID", "Arguments: command.Arguments", "Source: action.Source", "a.about.state.AfterAction(result)"},
			}
			for _, text := range required[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), text) {
					issue("About menu or original action guard missing")
				}
			}
		}
		if host && fn != nil && fn.Name.Name == "consumeUpdatesActions" {
			for _, text := range []string{"chosen, err := p.ResolveAction(a.updatesHost(), action)", "a.updates.State.AfterAction(session, result)", "Source: action.Source", "a.ExecuteUICommand(UICommandRequest{", "ID: chosen.Command", "json.RawMessage(chosen.Arguments)"} {
				if !strings.Contains(nodePublicationText(fn.Body), text) {
					issue("original panel or frozen action guard missing")
				}
			}
		}
		if host || aboutHost {
			viewName := "updatesView"
			allowedCalls := []string{"updatesui.New", "a.updates.State.Open", "a.updatesPanel", "a.updatesUI.Render", "a.consumeUpdatesActions"}
			allowedWrites := []string{"a.updatesUI"}
			if aboutHost {
				viewName = "aboutView"
				allowedCalls = []string{"updatesui.New", "a.about.state.Open", "a.aboutProjection", "a.about.renderer.Render", "a.consumeAboutActions"}
				allowedWrites = []string{"a.about.renderer"}
			}
			if fn == nil || fn.Name.Name != viewName {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit:
					issue("assembly captures business closure")
				case *ast.CallExpr:
					if !slices.Contains(allowedCalls, nodePublicationText(x.Fun)) {
						issue("assembly executes unbounded helper")
					}
				case *ast.AssignStmt:
					if x.Tok != token.DEFINE {
						for _, lhs := range x.Lhs {
							if !slices.Contains(allowedWrites, nodePublicationText(lhs)) {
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
			contracts := map[string][2][]string{"New": {{"Values", "[]Line", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Lines": {{}, {"[]Line"}}, "Text": {{"string"}, {"string"}}}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Render": {{"*ui.Context", "updatesview.Snapshot"}, {"[]Action"}}}
			}
			contract, ok := contracts[fn.Name.Name]
			if !ok || !closedRendererAPI(fn, aliases, contract) {
				issue("API permits hidden authority")
			}
		}
		markdownCalls := map[*ast.SelectorExpr]bool{}
		linkCalls := map[*ast.SelectorExpr]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				if selector, ok := x.Fun.(*ast.SelectorExpr); ok && nodePublicationText(selector) == "markdown.View" {
					markdownCalls[selector] = true
					if len(x.Args) != 3 || strings.Join(strings.Fields(nodePublicationText(x.Args[2])), "") != "&markdown.Options{WrapCode:true,OnLink:func(string){}}" {
						issue("release notes renderer has interactive options")
					}
				}
				if selector, ok := x.Fun.(*ast.SelectorExpr); ok && nodePublicationText(selector) == "ui.Link" {
					linkCalls[selector] = true
					if len(x.Args) != 3 || nodePublicationText(x.Args[2]) != "\"\"" {
						issue("link widget bypasses the semantic port")
					}
				}
			case *ast.InterfaceType, *ast.ChanType:
				issue("UI hides authority carrier")
			case *ast.GoStmt:
				issue("UI starts unowned async work")
			case *ast.Ident:
				if slices.Contains([]string{"any", "error", "App", "session", "page", "prefs", "Store", "Repo", "Binding", "UICommandRequest"}, x.Name) {
					issue("UI retains business owner")
				}
			case *ast.StarExpr:
				if !(view && slices.Contains([]string{"Runtime", "ui.Context"}, settingsType(x.X, aliases))) {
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
						allowed := slices.Contains([]string{"string", "bool", "uint8", "uint64", "float32", "float64", "ui.Color"}, text)
						if model {
							allowed = allowed || slices.Contains([]string{"Section", "ActionKind", "Button", "Link"}, text)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Snapshot" && !name.IsExported() && map[string]string{"values": "Values", "lines": "[]Line", "labels": "map[string]string"}[name.Name] == text
							}
						} else {
							allowed = allowed || slices.Contains([]string{"updatesview.ActionKind", "[]Action"}, text)
							if len(field.Names) == 1 {
								name := field.Names[0]
								allowed = allowed || x.Name.Name == "Runtime" && !name.IsExported() && map[string]string{"frame": "updatesview.Snapshot", "actions": "[]Action"}[name.Name] == text
							}
						}
						if !allowed {
							issue("projection or report leaks authority field")
						}
					}
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui/markdown" && x.Sel.Name != "Options" && !markdownCalls[x] {
					issue("renderer uses unreviewed Markdown entry")
				}
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
					allowed := []string{"Color"}
					if view {
						allowed = []string{"Button", "Center", "Column", "Context", "Element", "End", "Link", "Modal", "PrimaryButton", "Progress", "Row", "Scroll", "Text"}
					}
					if !slices.Contains(allowed, x.Sel.Name) {
						issue("renderer uses unreviewed SDK entry")
					}
					if x.Sel.Name == "Link" && !linkCalls[x] {
						issue("link widget bypasses the semantic port")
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
				required = map[string][]string{"New": {"lines: slices.Clone(lines)", "labels: maps.Clone(labels)"}, "Lines": {"return slices.Clone(s.lines)"}}
			} else {
				required = map[string][]string{"button": {"c.Key(button.Key)"}, "link": {"c.Key(link.Key)"}, "Render": {"c.Key(v.Scene)", "c.Key(v.Scene+\":close\")"}}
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
