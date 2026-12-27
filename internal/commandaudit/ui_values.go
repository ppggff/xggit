package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// numberReadingSource keeps the reading of a number field, which arrives with
// every drawing, from changing what was typed.
func numberReadingSource(r *Report, rel string, file *ast.File) {
	if featureName(rel) != "settings" {
		return
	}
	issue := func(reason string) {
		r.Violations = append(r.Violations, "numeric reading installer "+reason+": "+rel)
	}
	writes := func(expr ast.Expr) bool {
		return !numericReadingField(expr) && !slices.Contains([]string{"s.numbers[field.Key]", "c.State"}, nodePublicationText(expr))
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "Read" || fn.Recv == nil || nodePublicationText(fn.Recv.List[0].Type) != "*Engine" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					_, local := lhs.(*ast.Ident)
					if x.Tok == token.DEFINE && local {
						continue
					}
					if x.Tok != token.ASSIGN || writes(lhs) || nodePublicationText(lhs) == "c.State" && nodePublicationText(x.Rhs[i]) != "s" {
						issue("writes business state")
					}
				}
			case *ast.IncDecStmt:
				issue("writes business state")
			case *ast.CallExpr:
				if !slices.Contains([]string{"min", "max", "len", "h.Closing", "c.State.numbered"}, nodePublicationText(x.Fun)) {
					issue("calls business helper")
				}
			}
			return true
		})
	}
}

func uiValueSource(r *Report, rel string, file *ast.File) {
	app := application(rel)
	view := strings.HasPrefix(rel, "internal/viewui/")
	model := strings.HasPrefix(rel, "internal/viewstate/")
	if !app && !view && !model {
		return
	}
	aliases := map[string]bool{}
	components := map[string]bool{}
	for _, imp := range file.Imports {
		if imp.Name == nil && rel == "internal/viewui/avatar.go" && literal(imp.Path) == "xggit/internal/rowset" {
			// The component gets only the completed lookup, never a builder.
			continue
		}
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		if path == "github.com/egoist/mygo/ui" {
			alias := "ui"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			aliases[alias] = true
		}
		if path == "xggit/internal/viewui" {
			alias := "viewui"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			components[alias] = true
		}
		if (view || model) && !slices.Contains([]string{"fmt", "strings", "slices", "strconv", "math", "unicode", "unicode/utf8", "time"}, path) && !(view && (path == "github.com/egoist/mygo/ui" || path == "xggit/internal/viewstate")) {
			r.Violations = append(r.Violations, "UI component imports execution or unreviewed dependency: "+rel+":"+path)
		}
		if (view || model) && imp.Name != nil && (imp.Name.Name == "." || imp.Name.Name == "_") {
			r.Violations = append(r.Violations, "UI component hides dependency: "+rel)
		}
	}
	if app {
		for _, decl := range file.Decls {
			ast.Inspect(decl, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains([]string{"TextInput", "NumberInput"}, sel.Sel.Name) {
					if receiver, ok := sel.X.(*ast.Ident); ok && components[receiver.Name] {
						r.Violations = append(r.Violations, "text component bypasses owner lifetime: "+rel)
					}
				}
				return true
			})
		}
	}
	retired := []string{"versionFileDraft", "moveVersionFile", "guardVersionFileComposition", "versionPathLabel", "navSpans", "sidebarStatusMarkerView", "badgeMenu", "sideMenu", "sideIcon", "sideQuickActions", "referenceScopeMenu", "groupSortMenu", "sidebarGroupMenu", "favoriteMoveMenu", "sidebarLayoutMenu", "sidebarContextMarkerView", "sidebarScopeMarker", "sidebarDisclosure", "ensureReferenceScope", "invokeSidebarPreference", "invokeReferenceScope", "openUserTag", "restoreSidebarCursor", "selectNavigator", "submitNavigator", "customNavSpans", "editCommandField", "selectCommandForm", "definitionCall", "definitionEditorInput", "definitionLibraryDetail", "commandLibraryDetail", "commandParameterDetails", "canCheckUpdate", "operationFilter", "openTaskDiagnostics", "inspectRecordedCommand", "themeSelect", "setTheme", "diagnosticsList", "diagnosticFilter", "logLevelBadge", "inputKeys", "textInput", "keyedTextInput", "compactTextInput", "draftText", "commandTextInput", "fileFilterUI", "fileFilterCandidate", "bindFileFilter", "applyFileFilterCandidate", "numberInput", "settingNumber", "settingDraftText", "settingDraftBool", "settingDraftNumber", "gitSettings", "diagnosticSettings", "catalogCall", "saveCatalogDraft", "catalogDraftField", "catalogBodyList", "catalogBodyEditor", "catalogList", "catalogEditor", "profileList", "profileEditor", "connectionPicker", "executionPicker", "sshAdapterPicker"}
	componentReceivers := map[*ast.StarExpr]bool{}
	// The drawing and layout closures consume the native painter only inside
	// UI. No field, named parameter or return may retain that capability.
	if rel == "internal/viewui/draw_probe.go" || rel == "internal/viewui/scrolling_tabs.go" {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			fn, literal := call.Args[0].(*ast.FuncLit)
			if !ok || method.Sel.Name != "Draw" || !literal {
				return true
			}
			for _, field := range fn.Type.Params.List {
				if star, ok := field.Type.(*ast.StarExpr); ok && settingsType(star, nil) == "*ui.Painter" {
					componentReceivers[star] = true
				}
			}
			return true
		})
	}
	if rel == "internal/viewui/focus.go" {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil && len(fn.Recv.List) == 1 {
				if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok && nodePublicationText(star.X) == "FocusGroup" {
					componentReceivers[star] = true
				}
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if app && slices.Contains([]string{"auxiliaryModal", "commandModal", "hoverCard", "hoverCardState", "localizedSelect", "compactMenuButton", "accentPrimaryButton", "hoverModifierSelect", "hoverModifierControl", "textEdit", "textEditAt", "draftField", "settingRow", "boundedMenuButton", "tooltipIfClipped", "quietButton", "historyConditionsMenu", "scopedHistoryConditionsMenu", "clearFilterButton", "smallClearButton", "drawIcon", "copyButton", "branchLabel", "iconButton", "customThemeSelect", "queryJobView", "jobView", "jobErrorView", "closeAuxiliary", "cancelJobFromUI", "navigationMenuFrame", "navigationMenuSnapshot", "prepareReferenceMenu", "prepareBadgeNavigationMenu", "prepareBadgesNavigationMenu", "renderNavigationMenu", "configureHover", "hoverAllowed", "modifierAllowsHints"}, id.Name) {
				r.Violations = append(r.Violations, "retired Core UI helper: "+rel+":"+id.Name)
			}
			if app && slices.Contains(retired, id.Name) {
				r.Violations = append(r.Violations, "retired business text binding: "+rel+":"+id.Name)
			}
			if (view || model) && (id.Name == "any" || slices.Contains([]string{"App", "session", "page", "prefs", "Store", "Repo"}, id.Name)) {
				r.Violations = append(r.Violations, "UI component exposes business capability: "+rel+":"+id.Name)
			}
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && app {
			if receiver, ok := sel.X.(*ast.Ident); ok && aliases[receiver.Name] && slices.Contains([]string{"TextInput", "TextArea", "TextInputBase", "TextAreaBase", "NumberInput", "NumberInputWithState", "NumberInputState"}, sel.Sel.Name) {
				r.Violations = append(r.Violations, "UI text primitive bypasses value boundary: "+rel)
			}
		}
		if view || model {
			if sel, ok := n.(*ast.SelectorExpr); ok && view {
				if id, ok := ast.Unparen(sel.X).(*ast.Ident); ok && rel == "internal/viewui/avatar.go" && id.Name == "rowset" && sel.Sel.Name != "Lookup" {
					r.Violations = append(r.Violations, "UI component reaches more than the published avatar lookup: "+rel)
				}
				// MiddleText only adds layout/text measurement primitives, never
				// callback, persistence or execution capabilities.
				pathSpan := rel == "internal/viewui/path_text.go" && sel.Sel.Name == "Span"
				middleTextPrimitive := pathSpan || rel == "internal/viewui/middle_text.go" && slices.Contains([]string{"Row", "Span", "Text"}, sel.Sel.Name)
				panelHeadingPrimitive := rel == "internal/viewui/panel_heading.go" && slices.Contains([]string{"Center", "Row", "Text"}, sel.Sel.Name)
				choicePrimitive := rel == "internal/viewui/choice_list.go" && sel.Sel.Name == "Scroll"
				referencePrimitive := rel == "internal/viewui/reference_text.go" && sel.Sel.Name == "Span"
				scrollingTabsPrimitive := rel == "internal/viewui/scrolling_tabs.go" && slices.Contains([]string{"ScrollHorizontal", "ScrollState", "Span", "Tabs", "TabsBase", "Text", "LinearGradient"}, sel.Sel.Name)
				highlightSpan := rel == "internal/viewui/highlight.go" && (sel.Sel.Name == "Span" || sel.Sel.Name == "RichText")
				// Author pictures and the mode switch only draw values; the switch
				// returns an index and never receives a command.
				avatarPrimitive := rel == "internal/viewui/avatar.go" && slices.Contains([]string{"Cover", "Image", "ImageSource", "Text"}, sel.Sel.Name)
				modeSwitchPrimitive := rel == "internal/viewui/mode_switch.go" && slices.Contains([]string{"ButtonBase", "Icon", "MustParseSVG", "RoleButton"}, sel.Sel.Name)
				linkColor := rel == "internal/viewui/commit_link.go" && sel.Sel.Name == "Hex"
				hoverTheme := rel == "internal/viewui/theme.go" && slices.Contains([]string{"Themed", "Transparent"}, sel.Sel.Name)
				fontTheme := rel == "internal/viewui/typeface.go" && slices.Contains([]string{"Column", "Themed", "Transparent"}, sel.Sel.Name)
				if id, ok := sel.X.(*ast.Ident); ok && aliases[id.Name] && !choicePrimitive && !referencePrimitive && !middleTextPrimitive && !panelHeadingPrimitive && !scrollingTabsPrimitive && !highlightSpan && !linkColor && !hoverTheme && !fontTheme && !avatarPrimitive && !modeSwitchPrimitive && !slices.Contains([]string{"Alt", "Box", "Color", "Context", "Element", "FocusedValue", "Local", "Modifiers", "NumberInputState", "NumberInputWithState", "Painter", "Rect", "Shift", "Button", "Center", "Row", "KeyUp", "KeyDown", "TextInput", "Theme"}, sel.Sel.Name) {
					r.Violations = append(r.Violations, "UI component reaches unreviewed native capability: "+rel+":"+sel.Sel.Name)
				}
			}
			if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains([]string{"Services", "OpenURL", "ReadClipboard", "WriteClipboard", "ReadBitmapFile", "ReadBitmap", "NewImageSource"}, sel.Sel.Name) {
				r.Violations = append(r.Violations, "UI component reaches native IO capability: "+rel)
			}
			switch x := n.(type) {
			case *ast.ChanType:
				r.Violations = append(r.Violations, "UI component hides authority in channel: "+rel)
			case *ast.InterfaceType:
				r.Violations = append(r.Violations, "UI component hides business interface: "+rel)
			case *ast.StarExpr:
				allowed := componentReceivers[x] || (rel == "internal/viewui/theme.go" || rel == "internal/viewui/typeface.go") && nodePublicationText(x.X) == "c.Theme()"
				if (rel == "internal/viewui/outline.go" || rel == "internal/viewui/scrolling_tabs.go") && nodePublicationText(x.X) == "ui.Painter" {
					allowed = true
				}
				if sel, ok := x.X.(*ast.SelectorExpr); ok && view && sel.Sel.Name == "Context" {
					if receiver, ok := sel.X.(*ast.Ident); ok {
						allowed = aliases[receiver.Name]
					}
				}
				if !allowed {
					r.Violations = append(r.Violations, "UI component accepts writable pointer: "+rel)
				}
			case *ast.MapType, *ast.ArrayType:
				if model {
					r.Violations = append(r.Violations, "UI component protocol leaks shared container: "+rel)
				}
			case *ast.FuncDecl:
				if x.Type.Params != nil {
					for _, field := range x.Type.Params.List {
						if _, ok := field.Type.(*ast.FuncType); ok {
							r.Violations = append(r.Violations, "UI component receives business closure: "+rel)
						}
					}
				}
			case *ast.TypeSpec:
				if _, ok := x.Type.(*ast.FuncType); ok {
					r.Violations = append(r.Violations, "UI component retains callback authority: "+rel)
				}
			case *ast.Field:
				if _, ok := x.Type.(*ast.FuncType); ok {
					r.Violations = append(r.Violations, "UI component retains callback authority: "+rel)
				}
			}
		}
		if fn, ok := n.(*ast.FuncDecl); ok && app && slices.Contains([]string{"textEdit", "textEditAt", "draftField", "settingDraftText", "catalogDraftField", "clearFilterButton"}, fn.Name.Name) {
			ast.Inspect(fn.Type, func(x ast.Node) bool {
				if star, ok := x.(*ast.StarExpr); ok {
					if id, ok := star.X.(*ast.Ident); ok && id.Name == "string" {
						r.Violations = append(r.Violations, "value text adapter borrows business pointer: "+rel)
					}
				}
				return true
			})
		}
		return true
	})
}

func numericReadingField(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || !slices.Contains([]string{"Anchor", "Caret", "Focused", "RestoreNext"}, sel.Sel.Name) {
		return false
	}
	owner, ok := sel.X.(*ast.Ident)
	return ok && owner.Name == "n"
}
