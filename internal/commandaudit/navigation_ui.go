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
	navigationProjectionSource(r, rel, file)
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
						allowed = rel == "internal/app/workspace_frame.go" && fn.Name.Name == "beginWorkspaceFrame"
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
	host := slices.Contains([]string{"internal/app/navigation_host.go", "internal/app/navigation_components.go", "internal/app/sidebar_list.go", "internal/app/versions_host.go"}, rel)
	navigatorSource := rel == "internal/app/navigator_sources.go"
	port := rel == "internal/app/sidebar_reference_read.go" || rel == "internal/feature/sidebar/membership.go"
	menu := slices.Contains([]string{"internal/app/navigation_menus.go", "internal/feature/sidebar/opening.go", "internal/feature/sidebar/events.go", "internal/app/sidebar_command_port.go"}, rel)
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
		allowed := []string{"maps", "math", "slices", "github.com/egoist/mygo/ui"}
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
				"consumeVersions": {"a.versions.Check(h, frame, report)", "a.versions.Order(h, frame, token, action)", "a.ExecuteUICommand(UICommandRequest", "token = a.versions.Token(h)"},

				"navigatorFrameValid":           {"a.commandRun() != frame.run", "a.navigatorScene() != frame.scene", "a.navigator.Context() != frame.owner", "frame.owner.commandEpoch != frame.epoch", "frame.page.commandInstance != frame.pageInstance"},
				"Matches":                       {"c.FromMenu() && c.Scope != \"\" && menu.Scope == c.Scope && valid() && EnabledItem(menu.Items, c.Target)"},
				"Quick":                         {"c.Kind == navigationview.SidebarQuick && c.Source == \"button\"", "!row.Header && !row.Folder", "quick.View.Key == c.Target"},
				"Describe":                      {"opening.Frame, target, opening.MenuToken, opening.Admission, opening.Sequence, items", "resolve()"},
				"Interpret":                     {"e.Scene != scene || e.Token != token", "e.Source != \"button\" && e.Source != \"menu\" && e.Source != \"shortcut\" && e.Source != \"internal\"", "step.Input.Target, step.Input.Direction, step.Input.ProjectionToken = e.Target, e.Direction, expected", "step.Input.Tree, step.Input.Expanded, step.Input.ProjectionToken = \"sidebar\", cmdexec.Bool(e.Enabled), expected"},
				"Continue":                      {"s.continues && status == \"completed\""},
				"AcceptPosition":                {"pos.Row < 0", "math.IsNaN(pos.Offset)", "math.IsInf(pos.Offset, 0)", "r.Version == current && pos.Offset >= 0"},
				"consumeNavigatorReport":        {"a.navigatorToken() != expected", "action.Scene != frame.scene", "action.Token != frame.token", "frame.candidates[action.Target]", "a.navigationMenuValid(plan)", "plan.requests[action.Target]", "sequence.Interpret(", "n.ResolveSubmit(sequence, &v, frame.candidates, candidate, ok)", "a.executeNavigator(candidate)", "a.invokeCommand(step.ID, action.Source, step.Input)", "expected = a.navigatorToken()"},
				"sidebarFrameValid":             {"a.current() == owner", "owner.commandEpoch == frame.epoch", "frame.page.commandInstance == frame.pageInstance", "owner.current() == frame.page", "a.commandRun() == frame.run", "a.sidebarScene(owner) == frame.scene"},
				"consumeSidebarReport":          {"!a.sidebarFrameValid(frame)", "a.sidebarProjectionToken(owner) != expected", "report.Scene != frame.scene", "event.Interpret(frame.scene, frame.token, expected)", "args.Repository, args.Page = a.repositoryCommandKey(owner), frame.page.ID()", "a.invokeCommand(step.ID, action.Source, args)", "Source: action.Source", "Scene: action.Scene", "Token: action.Token", "!step.Continue(result.Status)", "expected = a.sidebarProjectionToken(owner)", "sidebar.AcceptPosition(report.Reading, frame.page.sideReading.Version())", "a.resolveSidebarAction(frame, action)", "a.ExecuteUICommand(request)"},
				"describeSidebarMenu":           {"!a.sidebarFrameValid(frame)", "a.sidebarProjectionToken(frame.owner) != frame.token", "sidebarFrameRow(frame, target)", "a.commands.Admission()", "frame.page.primaryJob.Seq", "m.Describe(opener, target, frame.model,"},
				"resolveSidebarAction":          {"choice.FromMenu()", "choice.Matches(menu,", "a.navigationMenuValid(plan)", "plan.requests[action.Target]", "choice.Quick(", "sidebarFrameRow(frame, action.SidebarTarget)", "a.sidebarQuickActions(frame.owner, row)", "page.Needs(quick.Command, quick.Args.Page, quick.Args.Kind, quick.Args.Panel)", "quick.Args.Page = frame.page.ID()"},
				"sidebarFrameRow":               {"target.Index < 0", "target.Index >= frame.sidebarRows.Len()", "target.Row == sidebar.RowKey(row)", "frame.sidebarRows.At(target.Index)"},
				"navigationMenuValid":           {"a.current() != plan.owner", "plan.owner.commandEpoch != plan.epoch", "plan.owner.current() != plan.page", "plan.page.commandInstance != plan.pageInstance", "plan.primary.commandInstance != plan.primaryInstance", "a.navigationMenuToken(plan.owner) == plan.token"},
				"renderNavigationMenu":          {"a.navigationMenuValid(plan)", "frame.model.Values().Sidebar.Menu", "action.Token != plan.token", "plan.requests[action.Target]", "a.ExecuteUICommand(request)"},
				"sidebarReferenceReadCurrent":   {"a.commandRun() != read.run", "!a.foregroundPage(read.owner, read.page)", "read.focus != a.navigationFocus()", "read.owner.commandEpoch != read.epoch", "read.page.commandInstance != read.instance", "read.page.repo != read.repository", "read.page.referenceJob.Seq != read.generation", "!read.page.membership.Reading(read.key, read.generation)", "key == read.key"},
				"installSidebarReferenceRead":   {"!a.sidebarReferenceReadCurrent(read)", "read.page.referenceJob.Seq == read.generation", "read.page.membership = read.page.membership.Delivered(read.generation, visible, err)", "read.page.membership.Invalidated()"},
				"maintainSidebarReferenceReads": {"a.sidebarReferenceKey(owner)", "page.membership.Leave(owner == a.current() && page == owner.current(), page.referenceJob.Busy)", "owner.current().sidebar.WantsReferences(a.closing, owner == a.current(), p != nil)", "p.membership.Plan(key, p.restorePending(), p.primaryJob.Busy, a.win != nil || a.uiPost != nil)", "if plan.Reset", "if !plan.Start", "p.membership = sidebar.StartMembership(key, read.generation)", "owner.current().stopReferenceRead()", "a.newExecutionBinding(executor)", "preparationErr := resources.err", "resources.binding == nil", "resources.err = nil", "a.runTask(nil, nil, p.referenceReadSlot()", "a.installSidebarReferenceRead(read, nil, preparationErr)", "a.installSidebarReferenceRead(read, visible, err)", "read.generation = p.referenceJob.Seq"},
			}
			if rel == "internal/feature/sidebar/membership.go" {
				required = map[string][]string{
					"ReferenceTarget": {"owner == none", "p := current(owner)", "p == absent || !history(p)"},
					"ReferenceKey":    {"run, identity, location, FullScope(q), refs, executor, errorKey"},
					"Plan":            {"reset := restoring || m.Key() != \"\" && m.Key() != key", "!loading && !restoring && key != m.Key() && window"},
					"WantsReferences": {"!closing && foreground && s.Scope() == References && history"},
				}
			}
			if rel == "internal/app/sidebar_reference_read.go" {
				required["sidebarReferenceKey"] = []string{"a.configuredExecutionForLocation(p.repo.Location())", "p.timeline.Query()", "sidebar.ReferenceKey(a.commandRun(), identity, p.repo.Location(), query, owner.refs, executor, err)"}
			}
			// Configuration resolution is a closed, pure key helper; the maintainer
			// must call it before deciding a replacement target is still loading.
			if fn.Name.Name == "maintainSidebarReferenceReads" {
				if strings.Index(body, "a.sidebarReferenceKey(owner)") > strings.Index(body, "p.membership.Plan(") || strings.Index(body, "if plan.Reset") > strings.Index(body, "if !plan.Start") || strings.Contains(body, ".OnResult =") || strings.Contains(body, ".Observe(") || strings.Contains(body, ".AlsoObserve(") {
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
			derivedHost := host && slices.Contains([]string{"prepareNavigatorPresentation", "prepareSidebarPresentation", "captureSidebarComponentReading"}, fn.Name.Name)
			if derivedHost || navigatorSource && fn.Name.Name == "navigationSource" {
				writes := map[string][]string{
					"prepareNavigatorPresentation":   {"a.navigator"},
					"prepareSidebarPresentation":     {"owner.current().sidebarRows", "owner.current().sideReading"},
					"captureSidebarComponentReading": {"owner.current().sideReading"},
				}
				calls := map[string][]string{
					"prepareNavigatorPresentation":   {"a.navigator.Presentation", "navigatorContext", "a.navigator.Context", "english.Text"},
					"navigationSource":               {"a.collectNavigatorSources"},
					"prepareSidebarPresentation":     {"rows.CursorIndex", "owner.current", "owner.current().sidebar.Cursor", "owner.current().sideReading.Showing"},
					"captureSidebarComponentReading": {"owner.current", "a.navigationUI.SidebarReading", "a.sidebarScene", "reading.Reading.Valid", "owner.current().sideReading.Version", "owner.current().sideReading.At"},
				}
				beforeAfter := map[string]string{
					"prepareNavigatorPresentation":   "a.navigator.Presentation(navigatorContext(a.navigator.Context()), english.Text([]string{a.prefs.Language}), a.navigationSource)",
					"prepareSidebarPresentation":     "owner.current().sideReading.Showing(rows.CursorIndex(owner.current().sidebar.Cursor()))",
					"captureSidebarComponentReading": "owner.current().sideReading.At(reading.Reading.Position)",
				}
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
						for i, lhs := range a.Lhs {
							if _, plain := lhs.(*ast.Ident); plain {
								continue
							}
							want := beforeAfter[fn.Name.Name]
							if nodePublicationText(lhs) == "owner.current().sidebarRows" {
								want = "rows"
							}
							if !slices.Contains(writes[fn.Name.Name], nodePublicationText(lhs)) || len(a.Rhs) != len(a.Lhs) || nodePublicationText(a.Rhs[i]) != want {
								issue("derived projection writes business state")
							}
						}
					}
					return true
				})
			}
			if host && fn.Name.Name == "ensureNavigationUI" {
				const init = "{ if a.navigationUI == nil { a.navigationUI = navigationui.New() } }"
				if rel != "internal/app/navigation_components.go" || strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") != init {
					issue("mount executes outside initialization")
				}
			}
			if host && slices.Contains([]string{"sidebar", "renderSidebar", "paletteView", "versionsView"}, fn.Name.Name) {
				releaseCalls, closedRelease := 0, 0
				for _, stmt := range fn.Body.List {
					if cond, ok := stmt.(*ast.IfStmt); ok && nodePublicationText(cond.Cond) == "!a.navigator.Open()" {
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
						if !slices.Contains([]string{"a.ensureNavigationUI", "a.renderSidebar", "a.prepareNavigatorPresentation", "a.prepareSidebarPresentation", "a.navigatorScene", "a.navigationUI.Release", "a.navigatorProjection", "a.sidebarProjection", "a.navigationUI.Navigator", "a.navigationUI.Sidebar", "a.bindSidebarCommands", "a.versions.State.Open", "a.navigator.Open", "a.versionsFrame", "frame.Values", "a.navigationUI.FilePicker", "a.consumeVersions", "a.consumeNavigatorReport", "a.consumeSidebarReport", "a.reportError", "err.Error"}, name) {
							issue("assembly executes unbounded helper")
						}
					case *ast.AssignStmt:
						if x.Tok != token.DEFINE {
							for _, lhs := range x.Lhs {
								if !slices.Contains([]string{"a.navigationSidebarScene", "a.navigationNavigatorScene", "a.navigationFilePickerScene"}, nodePublicationText(lhs)) {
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
			contracts := map[string][2][]string{"New": {{"Values", "[]Icon", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Icon": {{"string"}, {"Icon"}}, "Text": {{"string"}, {"string"}}, "SidebarInfo": {{}, {"Sidebar", "int"}}, "SidebarRow": {{"int"}, {"SidebarRow"}}, "Style": {{}, {"Style"}}, "SidebarRows": {{}, {"SidebarRows"}}, "WithSidebarRows": {{"SidebarRows"}, {"Snapshot"}}, "Valid": {{"uint64"}, {"bool"}}}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Sidebar": {{"*ui.Context", "navigationview.Snapshot", "navigationcommand.Sidebar"}, {"Report"}}, "FilePicker": {{"*ui.Context", "navigationview.Snapshot"}, {"Report"}}, "FilePickerReading": {{"string"}, {"Report", "bool"}}, "Navigator": {{"*ui.Context", "navigationview.Snapshot"}, {"Report"}}, "Release": {{"string"}, {}}, "SidebarFocus": {{"*ui.Context", "string"}, {"bool"}}, "SidebarReading": {{"string"}, {"Report", "bool"}}, "Menu": {{"*ui.Menu", "[]navigationview.MenuItem", "Action"}, {"[]Action"}}}
			}
			contract, ok := contracts[fn.Name.Name]
			readingCheck := fn.Name.Name == "Valid" && fn.Recv != nil && nodePublicationText(fn.Recv.List[0].Type) == "Reading"
			if !ok || !closedRendererAPI(fn, aliases, contract) || (model && !readingCheck && !navigationSnapshotRead(fn)) {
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

// Rebuilding a ranking may select an effective row. Presentation must put
// back the requested identity. Neither phase can write through the captured
// source or a previous row, even through a nested field.
func navigationProjectionSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/feature/navigator/") {
		return
	}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		name := fn.Name.Name
		issue := func() {
			r.Violations = append(r.Violations, "navigation derived projection writes business state: "+rel+":"+name)
		}
		switch name {
		case "Interpret", "ResolveSubmit":
			if rel == "internal/feature/navigator/events.go" {
				required := map[string][]string{
					"Interpret":     {`action.Source != "button" && action.Source != "shortcut" && action.Source != "menu" && action.Source != "internal" && action.Source != "palette"`, "action.Target == selected", "ProjectionToken: expected", "r.input = true", "r.selection = true"},
					"ResolveSubmit": {"target := v.Selected", "sequence.input || sequence.selection", "target = n.Row()", "sequence.input && target >= 0 && target < n.Count()", "return n.Candidate(target), true", "target >= 0 && target < len(v.Rows)", "offered[v.Rows[target].ID]"},
				}
				for _, guard := range required[name] {
					if !strings.Contains(nodePublicationText(fn.Body), guard) {
						r.Violations = append(r.Violations, "navigation missing original candidate guard: "+rel+" "+guard)
					}
				}
			}
		case "Presentation":
			expected := "{ if !n.open { return n.withoutSource() } selected := n.selectedID n = n.Capture(load).Refresh(context, text) n.selectedID = selected return n }"
			if strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") != expected {
				issue()
			}
		case "Capture", "Refresh", "WithSource", "withoutSource":
			allowed := map[string][]string{
				"Refresh":       {"n.sourceHead", "n.results", "n.total", "n.position", "n.readingVersion", "n.lastQuery", "n.lastCategory", "n.row", "n.revealSerial", "n.revealIndex", "n.selectedID"},
				"WithSource":    {"n.source", "n.commits", "n.sourceIncludesCommits", "n.dirty", "n.results"},
				"withoutSource": {"n.source", "n.results", "n.sourceHead", "n.commits", "n.sourceIncludesCommits"},
			}
			check := func(lhs ast.Expr) {
				if _, plain := ast.Unparen(lhs).(*ast.Ident); !plain && !slices.Contains(allowed[name], nodePublicationText(lhs)) {
					issue()
				}
			}
			ast.Inspect(fn.Body, func(item ast.Node) bool {
				switch x := item.(type) {
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						check(lhs)
					}
				case *ast.IncDecStmt:
					check(x.X)
				case *ast.GoStmt, *ast.FuncLit:
					issue()
				case *ast.CallExpr:
					if !slices.Contains([]string{"strings.TrimSpace", "strings.HasPrefix", "n.WithSource", "load", "len", "rankCandidates", "n.addVersionFilesCandidate"}, nodePublicationText(x.Fun)) {
						issue()
					}
				}
				return true
			})
		}
	}
}
