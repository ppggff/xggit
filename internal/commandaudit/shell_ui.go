package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func shellUISource(r *Report, rel string, file *ast.File) {
	view, renderer := strings.HasPrefix(rel, "internal/shellview/"), strings.HasPrefix(rel, "internal/shellui/")
	if !view && !renderer {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "shell UI "+reason+": "+rel) }
	imports := map[string]string{}
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		imports[path[strings.LastIndex(path, "/")+1:]] = path
		allowed := []string{"github.com/egoist/mygo/ui"}
		if view {
			allowed = append(allowed, "slices")
		} else {
			allowed = append(allowed, "runtime", "time", "strings", "xggit/internal/shellview", "xggit/internal/viewui")
		}
		if imp.Name != nil || !slices.Contains(allowed, path) {
			issue("imports writable owner or executor")
		}
	}
	api := map[string][2][]string{}
	fields := map[string]map[string]string{}
	if renderer {
		api = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Begin": {{"*ui.Context"}, {"Slots"}}, "TitleHeight": {{"ui.TitleBar"}, {"float32"}}, "RenderHeader": {{"*ui.Context", "shellview.Header"}, {"Slots", "Report"}}, "RenderStatus": {{"*ui.Context", "shellview.Status"}, {"Report"}}, "RenderLayout": {{"*ui.Context", "shellview.Layout"}, {"Slots", "Report"}}}
		fields = map[string]map[string]string{"Slots": {"Header": "ui.Element", "Status": "ui.Element", "Content": "ui.Element", "Sidebar": "ui.Element", "Workspace": "ui.Element", "Activity": "ui.Element"}, "Runtime": {"order": "[]shellview.Order", "opening": "map[string]shellview.Header"}, "Report": {"Actions": "[]Action"}}
	} else {
		api = map[string][2][]string{"NewHeader": {{"HeaderValues", "[]Repository", "[]Order", "[]Toolbar", "[]MenuItem", "[]MenuItem", "[]Icon", "[]Label"}, {"Header"}}, "Values": {{}, {"HeaderValues"}}, "Repositories": {{}, {"[]Repository"}}, "Order": {{}, {"[]Order"}}, "Toolbar": {{"string"}, {"Control"}}, "Menu": {{}, {"[]MenuItem"}}, "OpenMenu": {{}, {"[]MenuItem"}}, "Icon": {{"string"}, {"*ui.SVG"}}, "Text": {{"string"}, {"string"}}}
		fields = map[string]map[string]string{"Header": {"values": "HeaderValues", "repositories": "[]Repository", "order": "[]Order", "toolbar": "[]Toolbar", "openMenu": "[]MenuItem", "menu": "[]MenuItem", "icons": "[]Icon", "labels": "[]Label"}, "HeaderValues": {"Toggle": "Control", "Details": "Control", "Close": "Control", "Open": "Control", "Navigate": "Control", "Menu": "Control"}, "Repository": {"Close": "Control"}, "Toolbar": {"Control": "Control"}, "MenuItem": {"Control": "Control"}, "Icon": {"SVG": "*ui.SVG"}, "Notice": {"Copy": "Control", "Action": "Control"}, "Status": {"Background": "Control", "HideProgress": "Control", "ReadHistory": "Control", "ClearRead": "Control", "CopyIcon": "*ui.SVG", "DetailsClosedIcon": "*ui.SVG", "DetailsOpenIcon": "*ui.SVG", "BellIcon": "*ui.SVG", "CloseIcon": "*ui.SVG", "Cancel": "Control", "Close": "Control", "Active": "Notice", "History": "[]Notice"}, "Layout": {"Retry": "Control"}}
	}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("retains global authority")
		}
		if fn, ok := decl.(*ast.FuncDecl); ok {
			expected, found := api[fn.Name.Name]
			if fn.Name.IsExported() && (!found || !closedRendererAPI(fn, imports, expected)) {
				issue("API leaks writable authority or callback")
			}
			guards := map[string][]string{}
			if renderer {
				guards = map[string][]string{"RenderHeader": {"selected := 0", "viewui.ScrollingTabs(c, slot, v.Roster, selected, names, false,", "r.repositoryMenu(m, frame, repos[i], &report)", "emit(&report, repos[candidate].Activate, \"button\")", "r.order = frame.Order()", ".DragWindow()"}, "repositoryMenu": {"r.opening[\"repository\"] = frame", "Token: scope.Token", "Key: repo.Close.Key"}, "menu": {"r.opening[name] = frame", "original.Repositories()", "headerMenuItems(original, name)", "Token: scope.Token"}, "RenderLayout": {"draft.token != v.Token", "element.Changed()", "!stdwidgets.PointerHeld(c) && draft.pending"}}
			} else {
				guards = map[string][]string{"NewHeader": {"slices.Clone(repositories)", "slices.Clone(order)", "slices.Clone(toolbar)", "slices.Clone(openMenu)", "slices.Clone(menu)", "slices.Clone(icons)", "slices.Clone(labels)"}, "Repositories": {"slices.Clone(h.repositories)"}, "Order": {"slices.Clone(h.order)"}, "Menu": {"slices.Clone(h.menu)"}, "OpenMenu": {"slices.Clone(h.openMenu)"}}
			}
			for _, guard := range guards[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					issue("native scope or detached value guard missing " + fn.Name.Name)
				}
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt, *ast.InterfaceType, *ast.ChanType:
				issue("hides authority")
			case *ast.Ident:
				if slices.Contains([]string{"App", "page", "session", "prefs", "Repo", "Store", "UICommandRequest", "Binding"}, x.Name) {
					issue("retains writable owner")
				}
			case *ast.TypeSpec:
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
						allowed := slices.Contains([]string{"string", "bool", "float32", "ui.Color"}, typ) || fields[x.Name.Name][name.Name] == typ
						if view && x.Name.Name == "Header" && name.IsExported() {
							allowed = false
						}
						if !allowed {
							issue("projection or report leaks authority")
						}
					}
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && pkg.Name == "ui" {
					allowed := []string{"SVG", "Color"}
					if renderer {
						allowed = append(allowed, "Context", "Element", "TitleBar", "Column", "Row", "Box", "Text", "ButtonBase", "Button", "Icon", "Menu", "MenuButton", "Split", "Local", "RoleButton", "Center", "End", "Start", "Scroll", "Span")
					}
					if !slices.Contains(allowed, x.Sel.Name) {
						issue("unreviewed SDK entry " + x.Sel.Name)
					}
				}
				if pkg, ok := x.X.(*ast.Ident); renderer && ok && pkg.Name == "viewui" &&
					!slices.Contains([]string{"ScrollingTabs", "WideTabBarMinWidth", "Typeface", "TypefaceColumn", "MiddleText"}, x.Sel.Name) {
					issue("unreviewed shared UI entry " + x.Sel.Name)
				}
				if renderer && x.Sel.Name == "PointerPosition" {
					issue("pointer tracking competes with window drag")
				}
				if renderer && slices.Contains([]string{"Services", "Application", "Window", "Use", "Provide", "Bind", "OnClick", "OnShortcut", "WriteClipboard", "ReadFile", "WriteFile", "OpenURL"}, x.Sel.Name) {
					issue("executes outside semantic report")
				}
			}
			return true
		})
	}
}
func shellHostSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "shell UI "+reason+": "+rel) }
	for _, imp := range file.Imports {
		if literal(imp.Path) == "xggit/internal/shellui" && (imp.Name != nil || !slices.Contains([]string{"internal/app/app.go", "internal/app/shell_host.go", "internal/app/shell_header_host.go"}, rel)) {
			issue("native component import escapes assembly owners")
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"titleActions", "commandSplit", "sidebarWidthForWindow", "toolbarActionsView", "repositoryIdentityView", "applicationMenu"}, id.Name) {
			issue("retired native owner or UI helper returned")
		}
		if field, ok := n.(*ast.Field); ok && nodePublicationText(field.Type) == "shellui.Slots" {
			issue("Core retains frame slots")
		}
		return true
	})
	guards := map[string][]string{
		"consumeShellHeader": {"a.current() != f.owner", "f.token != a.shellHeaderToken(a.themeList(f.locale))", "action.Token != f.token", "f.requests[action.Key]", "a.ExecuteUICommand"},
		"consumeShellStatus": {"f.token != a.shellStatusToken()", "action.Token != f.token", "f.requests[action.Key]", "a.shellProgressCurrent(f.progress, action.Key)", "a.ExecuteUICommand"},
		"consumeShellLayout": {"f.owner != a.current()", "f.token != a.shellLayoutToken()", "action.Size > 10000", "f.requests[action.Key]", "a.ExecuteUICommand"},
		"shellRoster":        {"s.commandEpoch", "a.repositoryCommandKey(s)", "%p"},
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		for _, guard := range guards[fn.Name.Name] {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("original target guard missing " + fn.Name.Name)
			}
		}
		projection := slices.Contains([]string{
			"internal/feature/presentation/header.go", "internal/feature/panels/status.go",
			"internal/feature/activity/progress.go", "internal/feature/workspace/unavailable.go",
		}, rel)
		if !projection && !slices.Contains([]string{"internal/app/shell_host.go", "internal/app/shell_header_host.go"}, rel) {
			continue
		}
		parents := map[ast.Node]ast.Node{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			ast.Inspect(n, func(child ast.Node) bool {
				if child == nil || child == n {
					return true
				}
				if _, exists := parents[child]; !exists {
					parents[child] = n
				}
				return false
			})
			return true
		})
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if selector, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := selector.X.(*ast.Ident); ok && slices.Contains([]string{"slots", "body"}, id.Name) && slices.Contains([]string{"Header", "Status", "Content", "Sidebar", "Workspace", "Activity"}, selector.Sel.Name) {
					outer, ok := parents[selector].(*ast.SelectorExpr)
					if !ok || outer.Sel.Name != "Children" {
						issue("slot escapes immediate assembly")
					}
				}
			}
			if call, ok := n.(*ast.CallExpr); ok {
				name := callName(call.Fun)
				if strings.HasPrefix(name, "ui.") {
					issue("host renders native UI")
				}
				if (projection || strings.HasPrefix(fn.Name.Name, "project")) && slices.Contains([]string{"ExecuteUICommand", "invokeCommand", "persistPrefs", "runTask"}, name[strings.LastIndexByte(name, '.')+1:]) {
					issue("projection executes business")
				}
				if strings.HasSuffix(name, ".Children") {
					for _, arg := range call.Args {
						if closure, ok := arg.(*ast.FuncLit); ok {
							ast.Inspect(closure.Body, func(n ast.Node) bool {
								if inner, ok := n.(*ast.CallExpr); ok {
									allowed := []string{"a.titleBarView", "a.activityButton", "a.sidebar", "a.renderSidebar", "a.consumeSidebarReport", "a.workspace", "a.welcome", "shellui.RenderStatus", "a.shellUI.RenderLayout", "a.consumeShellStatus", "a.consumeShellLayout", "a.shellStatusToken", "body.Sidebar.Children", "body.Workspace.Children", "len", "a.reportError", "err.Error"}
									if !slices.Contains(allowed, callName(inner.Fun)) {
										issue("slot closure executes business helper")
									}
								}
								if assign, ok := n.(*ast.AssignStmt); ok {
									for _, lhs := range assign.Lhs {
										if _, ok := lhs.(*ast.SelectorExpr); ok {
											issue("slot closure writes business state")
										}
									}
								}
								if _, ok := n.(*ast.GoStmt); ok {
									issue("slot escapes frame")
								}
								return true
							})
						}
					}
				}
			}
			return true
		})
	}
}
