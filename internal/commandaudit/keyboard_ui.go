package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func keyboardSource(r *Report, rel string, file *ast.File) {
	view, renderer, port := strings.HasPrefix(rel, "internal/keyboardview/"), strings.HasPrefix(rel, "internal/keyboardui/"), strings.HasPrefix(rel, "internal/keyboardcommand/")
	if !view && !renderer && !port {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "keyboard UI "+reason+": "+rel) }
	imports := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		imports[path[strings.LastIndex(path, "/")+1:]] = path
		allowed := []string{}
		if view {
			allowed = []string{"slices", "github.com/egoist/mygo/ui"}
		}
		if renderer {
			allowed = []string{"slices", "strings", "time", "github.com/egoist/mygo/ui", "xggit/internal/keyboardview", "xggit/internal/keyboardcommand", "xggit/internal/navigationui", "xggit/internal/historyui", "xggit/internal/filetreeui", "xggit/internal/blameui", "xggit/internal/searchui", "xggit/internal/filebodyui", "xggit/internal/commandui", "xggit/internal/logui"}
		}
		if imp.Name != nil || !slices.Contains(allowed, path) {
			issue("imports writable owner or executor")
		}
	}
	api := map[string][2][]string{}
	fields := map[string]map[string]string{}
	if port {
		api = map[string][2][]string{"NewClient": {{"func(string) bool"}, {"Client"}}, "Press": {{"string"}, {"bool"}}}
		fields = map[string]map[string]string{"Client": {"press": "func(string) bool"}}
	} else if view {
		api = map[string][2][]string{"NewInputInstall": {{"string", "bool", "[]InputPose"}, {"InputInstall"}}, "Focus": {{}, {"string"}}, "AllowWorkspace": {{}, {"bool"}}, "Positions": {{}, {"[]InputPose"}}, "NewShortcuts": {{"[]Shortcut"}, {"Shortcuts"}}, "Entries": {{}, {"[]Shortcut"}}}
		fields = map[string]map[string]string{"InputInstall": {"positions": "[]InputPose"}, "Shortcuts": {"entries": "[]Shortcut"}, "Shortcut": {"Mods": "ui.Modifiers", "Key": "ui.Key"}}
	} else {
		api = map[string][2][]string{
			"New": {{}, {"*Runtime"}}, "Begin": {{}, {}}, "RegisterInput": {{"string", "string", "ui.Element"}, {}}, "InputKeys": {{}, {"[]string"}}, "InputFocused": {{"string"}, {"bool"}}, "InputBounds": {{"string"}, {"ui.Rect", "bool"}}, "FocusInput": {{"string", "string"}, {"bool"}}, "InstallInputs": {{"keyboardview.InputInstall"}, {"InputReport"}},
			"Components": {{"Components"}, {}}, "Register": {{"keyboardview.Binding"}, {}}, "RegisterOverlay": {{"string", "ui.Element"}, {}}, "OverlayIDs": {{"string"}, {"[]uint64"}}, "HasBinding": {{"string"}, {"bool"}}, "Current": {{}, {"string", "string"}}, "FinishFocus": {{"*ui.Context", "keyboardview.Request", "string"}, {"FocusReport"}}, "RegisterShortcuts": {{"*ui.Context", "keyboardview.Shortcuts", "keyboardcommand.Client"}, {}},
		}
		fields = map[string]map[string]string{
			"nativeInput": {"element": "ui.Element"}, "InputReport": {"Poses": "[]keyboardview.InputPose", "Installed": "[]string"},
			"Runtime":    {"inputs": "map[string]nativeInput", "components": "Components", "bindings": "map[string]keyboardview.Binding", "overlays": "map[string][]ui.Element", "retry": "keyboardview.Request"},
			"Components": {"Navigation": "*navigationui.Runtime", "History": "*historyui.Runtime", "Files": "*filetreeui.Runtime", "Blame": "*blameui.Runtime", "Search": "*searchui.Runtime", "FileBody": "*filebodyui.Runtime", "Command": "*commandui.Runtime", "Log": "*logui.Runtime"},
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
			if view {
				guards = map[string][]string{"NewInputInstall": {"slices.Clone(positions)"}, "Positions": {"slices.Clone(i.positions)"}, "NewShortcuts": {"slices.Clone(entries)"}, "Entries": {"slices.Clone(s.entries)"}}
			}
			if renderer {
				guards = map[string][]string{"RegisterInput": {"element.Valid()"}, "FocusInput": {"entry.identity != identity", "entry.element.Valid()"}, "InstallInputs": {"entry.element.Changed()", "install.AllowWorkspace()", "e.SetTextSelection"}, "FinishFocus": {"request != r.retry", "input.identity == request.Identity", "target.Identity == request.Identity", "r.attempts >= 3"}, "RegisterShortcuts": {"model.Entries()", "client.Press(binding.ID)"}}
			}
			for _, guard := range guards[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					issue("native lifecycle or detached value guard missing " + fn.Name.Name)
				}
			}
			if renderer {
				stack := []ast.Node{}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if n == nil {
						stack = stack[:len(stack)-1]
						return false
					}
					stack = append(stack, n)
					if call, ok := n.(*ast.CallExpr); ok {
						if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "Press" {
							native := false
							for i, parent := range stack {
								if _, ok := parent.(*ast.FuncLit); ok && i > 0 {
									if outer, ok := stack[i-1].(*ast.CallExpr); ok && callName(outer.Fun) == "c.OnShortcut" {
										native = true
									}
								}
							}
							if fn.Name.Name != "RegisterShortcuts" || nodePublicationText(call) != "client.Press(binding.ID)" || !native {
								issue("shortcut executes outside native event")
							}
						}
					}
					return true
				})
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt, *ast.InterfaceType, *ast.ChanType:
				issue("hides authority")
			case *ast.Ident:
				if slices.Contains([]string{"App", "page", "session", "prefs", "Repo", "Store", "UICommandRequest", "BindingFactory"}, x.Name) {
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
						allowed := slices.Contains([]string{"string", "bool", "int", "uint64"}, typ) || fields[x.Name.Name][name.Name] == typ
						if (view && slices.Contains([]string{"InputInstall", "Shortcuts"}, x.Name.Name) || port && x.Name.Name == "Client") && name.IsExported() {
							allowed = false
						}
						if !allowed {
							issue("projection or registry leaks authority")
						}
					}
				}
			case *ast.SelectorExpr:
				if renderer && slices.Contains([]string{"Services", "Window", "Application", "Bind", "Use", "Provide", "ReadFile", "WriteFile", "WriteClipboard", "ReadClipboard", "NewBuffer", "NewState", "NewDiffState"}, x.Sel.Name) {
					issue("executes outside native registry or command port")
				}
				if pkg, ok := x.X.(*ast.Ident); ok && pkg.Name == "ui" {
					allowed := []string{"Modifiers", "Key"}
					if renderer {
						allowed = append(allowed, "Context", "Element", "Rect")
					}
					if !slices.Contains(allowed, x.Sel.Name) {
						issue("unreviewed SDK entry")
					}
				}
			}
			return true
		})
	}
}

func keyboardHostSource(r *Report, rel string, file *ast.File) {
	if rel == "internal/feature/workspace/inputs.go" {
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "Reported" {
				continue
			}
			body := nodePublicationText(fn.Body)
			for _, expected := range []string{"s.pending = maps.Clone(s.pending)", "delete(s.pending, key)", "s.restoring = \"\"", "s.current = maps.Clone(s.current)", "s.current[pose.Key] = p", "s.focus = current"} {
				if !strings.Contains(body, expected) {
					r.Violations = append(r.Violations, "keyboard UI input update missing "+expected)
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok && !slices.Contains([]string{"maps.Clone", "delete", "make", "len"}, callName(call.Fun)) {
					r.Violations = append(r.Violations, "keyboard UI input update executes business helper")
				}
				return true
			})
		}
		return
	}

	if !application(rel) {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "keyboard UI "+reason+": "+rel) }
	imports := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		imports[path[strings.LastIndex(path, "/")+1:]] = path
		if slices.Contains([]string{"xggit/internal/keyboardui", "xggit/internal/keyboardcommand"}, path) && (imp.Name != nil || !slices.Contains([]string{"internal/app/app.go", "internal/app/keyboard_host.go"}, rel)) {
			issue("native registry import escapes host")
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if typ, ok := n.(*ast.TypeSpec); ok && typ.Name.Name == "workspaceRuntime" {
			allowed := map[string]string{"navigatorSession": "workspace.Deferred[bool]", "versionFiles": "workspace.Deferred[versions.Saved]", "legacySchema": "[]byte", "persisted": "bool", "store": "*sessionstate.Store", "checkpointTimer": "*time.Timer", "snapshotBytes": "int", "input": "workspace.InputState", "panels": "*savedPanels", "resumeToken": "string", "blocked": "bool"}
			ast.Inspect(typ.Type, func(n ast.Node) bool {
				if field, ok := n.(*ast.Field); ok {
					value := nodePublicationText(field.Type)
					for _, name := range field.Names {
						if allowed[name.Name] != value {
							issue("Core retains native input or focus callback")
						}
					}
				}
				return true
			})
		}
		if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"keyboardEditor", "bindKeyboardEditor", "keyboardShortcuts", "userCommandShortcuts", "searchResultShortcuts", "trackWorkspaceFocus"}, id.Name) {
			issue("retired native helper returned")
		}
		if selector, ok := n.(*ast.SelectorExpr); ok && selector.Sel.Name == "OnShortcut" {
			issue("Core registers native shortcut")
		}
		return true
	})
	guards := map[string][]string{
		"consumeShortcut":              {"f.run != a.commandRun()", "f.owner != a.current()", "f.guard.Matches(a.liveOpenPageGuard", "!shortcut.Current(keyboardWindow{a})", "a.ExecuteUICommand(UICommandRequest{"},
		"registerGlobalShortcuts":      {"keyboardcommand.NewClient", "a.consumeShortcut(f, key)", "keyboardui.RegisterShortcuts"},
		"updateKeyboardFocus":          {"a.keyboard = a.keyboard.Checked(a.keyboardPlace(), a.workspaceFocusIdentity)", "a.keyboardUI.FinishFocus", "a.keyboard = a.keyboard.Done(report.Consumed, report.Identity, failure)"},
		"installWorkspaceInputReading": {"keyboardview.NewInputInstall", "a.keyboardUI.InstallInputs", "w.acceptInputReport(report.Installed, report.Poses, report.Current, report.FocusInterrupted || report.FocusRestored)"},
		"acceptInputReport":            {"w.input = w.input.Reported(installed, poses, current, settled)"},
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		for _, guard := range guards[fn.Name.Name] {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("original request or restore guard missing " + fn.Name.Name)
			}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				callee := callName(call.Fun)
				if fn.Name.Name == "acceptInputReport" && (rel != "internal/app/workspace_recovery.go" || callee != "w.input.Reported") {
					issue("snapshot input installer executes business helper")
				}
				if fn.Name.Name == "installWorkspaceInputReading" && !slices.Contains([]string{"a.discardReplacedPickerRestore", "a.ensureKeyboardUI", "w.input.Restoring", "w.input.PendingPoses", "keyboardview.NewInputInstall", "a.workspaceModalOpen", "a.commandPanel.Open", "a.keyboardUI.InstallInputs", "w.acceptInputReport"}, callee) {
					issue("snapshot input installer executes business helper")
				}
				if slices.Contains([]string{"keyboardui.New", "keyboardui.RegisterShortcuts", "keyboardcommand.NewClient"}, callee) && !slices.Contains([]string{"internal/app/keyboard_host.go"}, rel) {
					issue("registry or command port construction escapes host")
				}
				if callee == "keyboardcommand.NewClient" {
					closed := fn.Name.Name == "registerGlobalShortcuts" && len(call.Args) == 1
					if closed {
						closure, ok := call.Args[0].(*ast.FuncLit)
						closed = ok && len(closure.Body.List) == 1
						if closed {
							statement, ok := closure.Body.List[0].(*ast.ReturnStmt)
							closed = ok && len(statement.Results) == 1 && nodePublicationText(statement.Results[0]) == "a.consumeShortcut(f, key)"
						}
					}
					if !closed {
						issue("command port hides arbitrary Core callback")
					}
				}
				if strings.HasPrefix(callee, "a.keyboardUI.") {
					allowed := rel == "internal/app/keyboard_host.go" || callee == "a.keyboardUI.RegisterOverlay" && rel == "internal/app/filebody_host.go"
					if !allowed {
						issue("native registry use escapes host")
					}
				}
				projects := rel == "internal/app/keyboard_host.go" && slices.Contains([]string{"shortcutFrame", "model"}, fn.Name.Name) || rel == "internal/app/keyboard_pages.go" && (fn.Name.Name == "keyboardPlace" || fn.Recv != nil && nodePublicationText(fn.Recv.List[0].Type) == "keyboardWindow")
				if projects && slices.Contains([]string{"ExecuteUICommand", "invokeCommand", "runTask", "runWork", "persistPrefs"}, callee[strings.LastIndex(callee, ".")+1:]) {
					issue("projection executes business")
				}
			}
			return true
		})
	}
}
