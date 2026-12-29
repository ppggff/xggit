package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// Core owns business state. Native widget creation, retained Local state and
// event registration belong to independent UI packages, including tagged QA.
func appUIHostSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "App UI host "+reason+": "+rel) }
	aliases := map[string]bool{}
	for _, imp := range file.Imports {
		if literal(imp.Path) != "github.com/egoist/mygo/ui" {
			continue
		}
		alias := "ui"
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		if alias == "." || alias == "_" {
			issue("hides native namespace")
		}
		aliases[alias] = true
	}
	values := []string{"Align", "Alt", "Center", "Cmd", "Color", "Context", "DarkTheme", "Element", "Hex", "Key", "Key1", "Key2", "Key3", "Key4", "KeyA", "KeyB", "KeyC", "KeyD", "KeyE", "KeyF", "KeyG", "KeyH", "KeyI", "KeyJ", "KeyK", "KeyL", "KeyM", "KeyN", "KeyO", "KeyP", "KeyR", "KeyS", "KeyT", "KeyU", "KeyW", "KeyX", "KeyY", "KeyZ", "KeyComma", "KeyF3", "LightTheme", "ListPosition", "Modifiers", "MustParseSVG", "RGBA", "SVG", "Selection", "Services", "Shift", "Start", "TableLayout", "Theme", "View"}
	contextParameters := map[*ast.SelectorExpr]bool{}
	if rel == pageKindFile {
		// The table names the type of a page's view. It holds no Context.
		ast.Inspect(file, func(n ast.Node) bool {
			field, ok := n.(*ast.Field)
			if !ok || len(field.Names) != 1 || field.Names[0].Name != "view" {
				return true
			}
			if view, ok := field.Type.(*ast.FuncType); ok {
				for _, param := range view.Params.List {
					if star, ok := param.Type.(*ast.StarExpr); ok {
						if sel, ok := star.X.(*ast.SelectorExpr); ok {
							contextParameters[sel] = true
						}
					}
				}
			}
			return true
		})
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		name := ""
		if fn != nil {
			name = fn.Name.Name
		}
		contexts := map[string]bool{}
		locals := map[string]bool{}
		if fn != nil && fn.Type.Params != nil {
			for _, field := range fn.Type.Params.List {
				star, ok := field.Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				sel, ok := star.X.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Context" {
					continue
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || !aliases[id.Name] {
					continue
				}
				for _, id := range field.Names {
					contexts[id.Name] = true
					locals[id.Name] = true
				}
				contextParameters[sel] = len(field.Names) > 0
			}
		}
		if fn != nil && fn.Body != nil {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					if x.Tok == token.DEFINE {
						for _, lhs := range x.Lhs {
							if id, ok := lhs.(*ast.Ident); ok {
								locals[id.Name] = true
							}
						}
					}
				case *ast.ValueSpec:
					for _, id := range x.Names {
						locals[id.Name] = true
					}
				}
				return true
			})
		}
		// A local alias or captured method cannot widen the Context contract.
		for changed := true; changed; {
			changed = false
			ast.Inspect(decl, func(n ast.Node) bool {
				bind := func(names, values []ast.Expr) {
					for i, value := range values {
						id, ok := value.(*ast.Ident)
						if !ok || !contexts[id.Name] || i >= len(names) {
							continue
						}
						if target, ok := names[i].(*ast.Ident); ok && !contexts[target.Name] {
							contexts[target.Name], changed = true, true
						}
					}
				}
				switch x := n.(type) {
				case *ast.AssignStmt:
					bind(x.Lhs, x.Rhs)
				case *ast.ValueSpec:
					names := []ast.Expr{}
					for _, id := range x.Names {
						names = append(names, id)
					}
					bind(names, x.Values)
				}
				return true
			})
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, rhs := range x.Rhs {
					if id, ok := rhs.(*ast.Ident); ok && contexts[id.Name] && i < len(x.Lhs) {
						if target, ok := x.Lhs[i].(*ast.Ident); !ok || !locals[target.Name] {
							issue("retains native Context outside current host call")
						}
					}
				}
			case *ast.ReturnStmt:
				for _, value := range x.Results {
					if id, ok := value.(*ast.Ident); ok && contexts[id.Name] {
						issue("returns native Context capability")
					}
				}
			}
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			highlightSpan := rel == "internal/feature/detail/commit_text.go" && name == "Info" && sel.Sel.Name == "Span" && fn.Recv != nil && len(fn.Recv.List) == 1 && nodePublicationText(fn.Recv.List[0].Type) == "*CommitText"
			if id, ok := sel.X.(*ast.Ident); ok && aliases[id.Name] && !highlightSpan && !slices.Contains(values, sel.Sel.Name) {
				issue("creates or captures native widget capability " + sel.Sel.Name)
			}
			if id, ok := sel.X.(*ast.Ident); ok && aliases[id.Name] && sel.Sel.Name == "Context" && !contextParameters[sel] {
				issue("stores, aliases or contains native Context outside direct host parameter")
			}
			clockRead := rel == "internal/app/shell_host.go" && slices.Contains([]string{"projectShellStatus", "shellView"}, name) && sel.Sel.Name == "Now"
			windowZoom := rel == "internal/app/view.go" && name == "view" && sel.Sel.Name == "SetZoom"
			if id, ok := sel.X.(*ast.Ident); ok && contexts[id.Name] && !clockRead && !windowZoom && !slices.Contains([]string{"Locale", "Theme", "After", "Services", "SetTheme"}, sel.Sel.Name) {
				issue("widens native Context contract " + sel.Sel.Name)
			}
			scalarDrop := rel == "internal/feature/logs/view.go" && nodePublicationText(sel) == "store.Dropped" || rel == "internal/feature/logs/native_soak.go" && name == "Observe" && nodePublicationText(sel) == "v.Storage.Dropped"
			systemFocus := rel == "internal/app/external_host.go" && name == "startExternalMonitor" && slices.Contains([]string{"a.win.OnFocus", "a.win.OnBlur", "a.win.OnMinimize"}, nodePublicationText(sel))
			if !systemFocus && !scalarDrop && slices.Contains([]string{"Access", "CopyData", "DragDataFrom", "OnPaste", "OnTextKey", "HandleInput", "Draw", "DrawOver", "ContextMenu", "OnClick", "OnChange", "OnSubmit", "OnKey", "OnShortcut", "OnTextInput", "OnFocus", "OnBlur", "OnMinimize", "OnMouseDown", "OnMouseUp", "OnDrag", "OnDrop", "Clicked", "DoubleClicked", "Changed", "Chosen", "Submitted", "Pressed", "Released", "Keyed", "Dragged", "Dropped"}, sel.Sel.Name) {
				issue("registers or consumes native event " + sel.Sel.Name)
			}
			if slices.Contains([]string{"Children", "Menu", "Shortcut"}, sel.Sel.Name) && !appHostValueMember(rel, name, nodePublicationText(sel)) {
				issue("captures native event or unbounded slot " + sel.Sel.Name)
			}
			if sel.Sel.Name == "Services" && !(rel == "internal/app/clipboard_commands.go" && name == "bindClipboard") {
				if id, ok := sel.X.(*ast.Ident); !ok || !aliases[id.Name] {
					issue("captures native service outside execution binding")
				}
			}
			if sel.Sel.Name == "SetTheme" {
				issue("shares Core palette with native Context")
			}
			if sel.Sel.Name == "maintainCommandPanelResult" && !(rel == "internal/app/workspace_frame.go" && name == "beginWorkspaceFrame") {
				issue("observes execution outside Core lifecycle")
			}
			if sel.Sel.Name == "publishCommandPanelObservation" && !(rel == "internal/app/command_result_observation.go" && name == "maintainCommandPanelResult") {
				issue("publishes observation outside original observer")
			}
			if rel == "internal/app/command_projection.go" && slices.Contains([]string{"UICommandResult", "setCommandPanelResult", "maintainCommandPanelResult", "publishCommandPanelObservation", "ExecuteUICommand"}, sel.Sel.Name) {
				issue("projection executes or publishes")
			}
			return true
		})
	}
}

// These are value fields/enum names and the current-pass assembly slots already
// constrained by the detail/shell/filebody gates. They are not callback ports.
func appHostValueMember(rel, fn, member string) bool {
	if rel == "internal/feature/sidebar/opening.go" {
		return fn == "EnabledItem" && member == "item.Children"
	}
	if rel == "internal/feature/history/menu.go" {
		return (fn == "MenuValues" || fn == "OfferMenu") && member == "item.Children"
	}

	file := strings.TrimPrefix(rel, "internal/app/")
	fields := map[string][]string{
		"filetree_projection.go":                  {"node.Menu"},
		"internal/feature/presentation/header.go": {"v.Menu"},
		"navigation_projection.go":                {"row.Menu"},

		"internal/feature/palette/drafts.go":  {"d.Shortcut"},
		"internal/feature/palette/edits.go":   {"doc.Shortcut"},
		"internal/feature/palette/source.go":  {"value.Shortcut", "out.Shortcut", "doc.Shortcut"},
		"internal/feature/palette/summary.go": {"e.Record.Shortcut", "spec.Definition.Shortcut"},
		"keyboard_host.go":                    {"keyboardview.Shortcut", "keyboard.Shortcut"},

		"internal/feature/settings/avatars.go":         {"settingsview.Menu"},
		"internal/feature/settings/view.go":            {"settingsview.Menu", "l.menu"},
		"internal/feature/catalog/view.go":             {"connectionview.Menu", "b.Menu"},
		"internal/feature/connections/view_profile.go": {"connectionview.Menu", "b.Menu"},
	}
	if slices.Contains(fields[file], member) {
		return true
	}
	slots := map[string][]string{
		"internal/feature/palette/library_display.go:describeUser": {"lib.Shortcut"},
		"internal/feature/palette/specification.go:ShortcutAt":     {"e.Record.Shortcut"},
		"workspace_layout.go:workspace":                            {"slots.Header.Children", "slots.Content.Children", "body.History.Children", "body.Detail.Children"},
		"workspace_layout.go:detailView":                           {"slots.Files.Children", "slots.Body.Children", "slots.Comments.Children"},
		"shell_host.go:shellView":                                  {"slots.Header.Children", "slots.Status.Children", "slots.Content.Children", "body.Sidebar.Children", "body.Workspace.Children"},
		"shell_header_host.go:titleBarView":                        {"slots.Activity.Children"},
		"filebody_host.go:fileView":                                {"report.ToolbarSlot.Children", "report.ContentSlot.Children"},
	}
	return slices.Contains(slots[file+":"+fn], member)
}
