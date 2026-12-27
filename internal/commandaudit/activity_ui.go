package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func activityUISource(r *Report, rel string, file *ast.File) {
	view := strings.HasPrefix(rel, "internal/activityui/")
	model := strings.HasPrefix(rel, "internal/activityview/")
	host := rel == "internal/app/activity_host.go"
	if !view && !model && !host {
		return
	}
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
			allowed = []string{"fmt", "math", "time", "github.com/egoist/mygo/ui", "xggit/internal/activityview", "xggit/internal/viewui"}
		}
		if !host && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			r.Violations = append(r.Violations, "activity UI imports authority: "+rel+":"+path)
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		key := rel + ":"
		if fn != nil {
			key += fn.Name.Name
		}
		if !host {
			if global, ok := decl.(*ast.GenDecl); ok && global.Tok == token.VAR {
				r.Violations = append(r.Violations, "activity UI retains global authority: "+key)
			}
			if fn != nil && fn.Name.IsExported() {
				contracts := map[string][2][]string{
					"New":    {{"Values", "[]Job", "[]Recent", "[]Icon", "map[string]string"}, {"Snapshot"}},
					"Values": {{}, {"Values"}}, "Jobs": {{}, {"[]Job"}}, "Recents": {{}, {"[]Recent"}}, "Icon": {{"string"}, {"Icon"}}, "Text": {{"string"}, {"string"}},
				}
				if view {
					contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Button": {{"*ui.Context", "activityview.Snapshot", "float32", "bool"}, {"[]Action"}}, "Panel": {{"*ui.Context", "activityview.Snapshot"}, {"[]Action"}}, "Metrics": {{}, {"Metrics"}}}
				}
				contract, known := contracts[fn.Name.Name]
				if !known || !closedRendererAPI(fn, aliases, contract) {
					r.Violations = append(r.Violations, "activity API permits hidden authority: "+key)
				}
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.InterfaceType, *ast.ChanType:
					r.Violations = append(r.Violations, "activity UI hides authority carrier: "+key)
				case *ast.Ident:
					if slices.Contains([]string{"any", "error", "App", "session", "page", "prefs", "Store", "Repo", "Binding", "Renderer", "UICommandRequest", "navCandidate", "cmdexec"}, x.Name) {
						r.Violations = append(r.Violations, "activity UI retains business owner: "+key)
					}
				case *ast.TypeSpec:
					if x.Assign.IsValid() {
						r.Violations = append(r.Violations, "activity UI aliases authority: "+key)
					}
					if _, ok := x.Type.(*ast.FuncType); ok {
						r.Violations = append(r.Violations, "activity UI aliases callback: "+key)
					}
					if model {
						shapes := map[string]map[string]string{
							"Job":      {"Action": "string", "Key": "string", "Icon": "string", "Title": "string", "Context": "string", "Cancel": "bool"},
							"Recent":   {"ID": "string", "Icon": "string", "PageKind": "string", "Summary": "string", "Title": "string", "Detail": "string", "Disabled": "string"},
							"Update":   {"Key": "string", "Text": "string", "Label": "string", "Disabled": "string", "Error": "string", "Progress": "float64", "ShowProgress": "bool", "Busy": "bool", "RestartReady": "bool"},
							"Values":   {"Identity": "string", "Open": "bool", "Active": "bool", "HasUpdate": "bool", "Motion": "bool", "NoRecentHover": "bool", "Update": "Update", "Font": "string", "FontSize": "float32"},
							"Icon":     {"Name": "string", "Image": "*ui.SVG", "Color": "ui.Color"},
							"Snapshot": {"values": "Values", "jobs": "[]Job", "recents": "[]Recent", "icons": "[]Icon", "labels": "map[string]string"},
						}
						want, known := shapes[x.Name.Name]
						fields, ok := x.Type.(*ast.StructType)
						valid := known && ok
						count := 0
						if valid {
							for _, field := range fields.Fields.List {
								text := nodePublicationText(field.Type)
								for alias, path := range aliases {
									if path == "github.com/egoist/mygo/ui" {
										text = strings.ReplaceAll(text, alias+".", "ui.")
									}
								}
								for _, name := range field.Names {
									count++
									if want[name.Name] != text {
										valid = false
									}
								}
							}
						}
						if !valid || count != len(want) {
							r.Violations = append(r.Violations, "activity projection leaks authority field: "+key)
						}
					}
				case *ast.Field:
					if _, ok := x.Type.(*ast.FuncType); ok {
						r.Violations = append(r.Violations, "activity UI stores callback: "+key)
					}
				case *ast.StarExpr:
					allowed := model && nodePublicationText(x.X) == "ui.SVG" || view && slices.Contains([]string{"Runtime", "activityParticle"}, nodePublicationText(x.X))
					if sel, ok := x.X.(*ast.SelectorExpr); ok {
						if pkg, ok := sel.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
							allowed = model && sel.Sel.Name == "SVG" || view && slices.Contains([]string{"Context", "Painter"}, sel.Sel.Name)
						}
					}
					if !allowed {
						r.Violations = append(r.Violations, "activity UI exposes writable pointer: "+key)
					}
				case *ast.GoStmt:
					r.Violations = append(r.Violations, "activity UI starts unowned async work: "+key)
				case *ast.SelectorExpr:
					if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
						allowed := []string{"Color", "SVG"}
						if view {
							allowed = []string{"Box", "Button", "ButtonBase", "Center", "Color", "Column", "Context", "Element", "Hex", "Icon", "Painter", "Popover", "Progress", "Rect", "RoleButton", "Row", "Scroll", "Span", "Text"}
						}
						if !slices.Contains(allowed, x.Sel.Name) {
							r.Violations = append(r.Violations, "activity renderer uses unreviewed SDK entry: "+key)
						}
					}
					if view && slices.Contains([]string{"Window", "Application", "Services", "WriteClipboard", "WriteClipboardData", "OpenURL", "FileDialog", "Exec", "Run", "ReadFile", "WriteFile", "Use", "Provide", "Value"}, x.Sel.Name) {
						r.Violations = append(r.Violations, "activity UI executes outside semantic port: "+key)
					}
				}
				return true
			})
		}
		if model && fn != nil {
			if fn.Name.Name == "New" {
				for _, value := range []string{"jobs", "recents", "icons", "labels"} {
					clone := "slices.Clone(" + value + ")"
					if value == "labels" {
						clone = "maps.Clone(labels)"
					}
					if !strings.Contains(nodePublicationText(fn.Body), value+": "+clone) {
						r.Violations = append(r.Violations, "activity projection shares constructor container: "+key)
					}
				}
			}
			if fn.Name.Name == "Jobs" || fn.Name.Name == "Recents" {
				name := strings.ToLower(fn.Name.Name)
				if nodePublicationText(fn.Body) != "{\n\treturn slices.Clone(s."+name+")\n}" {
					r.Violations = append(r.Violations, "activity projection returns shared container: "+key)
				}
			}
		}
		if view && fn != nil {
			required := map[string]string{"panel": "ui.Row(c.Key(j.Key))", "updateRow": "ui.ButtonBase(c.Key(v.Key))", "Button": "frame.Values().Identity", "Panel": "frame.Values().Identity"}
			if text, ok := required[fn.Name.Name]; ok && !strings.Contains(nodePublicationText(fn.Body), text) {
				r.Violations = append(r.Violations, "activity native client lacks fixed target identity: "+key)
			}
		}
		if host && fn != nil && slices.Contains([]string{"activityButton", "mountActivity"}, fn.Name.Name) {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok {
					r.Violations = append(r.Violations, "activity assembly captures business closure: "+key)
				}
				if call, ok := n.(*ast.CallExpr); ok && !slices.Contains([]string{"activityui.New", "activity.Jobs", "a.activityHost", "a.mountActivity", "a.activity.Mount", "a.activityFrame", "a.activityUI.Button", "a.consumeActivity", "a.reportError", "err.Error"}, nodePublicationText(call.Fun)) {
					r.Violations = append(r.Violations, "activity assembly executes unbounded helper: "+key)
				}
				if write, ok := n.(*ast.AssignStmt); ok && write.Tok != token.DEFINE {
					for _, lhs := range write.Lhs {
						if !slices.Contains([]string{"a.activityUI"}, nodePublicationText(lhs)) {
							r.Violations = append(r.Violations, "activity assembly writes business state: "+key)
						}
					}
				}
				return true
			})
		}
		if host && fn != nil && fn.Name.Name == "consumeActivity" {
			for _, guard := range []string{"a.activity.Resolve(a.activityHost(), f.Panel, action)", "ID: chosen.Command, Arguments: chosen.Arguments", "f.recents[chosen.Recent]"} {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					r.Violations = append(r.Violations, "activity control runs without its original panel: "+key)
				}
			}
		}
	}
}
