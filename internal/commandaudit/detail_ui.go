package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func detailUISource(r *Report, rel string, file *ast.File) {
	view, renderer := strings.HasPrefix(rel, "internal/detailview/"), strings.HasPrefix(rel, "internal/detailui/")
	if !view && !renderer {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "detail UI "+reason+": "+rel) }
	imports := map[string]string{}
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		imports[path[strings.LastIndex(path, "/")+1:]] = path
		allowed := []string{"github.com/egoist/mygo/ui"}
		if view {
			// viewui supplies only the Avatars value here.
			allowed = append(allowed, "slices", "xggit/internal/viewui")
		} else {
			allowed = append(allowed, "xggit/internal/detailview", "xggit/internal/viewui")
		}
		if imp.Name != nil || !slices.Contains(allowed, path) {
			issue("imports writable owner or executor")
		}
	}
	api := map[string][2][]string{}
	fields := map[string]map[string]string{}
	if renderer {
		api = map[string][2][]string{
			"New": {{}, {"*Runtime"}}, "Begin": {{"*ui.Context"}, {"Slots"}}, "Release": {{"[]string"}, {}}, "Reading": {{"string"}, {"Pose", "bool"}}, "Source": {{"string"}, {"Source"}}, "Read": {{}, {"Pose", "bool"}},
			"RenderWorkspace": {{"*ui.Context", "detailview.Workspace"}, {"Slots", "Report"}}, "RenderDetail": {{"*ui.Context", "detailview.Snapshot"}, {"Slots", "Report"}},
		}
		fields = map[string]map[string]string{
			"Slots":   {"Header": "ui.Element", "Content": "ui.Element", "History": "ui.Element", "Detail": "ui.Element", "Files": "ui.Element", "Body": "ui.Element", "Comments": "ui.Element"},
			"Runtime": {"info": "map[string]*nativeInfo", "opening": "map[string]detailview.Snapshot"}, "nativeInfo": {"scroll": "ui.ScrollState"}, "Report": {"Actions": "[]Action"}, "Source": {"runtime": "*Runtime"},
		}
	} else {
		api = map[string][2][]string{
			"New": {{"Values", "[]Choice", "[]MenuItem", "[]Parent", "[]Icon", "[]Label"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "ReportTarget": {{}, {"ReportTarget"}}, "Choices": {{"string"}, {"[]Control"}}, "Menu": {{"string"}, {"[]MenuItem"}}, "Parents": {{}, {"[]Parent"}}, "Icon": {{"string"}, {"*ui.SVG"}}, "Text": {{"string"}, {"string"}},
		}
		fields = map[string]map[string]string{
			"Icon": {"SVG": "*ui.SVG"}, "Choice": {"Control": "Control"}, "MenuItem": {"Control": "Control"}, "Workspace": {"MarkLayers": "[]int"}, "Values": {"Avatars": "viewui.Avatars", "CommitInfo": "CommitInfo", "Reading": "Reading", "ParentMenu": "Control", "Info": "Control", "Comments": "Control", "CopyHash": "Control", "CopyMessage": "Control", "Expand": "Control", "Swap": "Control", "Metadata": "Control", "Compared": "[2]ComparisonRow", "ComparedInfo": "[2]ComparisonInfo"},
			"ComparisonInfo": {"Parents": "[]string", "Info": "CommitInfo"},
			"IdentityLine":   {"Text": "[]ui.Span", "Date": "[]ui.Span"},
			"CommitInfo":     {"Compact": "[2]IdentityLine", "OID": "[]ui.Span", "Author": "[]ui.Span", "Committer": "[]ui.Span", "Message": "[]ui.Span"},
			"Snapshot":       {"values": "Values", "choices": "[]Choice", "menus": "[]MenuItem", "parents": "[]Parent", "icons": "[]Icon", "labels": "[]Label"},
		}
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
				guards = map[string][]string{"RenderDetail": {"p.version != v.ReadingVersion", "TrackScroll(&p.scroll)", "v.ReadingVersion", "if v.Disabled {\n\t\treport.Actions = nil"}, "Reading": {"Version: p.version"}, "menu": {"r.opening[key] = frame", "original.Menu(name)", "Token: scope.Token"}, "split": {"draft.token != token", "!stdwidgets.PointerHeld(c) && draft.pending", "Panel: panel"}}
			} else {
				guards = map[string][]string{"ReportTarget": {"Scene: s.values.Scene", "OID: s.values.OID", "InfoOpen: s.values.InfoOpen", "Disabled: s.values.Disabled"}, "Values": {"cloneValues(s.values)"}, "cloneValues": {"v.CommitInfo = v.CommitInfo.clone()", "item.Info.clone()", "slices.Clone(item.Parents)"}, "clone": {"slices.Clone(line.Text)", "slices.Clone(line.Date)", "slices.Clone(v.OID)", "slices.Clone(v.Author)", "slices.Clone(v.Committer)", "slices.Clone(v.Message)"}, "New": {"cloneValues(values)", "slices.Clone(choices)", "slices.Clone(menus)", "slices.Clone(parents)", "slices.Clone(icons)", "slices.Clone(labels)"}, "Choices": {"out := []Control{}", "out = append(out, item.Control)"}, "Menu": {"out := []MenuItem{}", "out = append(out, item)"}, "Parents": {"slices.Clone(s.parents)"}}
			}
			for _, guard := range guards[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					issue("native scope or detached value guard missing " + fn.Name.Name)
				}
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt, *ast.ChanType, *ast.InterfaceType:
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
						allowed := slices.Contains([]string{"string", "bool", "float32", "uint64", "ui.Color"}, typ) || fields[x.Name.Name][name.Name] == typ
						if view && x.Name.Name == "Snapshot" && name.IsExported() {
							allowed = false
						}
						if !allowed {
							issue("projection or report leaks authority")
						}
					}
				}
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); view && ok && imports[id.Name] == "xggit/internal/viewui" && x.Sel.Name != "Avatars" {
					issue("projection uses unreviewed view primitive")
				}
				if id, ok := x.X.(*ast.Ident); renderer && ok && imports[id.Name] == "xggit/internal/viewui" {
					fn, _ := decl.(*ast.FuncDecl)
					if fn == nil || !(fn.Name.Name == "RenderWorkspace" && x.Sel.Name == "PaintOutline" || slices.Contains([]string{"RenderDetail", "identity", "parentLinks"}, fn.Name.Name) && slices.Contains([]string{"CommitLinkColor", "Typeface", "ToolbarRow"}, x.Sel.Name)) {
						issue("unreviewed passive renderer capability")
					}
				}
				if renderer && slices.Contains([]string{"Bind", "Window", "Services", "Application", "Use", "Provide", "OpenURL", "ReadFile", "WriteFile", "WriteClipboard", "OnClick", "NewBuffer", "NewState", "NewDiffState"}, x.Sel.Name) {
					issue("executes outside semantic report")
				}
			}
			return true
		})
	}
}

func detailHostSource(r *Report, rel string, file *ast.File) {
	model := rel == "internal/feature/detail/info_reading.go" || rel == "internal/feature/detail/resize.go"
	if !application(rel) && !model {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "detail UI "+reason+": "+rel) }
	for _, imp := range file.Imports {
		if literal(imp.Path) == "xggit/internal/detailui" && (!model && !slices.Contains([]string{"internal/app/app.go", "internal/app/detail_host.go", "internal/app/workspace_layout.go"}, rel) || imp.Name != nil) {
			issue("native component import escapes assembly owners")
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "infoScroll" {
			issue("Core owns native info scroll")
		}
		if field, ok := n.(*ast.Field); ok {
			typ := nodePublicationText(field.Type)
			if typ == "detailui.Slots" {
				issue("Core retains frame slots")
			}
		}
		return true
	})
	guards := map[string][]string{
		"detailFrameValid":         {"a.current() == f.owner", "f.owner.current() == f.page", "f.display == renderedDetailPage(f.page)", "f.guard.Matches(a.liveOpenPageGuard", "f.token == a.detailFrameToken"},
		"consumeDetailReport":      {"!a.detailFrameValid(f)", "shown := f.model.ReportTarget()", "!detail.AcceptReport(report, f.scene, f.token, shown)", "!detail.AcceptAction(action, report.Scene, f.token)", "f.requests[action.Key]", "a.ExecuteUICommand", "args, pageScoped, err := detail.ResizeControl(action, f.display == f.page, shown)", "if pageScoped", "args.Repository, args.Page = a.repositoryCommandKey(f.owner), f.page.ID()"},
		"AcceptReport":             {"return report.Token == token && (report.Scene == workspace || report.Scene == shown.Scene)"},
		"AcceptAction":             {`return action.Scene == scene && action.Token == token && (action.Source == "button" || action.Source == "menu")`},
		"ResizeControl":            {`action.Source != "button"`, `action.Panel != "history" && action.Panel != "files" && action.Panel != "commit-info"`, "!viewstate.ValidCoordinate(float64(action.Size))", "action.Size < 100", "action.Size > 10000", `if action.Panel == "commit-info"`, `!shown.InfoOpen || shown.Disabled || shown.OID == "" || !current`, "return args, true, nil", "return args, false, nil"},
		"AcceptInfo":               {"pose.Ready", "pose.Version == version", "pose.Scene == scene", "pose.DocumentID == document", "pose.DocumentID == current()", "viewstate.ValidCoordinate(float64(pose.X))", "viewstate.ValidCoordinate(float64(pose.Y))"},
		"infoReadingValue":         {"p.infoSource.owner == p", "detail.AcceptInfo(pose, p.infoReadingVersion, p.infoSource.scene, p.infoSource.document,", "p.comparison().InfoDocument()", "p.info.InfoReading()"},
		"archiveDisplayedInfoPose": {"p.infoSource.owner != p", "p.infoReadingVersion != display.infoReadingVersion", "detail.AcceptInfo(pose, display.infoReadingVersion, p.infoSource.scene, p.infoSource.document,", "display.comparison().InfoDocument()", "display.info = display.info.At(pose.X, pose.Y)"},
		"detailView":               {"p.archiveDisplayedInfoPose(p.detail.shown)", "a.projectDetail", "a.detailUI.RenderDetail", "slots.Files.Children", "slots.Body.Children"},
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		for _, guard := range guards[fn.Name.Name] {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("source or lifecycle guard missing " + fn.Name.Name)
			}
		}
		if rel != "internal/app/detail_host.go" && rel != "internal/app/workspace_layout.go" {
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
				if id, ok := selector.X.(*ast.Ident); ok && slices.Contains([]string{"slots", "body"}, id.Name) && slices.Contains([]string{"Header", "Content", "History", "Detail", "Files", "Body", "Comments"}, selector.Sel.Name) {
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
				if strings.HasPrefix(fn.Name.Name, "project") && slices.Contains([]string{"a.ExecuteUICommand", "a.invokeCommand", "a.runTask", "a.persistPrefs"}, name) {
					issue("projection executes business")
				}
				if fn.Name.Name == "workspace" || fn.Name.Name == "detailView" {
					if strings.HasSuffix(name, ".Children") {
						for _, arg := range call.Args {
							if closure, ok := arg.(*ast.FuncLit); ok {
								ast.Inspect(closure.Body, func(n ast.Node) bool {
									if assign, ok := n.(*ast.AssignStmt); ok {
										for _, lhs := range assign.Lhs {
											if _, ok := lhs.(*ast.SelectorExpr); ok {
												issue("slot closure writes business state")
											}
										}
									}
									if inner, ok := n.(*ast.CallExpr); ok {
										allowed := []string{"a.pageHeaderView", "a.renderPageHeader", "a.historyView", "p.behavior", "p.behavior().view", "a.renderCollaborationModel", "a.filesView", "a.fileView", "detailui.RenderWorkspace", "body.History.Children", "body.Detail.Children", "a.consumeDetailReport", "a.reportError", "err.Error", "len"}
										if !slices.Contains(allowed, callName(inner.Fun)) {
											issue("slot closure executes business helper")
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
			}
			return true
		})
	}
}
