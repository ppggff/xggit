package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func pageUISource(r *Report, rel string, file *ast.File) {
	view, renderer := strings.HasPrefix(rel, "internal/pageview/"), strings.HasPrefix(rel, "internal/pageui/")
	if !view && !renderer {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "page UI "+reason+": "+rel) }
	imports := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		imports[path[strings.LastIndex(path, "/")+1:]] = path
		allowed := []string{"github.com/egoist/mygo/ui"}
		if view {
			allowed = append(allowed, "slices")
		} else {
			allowed = append(allowed, "xggit/internal/pageview", "xggit/internal/viewui")
		}
		if imp.Name != nil || !slices.Contains(allowed, path) {
			issue("imports writable owner or executor")
		}
	}
	api := map[string][2][]string{}
	if renderer {
		api = map[string][2][]string{
			"New": {{}, {"*Runtime"}}, "MessageReading": {{}, {"Pose", "bool"}}, "TagReading": {{"string"}, {"Pose", "bool"}}, "ReleaseMessage": {{}, {}}, "ReleaseTags": {{"[]string"}, {}}, "TagSource": {{"string"}, {"Source"}}, "Read": {{}, {"Pose", "bool"}},
			"RenderHeader": {{"*ui.Context", "pageview.Header"}, {"Report"}}, "RenderMessage": {{"*ui.Context", "pageview.Message"}, {"Report"}}, "RenderTag": {{"*ui.Context", "pageview.Tag"}, {"Report"}},
		}
	}
	if view {
		api = map[string][2][]string{
			"NewHeader": {{"HeaderValues", "[]Tab", "[]Icon"}, {"Header"}}, "NewMessage": {{"MessageValues", "[]Label", "[]Icon"}, {"Message"}}, "NewTag": {{"TagValues", "[]Label", "[]Icon"}, {"Tag"}},
			"WithMarkMenu": {{"[]MarkMenu"}, {"Header"}}, "MarkMenu": {{}, {"[]MarkMenu"}}, "Tabs": {{}, {"[]Tab"}}, "Icon": {{"string"}, {"*ui.SVG"}}, "Text": {{"string"}, {"string"}},
		}
	}
	fields := map[string]map[string]string{}
	if view {
		fields = map[string]map[string]string{
			"Icon": {"SVG": "*ui.SVG"}, "Header": {"values": "HeaderValues", "tabs": "[]Tab", "icons": "[]Icon", "markMenu": "[]MarkMenu"}, "MarkMenu": {"Clear": "Control", "Descriptions": "[]string", "Saves": "[]MarkSaveMenu"}, "MarkSaveMenu": {"Choices": "[]Control"}, "HeaderValues": {"Back": "Control", "Forward": "Control", "Close": "Control", "Task": "Control"}, "Tab": {"CloseMenu": "[3]Control"},
			"Message": {"values": "MessageValues", "labels": "[]Label", "icons": "[]Icon"}, "MessageValues": {"Reading": "Reading", "CopyHash": "Control", "CopyMessage": "Control", "Close": "Control"},
			"Tag": {"values": "TagValues", "labels": "[]Label", "icons": "[]Icon"}, "TagValues": {"Info": "TagInfo", "Reading": "Reading", "CopyObject": "Control", "CopyTarget": "Control", "Locate": "Control"},
		}
	} else {
		fields = map[string]map[string]string{
			"Runtime": {"message": "nativeReading", "tags": "map[string]*nativeReading", "headerOpening": "pageview.Header", "marksOpening": "pageview.Header"}, "nativeReading": {"scroll": "ui.ScrollState"}, "Report": {"Actions": "[]Action", "Pose": "Pose"}, "Source": {"runtime": "*Runtime"},
		}
	}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("retains global authority")
		}
		if fn, ok := decl.(*ast.FuncDecl); ok {
			expected, found := api[fn.Name.Name]
			if view && fn.Name.Name == "Values" && fn.Recv != nil {
				recv := nodePublicationText(fn.Recv.List[0].Type)
				if slices.Contains([]string{"Header", "Message", "Tag"}, recv) {
					expected, found = [2][]string{{}, {recv + "Values"}}, true
				}
			}
			if fn.Name.IsExported() && (!found || !closedRendererAPI(fn, imports, expected)) {
				issue("API leaks writable authority")
			}
			if renderer {
				nativeGuards := map[string][]string{
					"RenderHeader":    {"viewui.ScrollingTabs(c, slot, v.TabsIdentity, active, names, true,", "r.pageTabMenu(m, v.Token, tabs[i], &report)", "doubleClick == active", "emit(&report, tabs[active].TopKey, \"button\")", "emit(&report, tabs[candidate].ActivateKey, \"button\")", "r.compactPageTabs(c, frame, tabs, active, &report)"},
					"markMenu":        {"r.marksOpening = frame", "opening.Values().Token == report.Token", "emit(report, row.Clear.Key, \"menu\")", "emit(report, choice.Key, \"menu\")"},
					"compactPageTabs": {"r.headerOpening = frame", "scope.Token", "original[chosen].ActivateKey", "r.pageTabMenu(m, v.Token, tabs[active], report)"},
					"pageTabMenu":     {"token == r.tabMenuToken", "tab.ID == r.tabMenuID", "emit(report, item.Key, \"menu\")"},
					"RenderMessage":   {"p.scene != v.Scene", "p.document != v.Token", "open := v.Open", "&open"},
					"RenderTag":       {"p.version != v.ReadingVersion", "p.version = v.ReadingVersion", "TrackScroll(&p.scroll)"},
					"TagReading":      {"Version: p.version"},
				}
				for _, guard := range nativeGuards[fn.Name.Name] {
					if !strings.Contains(nodePublicationText(fn.Body), guard) {
						issue("native install or original gesture scope missing")
					}
				}
			}
			if view {
				guards := map[string][]string{"NewHeader": {"slices.Clone(tabs)", "slices.Clone(icons)"}, "NewMessage": {"slices.Clone(labels)", "slices.Clone(icons)"}, "NewTag": {"slices.Clone(labels)", "slices.Clone(icons)"}, "Tabs": {"slices.Clone(h.tabs)"}, "WithMarkMenu": {"cloneMarkMenu(marks)"}, "MarkMenu": {"cloneMarkMenu(h.markMenu)"}, "cloneMarkMenu": {"slices.Clone(marks)", "slices.Clone(out[i].Descriptions)"}}
				for _, guard := range guards[fn.Name.Name] {
					if !strings.Contains(nodePublicationText(fn.Body), guard) {
						issue("shares projection container")
					}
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
						if view && slices.Contains([]string{"Header", "Message", "Tag"}, x.Name.Name) && name.IsExported() {
							allowed = false
						}
						if !allowed {
							issue("projection or report leaks authority")
						}
					}
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); renderer && ok && pkg.Name == "viewui" &&
					!slices.Contains([]string{"ScrollingTabs", "WideTabBarMinWidth", "Typeface", "TypefaceColumn"}, x.Sel.Name) {
					issue("unreviewed shared UI entry " + x.Sel.Name)
				}
				if renderer && slices.Contains([]string{"Bind", "Window", "Services", "Application", "Use", "Provide", "OpenURL", "ReadFile", "WriteFile", "WriteClipboard", "NewBuffer", "NewState", "NewDiffState"}, x.Sel.Name) {
					issue("executes outside semantic report")
				}
			}
			return true
		})
	}
}
func pageHostSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "page UI "+reason+": "+rel) }
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "messageScroll" {
			issue("Core owns native message scroll")
		}
		return true
	})
	guards := map[string][]string{
		"projectPageHeader":        {"Incarnation: tab.commandInstance", "[]any{tab.ID, tab.Title, tab.Incarnation}"},
		"tagFrameToken":            {"p.tagReadingVersion"},
		"messageReadingValue":      {"pose.Scene == a.messageScene()", "pose.DocumentID == a.messageToken()", "validHistoryCoordinate"},
		"consumeMessageReport":     {"report.Scene != frame.scene", "report.Token != frame.token", "frame.scene != a.messageScene()", "frame.token != a.messageToken()", "frame.requests[action.Key]", "a.ExecuteUICommand"},
		"consumePageHeaderReport":  {"a.current() != frame.owner", "frame.owner.current() != frame.page", "frame.guard.matches(a.liveOpenPageGuard", "frame.token != a.pageHeaderToken", "action.Token != frame.token", "frame.requests[action.Key]"},
		"consumeTagReport":         {"a.current() != frame.owner", "frame.owner.current() != frame.page", "frame.guard.matches(a.liveOpenPageGuard", "report.DocumentID != frame.document", "frame.token != a.tagFrameToken", "frame.requests[action.Key]"},
		"tagReadingValue":          {"p.tagSource.owner == p", "pose.Version == p.tagReadingVersion", "pose.DocumentID == tagDocumentIdentity(p)", "validHistoryCoordinate"},
		"tagReadCurrent":           {"a.closing", "plan.resources.binding == nil", "plan.guard.matches(a.liveOpenPageGuard", "sameReadRepository(p.repo, plan.repo)", "p.sourceRev == plan.object", "p.draft.Text() == plan.name", "p.historyJob.seq == plan.generation", "a.commands.active == plan.execution", "a.commands.activeTask == plan.task", "a.taskBinding == plan.resources.binding"},
		"readRestoredTag":          {"!a.pageRestoreContinuationCurrent(origin)", "origin.resources", "origin.snapshot", "a.beginTagRead"},
		"publishCommandTagResult":  {"!a.tagReadCurrent(plan)", "plan.execution == nil", "plan.task == nil", "plan.task.kernel.guard.Owner", "plan.task.kernel.commit"},
		"installSnapshotTagResult": {"!a.tagReadCurrent(plan)", "plan.execution != nil", "plan.task != nil", "plan.snapshot == nil", "installTagResult"},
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
		host := slices.Contains([]string{"internal/app/page_header_host.go", "internal/app/message_host.go", "internal/app/tag_host.go"}, rel)
		if host {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					name := callName(call.Fun)
					if slices.Contains([]string{"ui.Tabs", "ui.Modal", "ui.Row", "ui.Column", "ui.Button", "ui.Scroll", "a.loadTag", "a.publishReadModel"}, name) {
						issue("host renders or publishes business")
					}
					if strings.HasPrefix(fn.Name.Name, "project") && slices.Contains([]string{"a.ExecuteUICommand", "a.invokeCommand", "a.runTask", "a.taskRepo", "a.persistPrefs"}, name) {
						issue("projection executes business")
					}
				}
				return true
			})
		}
	}
}
