package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// These readers can be used directly in a list key or a row callback.
// Check both the value receiver and the complete read, not just the return type.
func navigationSnapshotRead(fn *ast.FuncDecl) bool {
	var body string
	switch fn.Name.Name {
	case "SidebarRows":
		body = "{ return SidebarRows{rows: s.values.Sidebar.Rows} }"
	case "WithSidebarRows":
		body = "{ s.values.Sidebar.Rows = rows.rows return s }"
	case "SidebarInfo":
		body = "{ sidebar := s.values.Sidebar count := len(sidebar.Rows) sidebar.Rows = nil return cloneValues(Values{Sidebar: sidebar}).Sidebar, count }"
	case "SidebarRow":
		body = "{ return s.values.Sidebar.Rows[index] }"
	case "Style":
		body = "{ return s.values.Style }"
	default:
		return true
	}
	return fn.Recv != nil && len(fn.Recv.List) == 1 && nodePublicationText(fn.Recv.List[0].Type) == "Snapshot" && fn.Body != nil && strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") == body
}

func navigationUISource(r *Report, rel string, file *ast.File) {
	if strings.HasPrefix(rel, "internal/navigationcommand/") {
		sidebarCommandSource(r, rel, file)
		return
	}
	navigationSidebarFactory(r, rel, file)
	if application(rel) {
		for _, decl := range file.Decls {
			fn, _ := decl.(*ast.FuncDecl)
			if fn == nil {
				continue
			}
			calls := map[ast.Expr]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					calls[c.Fun] = true
				}
				return true
			})
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok {
					allowed := true
					switch s.Sel.Name {
					case "maintainSidebarReferenceReads":
						allowed = rel == "internal/app/workspace_state.go" && fn.Name.Name == "beginWorkspaceFrame"
					case "installSidebarReferenceRead":
						allowed = rel == "internal/app/sidebar_reference_read.go" && fn.Name.Name == "maintainSidebarReferenceReads"
					default:
						return true
					}
					if !allowed || !calls[s] {
						r.Violations = append(r.Violations, "navigation derived read escapes concrete lifecycle: "+rel)
					}
				}
				return true
			})
		}
	}

	view, model := strings.HasPrefix(rel, "internal/navigationui/"), strings.HasPrefix(rel, "internal/navigationview/")
	host := rel == "internal/app/navigation_host.go" || rel == "internal/app/file_picker_host.go"
	navigatorSource := rel == "internal/app/navigator_sources.go"
	port := rel == "internal/app/sidebar_reference_read.go"
	menu := rel == "internal/app/navigation_external_menu.go" || rel == "internal/app/navigation_menus.go" || rel == "internal/app/sidebar_command_port.go"
	if !view && !model && !host && !navigatorSource && !port && !menu {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "navigation "+reason+": "+rel) }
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
			allowed = []string{"unicode/utf8", "github.com/egoist/mygo/ui", "xggit/internal/navigationview", "xggit/internal/viewui", "xggit/internal/navigationcommand"}
			if rel == "internal/navigationui/navigator.go" {
				allowed = append(allowed, "strings")
			}
		}
		if (view || model) && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if host || navigatorSource || port || menu {
			if fn == nil {
				continue
			}
			body := nodePublicationText(fn.Body)
			required := map[string][]string{
				"filePickerFrameValid":    {"a.commandRun() != frame.run", "a.filePickerScene() != frame.scene", "a.versionFiles.owner != frame.owner", "a.current() != frame.owner", "frame.owner.commandEpoch == frame.epoch", "frame.page.commandInstance == frame.instance", "a.versionFileContext(frame.owner)"},
				"consumeFilePickerReport": {"!a.filePickerFrameValid(frame)", "a.versionFilesToken() != expected", "action.Scene != frame.scene", "action.Token != frame.token", "report.Scene != frame.scene", "validNavigationReading(report.Reading, v.readingVersion)", "report.FocusConsumed == v.focusSerial", "a.ExecuteUICommand(UICommandRequest"},

				"navigatorFrameValid":           {"a.commandRun() != frame.run", "a.navigatorScene() != frame.scene", "a.navigator.context != frame.owner", "frame.owner.commandEpoch != frame.epoch", "frame.page.commandInstance != frame.pageInstance"},
				"consumeNavigatorReport":        {"a.navigatorToken() != expected", "action.Scene != frame.scene", "action.Token != frame.token", "frame.candidates[action.Target]", "a.navigationMenuValid(plan)", "plan.requests[action.Target]"},
				"sidebarFrameValid":             {"a.current() == owner", "owner.commandEpoch == frame.epoch", "frame.page.commandInstance == frame.pageInstance", "owner.current() == frame.page", "a.commandRun() == frame.run", "a.sidebarScene(owner) == frame.scene"},
				"consumeSidebarReport":          {"!a.sidebarFrameValid(frame)", "a.sidebarProjectionToken(owner) != expected", "action.Scene != frame.scene", "action.Token != frame.token", "a.resolveSidebarAction(frame, action)", "a.ExecuteUICommand(request)"},
				"describeSidebarMenu":           {"!a.sidebarFrameValid(frame)", "a.sidebarProjectionToken(frame.owner) != frame.token", "sidebarFrameRow(frame, target)", "a.commands.admission", "frame.page.historyJob.Seq"},
				"resolveSidebarAction":          {"menu.Scope == action.Scope", "a.navigationMenuValid(plan)", "enabledSidebarMenuItem(menu.Items, action.Target)", "plan.requests[action.Target]", "sidebarFrameRow(frame, action.SidebarTarget)", "quick.view.Key == action.Target"},
				"sidebarFrameRow":               {"target.Index < 0", "target.Index >= len(frame.sidebarRows)", "target.Row == sidebarRowKey(row)"},
				"navigationMenuValid":           {"a.current() != plan.owner", "plan.owner.commandEpoch != plan.epoch", "plan.owner.current() != plan.page", "plan.page.commandInstance != plan.pageInstance", "plan.primary.commandInstance != plan.primaryInstance", "a.navigationMenuToken(plan.owner) == plan.token"},
				"renderNavigationMenu":          {"a.navigationMenuValid(plan)", "frame.model.Values().Sidebar.Menu", "action.Token != plan.token", "plan.requests[action.Target]", "a.ExecuteUICommand(request)"},
				"sidebarReferenceReadCurrent":   {"a.commandRun() != read.run", "!a.foregroundPage(read.owner, read.page)", "read.focus != a.navigationFocus()", "read.owner.commandEpoch != read.epoch", "read.page.commandInstance != read.instance", "read.page.repo != read.repository", "read.page.referenceJob.Seq != read.generation", "key == read.key"},
				"installSidebarReferenceRead":   {"!a.sidebarReferenceReadCurrent(read)", "read.page.referenceJob.Seq == read.generation", "read.page.scopeRefs = maps.Clone(visible)"},
				"maintainSidebarReferenceReads": {"owner.current().referenceKey != key", "owner.current().referenceJob.Stop()", "a.configuredExecutionForLocation", "a.newExecutionBinding(executor)", "preparationErr := resources.err", "resources.binding == nil", "resources.err = nil", "a.runTask(nil, nil, &p.referenceJob", "a.installSidebarReferenceRead(read, nil, preparationErr)", "a.installSidebarReferenceRead(read, visible, err)", "read.generation = p.referenceJob.Seq"},
			}
			// Configuration resolution is a closed, pure key helper; the maintainer
			// must call it before deciding a replacement target is still loading.
			if fn.Name.Name == "maintainSidebarReferenceReads" {
				required[fn.Name.Name] = slices.DeleteFunc(required[fn.Name.Name], func(s string) bool { return s == "a.configuredExecutionForLocation" })
				if strings.Index(body, "a.sidebarReferenceKey(owner)") > strings.Index(body, "if p.historyJob.Busy") || strings.Contains(body, ".OnResult =") {
					issue("derived read loses early invalidation or final failure port")
				}
			}
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(body, guard) {
					issue("original target or derived read guard missing")
				}
			}
			if port {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"active", "activeTask", "taskExecutor", "taskBinding", "taskSourceID", "invokeCommand", "ExecuteUICommand", "userOperation"}, id.Name) {
						issue("derived read borrows user execution")
					}
					return true
				})
			}
			derivedHost := host && slices.Contains([]string{"prepareNavigatorPresentation", "prepareSidebarPresentation", "captureSidebarComponentReading", "captureFilePickerReading"}, fn.Name.Name)
			if derivedHost || navigatorSource && fn.Name.Name == "refreshNavigatorSource" {
				writes := map[string][]string{"prepareNavigatorPresentation": {"n.source", "n.commits", "n.results", "n.sourceHead", "n.sourceIncludesCommits", "n.total", "n.row", "n.lastQuery", "n.lastCategory", "n.position", "n.readingVersion", "n.revealIndex", "n.revealSerial"}, "refreshNavigatorSource": {"n.source", "n.commits", "n.results", "n.sourceIncludesCommits", "n.dirty"}, "prepareSidebarPresentation": {"owner.current().sidebarRows", "owner.current().sideCursor"}, "captureSidebarComponentReading": {"owner.current().sidePosition"}, "captureFilePickerReading": {"v.position"}}
				calls := map[string][]string{"prepareNavigatorPresentation": {"a.refreshNavigatorSource", "next.refresh"}, "refreshNavigatorSource": {"strings.TrimSpace", "strings.HasPrefix", "a.collectNavigatorSources"}, "prepareSidebarPresentation": {"sidebarCursorIndex", "owner.current", "owner.current().sidebar.Cursor"}, "captureSidebarComponentReading": {"owner.current", "a.navigationUI.SidebarReading", "a.sidebarScene", "validNavigationReading"}, "captureFilePickerReading": {"a.navigationUI.FilePickerReading", "a.filePickerScene", "validNavigationReading"}}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.FuncLit, *ast.IncDecStmt:
						issue("derived projection captures or writes hidden authority")
					case *ast.CallExpr:
						if !slices.Contains(calls[fn.Name.Name], nodePublicationText(x.Fun)) {
							issue("derived projection calls unbounded helper")
						}
					}
					if a, ok := n.(*ast.AssignStmt); ok {
						for _, lhs := range a.Lhs {
							if _, plain := lhs.(*ast.Ident); !plain && !slices.Contains(writes[fn.Name.Name], nodePublicationText(lhs)) {
								issue("derived projection writes business state")
							}
						}
					}
					return true
				})
			}
			if host && slices.Contains([]string{"sidebar", "renderSidebar", "paletteView", "versionFilesView"}, fn.Name.Name) {
				releaseCalls, closedRelease := 0, 0
				for _, stmt := range fn.Body.List {
					if cond, ok := stmt.(*ast.IfStmt); ok && nodePublicationText(cond.Cond) == "!a.palette" {
						ast.Inspect(cond.Body, func(n ast.Node) bool {
							if c, ok := n.(*ast.CallExpr); ok && nodePublicationText(c.Fun) == "a.navigationUI.Release" {
								closedRelease++
							}
							return true
						})
					}
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.FuncLit:
						issue("assembly captures business closure")
					case *ast.CallExpr:
						name := nodePublicationText(x.Fun)
						if name == "a.navigationUI.Release" {
							releaseCalls++
						}
						if !slices.Contains([]string{"navigationui.New", "a.renderSidebar", "a.prepareNavigatorPresentation", "a.prepareSidebarPresentation", "a.navigatorScene", "a.navigationUI.Release", "a.navigatorProjection", "a.sidebarProjection", "a.navigationUI.Navigator", "a.navigationUI.Sidebar", "a.bindSidebarCommands", "a.filePickerProjection", "a.navigationUI.FilePicker", "a.consumeFilePickerReport", "a.consumeNavigatorReport", "a.consumeSidebarReport", "err.Error"}, name) {
							issue("assembly executes unbounded helper")
						}
					case *ast.AssignStmt:
						if x.Tok != token.DEFINE {
							for _, lhs := range x.Lhs {
								if !slices.Contains([]string{"a.navigationUI", "a.navigationSidebarScene", "a.navigationNavigatorScene", "a.navigationFilePickerScene", "a.error"}, nodePublicationText(lhs)) {
									issue("assembly writes business state")
								}
							}
						}
					}
					return true
				})
				if releaseCalls != closedRelease {
					issue("assembly releases live native frame")
				}
			}
			continue
		}
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("UI retains global authority")
		}
		if fn != nil && fn.Name.IsExported() {
			contracts := map[string][2][]string{"New": {{"Values", "[]Icon", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Icon": {{"string"}, {"Icon"}}, "Text": {{"string"}, {"string"}}, "SidebarInfo": {{}, {"Sidebar", "int"}}, "SidebarRow": {{"int"}, {"SidebarRow"}}, "Style": {{}, {"Style"}}, "SidebarRows": {{}, {"SidebarRows"}}, "WithSidebarRows": {{"SidebarRows"}, {"Snapshot"}}}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Sidebar": {{"*ui.Context", "navigationview.Snapshot", "navigationcommand.Sidebar"}, {"Report"}}, "FilePicker": {{"*ui.Context", "navigationview.Snapshot"}, {"Report"}}, "FilePickerReading": {{"string"}, {"Report", "bool"}}, "Navigator": {{"*ui.Context", "navigationview.Snapshot"}, {"Report"}}, "Release": {{"string"}, {}}, "SidebarFocus": {{"*ui.Context", "string"}, {"bool"}}, "SidebarReading": {{"string"}, {"Report", "bool"}}, "Menu": {{"*ui.Menu", "[]navigationview.MenuItem", "Action"}, {"[]Action"}}}
			}
			contract, ok := contracts[fn.Name.Name]
			if !ok || !closedRendererAPI(fn, aliases, contract) || (model && !navigationSnapshotRead(fn)) {
				issue("API permits hidden authority")
			}
		}
		listAny := map[*ast.Ident]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if a, ok := n.(*ast.AssignStmt); ok && view && len(a.Lhs) == 1 && nodePublicationText(a.Lhs[0]) == "p.list.Key" {
				valid := false
				if len(a.Rhs) == 1 {
					if lit, ok := a.Rhs[0].(*ast.FuncLit); ok {
						body := nodePublicationText(lit.Body)
						valid = body == "{\n\treturn s.Scene + \":\" + frame.SidebarRow(i).Key\n}" || body == "{\n\treturn n.Scene + \":\" + n.Rows[i].ID\n}"
						valid = valid || body == "{\n\treturn f.Scene + \":\" + f.Rows[i].Path\n}"
						if valid {
							ast.Inspect(lit.Type.Results, func(n ast.Node) bool {
								if id, ok := n.(*ast.Ident); ok && id.Name == "any" {
									listAny[id] = true
								}
								return true
							})
						}
					}
				}
				if !valid {
					issue("native list key captures authority")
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
				if x.Name == "any" && !listAny[x] || slices.Contains([]string{"error", "App", "session", "page", "prefs", "Store", "Repo", "Binding", "UICommandRequest"}, x.Name) {
					issue("UI retains business owner")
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
				if model && x.Name.Name == "SidebarRows" {
					fields, ok := x.Type.(*ast.StructType)
					if !ok || len(fields.Fields.List) != 1 || len(fields.Fields.List[0].Names) != 1 || fields.Fields.List[0].Names[0].Name != "rows" || settingsType(fields.Fields.List[0].Type, aliases) != "[]SidebarRow" {
						issue("sidebar row storage must be private")
					}
				}
				if model && x.Name.Name == "SidebarSlot" && nodePublicationText(x.Type) != "int" {
					issue("projection or report leaks authority field")
				}
				if fields, ok := x.Type.(*ast.StructType); ok {
					for _, field := range fields.Fields.List {
						text := settingsType(field.Type, aliases)
						allowed := slices.Contains([]string{"string", "bool", "int", "uint8", "uint64", "ui.Color"}, text)
						if model {
							allowed = allowed || slices.Contains([]string{"ActionKind", "Sidebar", "Navigator", "FilePicker", "Style", "Reading", "stdwidgets.ListPosition", "[]MenuItem", "[]Choice", "[]SidebarRow", "[]Candidate", "[]FileRow", "[]string", "[]int"}, text)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Icon" && name.Name == "Image" && text == "*ui.SVG" || x.Name.Name == "Snapshot" && !name.IsExported() && map[string]string{"values": "Values", "icons": "[]Icon", "labels": "map[string]string"}[name.Name] == text
								allowed = allowed || x.Name.Name == "QuickAction" && name.Name == "Slot" && text == "SidebarSlot" ||
									x.Name.Name == "Sidebar" && name.Name == "FontSize" && text == "float32"
							}
							// These records are read by value. Never allow mutable slices here.
							if x.Name.Name == "SidebarRow" {
								allowed = slices.Contains([]string{"string", "int", "bool"}, text) || text == "[SidebarSlotCount]SidebarMarker" && len(field.Names) == 1 && field.Names[0].Name == "Markers"
							}
							if x.Name.Name == "Style" {
								allowed = text == "ui.Color" || text == "bool"
							}
							if x.Name.Name == "SidebarMarker" {
								allowed = text == "string"
							}
						} else {
							allowed = allowed || slices.Contains([]string{"navigationview.ActionKind", "navigationview.Reading", "[]Action", "[]Input"}, text)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Input" && name.Name == "Element" && text == "ui.Element" || x.Name.Name == "Action" && name.Name == "SidebarTarget" && text == "navigationcommand.Target"
								if !name.IsExported() {
									fields := map[string]map[string]string{"Runtime": {"sidebar": "nativePane", "navigator": "nativePane", "filePicker": "nativePane"}, "nativePane": {"frame": "navigationview.Snapshot", "list": "ui.ListState", "anchor": "stdwidgets.ListAnchor", "report": "Report", "focus": "viewui.FocusGroup"}}
									allowed = allowed || fields[x.Name.Name][name.Name] == text
								}
							}
						}
						if !allowed {
							issue("projection or report leaks authority field")
						}
					}
				}
			case *ast.StarExpr:
				text := settingsType(x.X, aliases)
				if !(model && text == "ui.SVG" || view && slices.Contains([]string{"Runtime", "nativePane", "ui.Context", "ui.Menu"}, text)) {
					issue("UI exposes writable pointer")
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
					allowed := []string{"Color", "SVG", "ListPosition"}
					if view {
						allowed = []string{"Box", "ButtonBase", "Center", "Color", "Column", "Context", "DialogBase", "Element", "End", "Icon", "InputEvent", "InputKeyDown", "InputPointerMove", "InputPointerDown", "Cmd", "Shift", "KeyK", "Key", "KeyDown", "KeyEnter", "KeyEscape", "KeyLeft", "KeyRight", "KeyUp", "List", "ListState", "Menu", "MenuButton", "RGBA", "RichText", "RoleButton", "RoleImage", "Row", "Span", "Start", "Text"}
						if rel == "internal/navigationui/file_picker.go" && fn != nil && fn.Name.Name == "FilePicker" {
							allowed = append(allowed, "Button", "PrimaryButton")
						}
						if rel == "internal/navigationui/navigator.go" && fn != nil {
							switch fn.Name.Name {
							case "Navigator":
								allowed = append(allowed, "Button", "InputText", "KeySlash")
							case "navigatorCategories":
								allowed = append(allowed, "Button", "Popover", "TextInput")
							}
						}
					}
					if !slices.Contains(allowed, x.Sel.Name) {
						issue("renderer uses unreviewed SDK entry")
					}
				}
				if view && (x.Sel.Name == "SidebarRows" || x.Sel.Name == "WithSidebarRows") {
					issue("renderer cannot replace sidebar rows")
				}
				if view && x.Sel.Name == "AutoFocus" {
					issue("renderer requests implicit focus")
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
				required = map[string][]string{"cloneMenu": {"items = slices.Clone(items)", "items[i].Children = cloneMenu(items[i].Children)"}, "cloneValues": {"s.Sorts = slices.Clone(s.Sorts)", "s.Modes = slices.Clone(s.Modes)", "s.Errors = slices.Clone(s.Errors)", "n.Categories = slices.Clone(n.Categories)", "f.Rows = slices.Clone(f.Rows)", "f.Rows[i].HeadMatches = slices.Clone(f.Rows[i].HeadMatches)", "f.Rows[i].TailMatches = slices.Clone(f.Rows[i].TailMatches)", "s.Rows = slices.Clone(s.Rows)", "n.Rows = slices.Clone(n.Rows)", "n.Rows[i].Highlight = slices.Clone(n.Rows[i].Highlight)", "n.Rows[i].Menu = cloneMenu(n.Rows[i].Menu)"}, "New": {"cloneValues(v)", "slices.Clone(icons)", "maps.Clone(labels)"}, "Values": {"return cloneValues(s.values)"}}
			} else {
				required = map[string][]string{"Sidebar": {"c.Key(s.Scene)", "c.Key(item.NativeKey)", "p.focus.Bind", "commands.QuickActions(target)"}, "sidebarMenu": {"p.sidebarMenuScope", "scope != fresh.Scope", "choice.SidebarTarget"}, "Navigator": {"c.Key(n.Scene)", "c.Key(candidate.Key)", "p.composing"}, "mount": {"p.scene != scene", "p.version != reading.Version", "p.anchor.Restore(&p.list, reading.Position)", "reveal != p.revealSerial"}, "Release": {"r.sidebar.scene == scene", "r.navigator.scene == scene", "r.filePicker.scene == scene"}, "SidebarReading": {"r.sidebar.scene != scene", "r.sidebar.anchor.Position()"}, "FilePickerReading": {"r.filePicker.scene != scene", "r.filePicker.anchor.Position()"}, "FilePicker": {"c.Key(f.Scene)", "c.Key(item.Key)", "p.focus.Bind", "p.composing", "p.submitRole"}, "SidebarFocus": {"r.sidebar.scene == scene", "r.sidebar.list.Focus(c)"}, "choice": {"ui.MenuButton(c.Key(key)"}}
			}
			for _, text := range required[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), text) {
					issue("projection clone or native identity missing")
				}
			}
		}
	}
}

// The sole Core-side FocusGroup consumes native table focus. Compile-time typing
// and its exact construction prevent confusing this Bind with update Scope.Bind.
func navigationNativeFocusBind(rel string, fn *ast.FuncDecl, selector *ast.SelectorExpr) bool {
	if rel != "internal/app/view.go" || fn.Name.Name != "historyView" || nodePublicationText(selector) != "referenceFocus.Bind" {
		return false
	}
	definitions, calls := 0, 0
	valid := true
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if a, ok := n.(*ast.AssignStmt); ok {
			for _, lhs := range a.Lhs {
				if nodePublicationText(lhs) != "referenceFocus" {
					continue
				}
				definitions++
				constructed := false
				if a.Tok == token.DEFINE && len(a.Lhs) == 1 && len(a.Rhs) == 1 {
					if c, ok := a.Rhs[0].(*ast.CallExpr); ok && nodePublicationText(c.Fun) == "ui.Local" && len(c.Args) == 3 && nodePublicationText(c.Args[0]) == "c.Root()" && nodePublicationText(c.Args[1]) == `"history-reference-focus"` {
						if f, ok := c.Args[2].(*ast.FuncLit); ok && len(f.Body.List) == 1 && f.Type.Params.NumFields() == 0 && f.Type.Results.NumFields() == 1 && nodePublicationText(f.Type.Results.List[0].Type) == "viewui.FocusGroup" {
							if ret, ok := f.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 && nodePublicationText(ret.Results[0]) == "viewui.FocusGroup{}" {
								constructed = true
							}
						}
					}
				}
				valid = valid && constructed
			}
		}
		if c, ok := n.(*ast.CallExpr); ok && c.Fun == selector {
			calls++
			valid = valid && nodePublicationText(c) == `referenceFocus.Bind(c, table, "table", true)`
		}
		return true
	})
	return valid && definitions == 1 && calls == 1
}
