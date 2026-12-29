package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func historyUISource(r *Report, rel string, file *ast.File) {
	view, model := strings.HasPrefix(rel, "internal/historyui/"), strings.HasPrefix(rel, "internal/historyview/")
	if !view && !model {
		return
	}
	findModel := rel == "internal/historyview/find.go"
	rowModel := rel == "internal/historyview/commit_rows.go"
	issue := func(reason string) { r.Violations = append(r.Violations, "history "+reason+": "+rel) }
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
			allowed = []string{"fmt", "slices", "strings", "time", "unicode/utf8", "xggit/internal/historycommand", "github.com/egoist/mygo/ui", "xggit/internal/historyview", "xggit/internal/viewui"}
		}
		pureFindImport := findModel && slices.Contains([]string{"regexp", "strings", "unicode", "unicode/utf8", "xggit/internal/viewui"}, path)
		rowImport := rowModel && slices.Contains([]string{"strings", "time"}, path) || (rowModel || rel == "internal/historyview/snapshot.go") && path == "xggit/internal/historyrow"
		avatarImport := rel == "internal/historyview/snapshot.go" && path == "xggit/internal/viewui"
		if columnLayoutUse(rel, imp) {
			continue
		}
		if !slices.Contains(allowed, path) && !pureFindImport && !rowImport && !avatarImport || name == "." || name == "_" {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); rowModel && ok && fn.Name.Name == "NewCommitRows" && (!strings.Contains(nodePublicationText(fn.Body), "style.Shared = maps.Clone(style.Shared)") || !strings.Contains(nodePublicationText(fn.Body), "style.Sides = slices.Clone(style.Sides)")) {
			issue("comparison styling shares mutable row state")
		}
		fn, _ := decl.(*ast.FuncDecl)
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("UI retains global authority")
		}
		if fn != nil && fn.Name.IsExported() {
			contracts := map[string][2][]string{"WithGraphFocus": {{"[]GraphFocus"}, {"Snapshot"}}, "New": {{"Values", "[]Row", "Style", "[]Icon", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Row": {{"int"}, {"Row"}}, "OID": {{"int"}, {"string"}}, "Count": {{}, {"int"}}, "Style": {{}, {"Style"}}, "Icon": {{"string"}, {"Icon"}}, "Text": {{"string"}, {"string"}}, "NewMenu": {{"string", "[]MenuItem", "string"}, {"MenuSnapshot"}}, "Reframe": {{"Values", "Style", "[]Icon", "map[string]string"}, {"Snapshot"}}, "Scene": {{}, {"string"}}}
			contracts["WithCommitFocus"] = [2][]string{{"[]uint8"}, {"Snapshot"}}
			contracts["Index"] = [2][]string{{"string"}, {"int", "bool"}}
			if rel == "internal/historyview/snapshot.go" {
				contracts["NormalizeGraphLaneSpacing"] = [2][]string{{"int"}, {"int"}}
				contracts["GraphLaneX"] = [2][]string{{"int", "int"}, {"float32"}}
				contracts["GraphCanvasWidth"] = [2][]string{{"int", "int"}, {"float32"}}
			}
			if rowModel {
				contracts["Color"] = [2][]string{{"string"}, {"ui.Color"}}
				contracts["NewCommitRows"] = [2][]string{{"historyrow.Document", "CommitStyle", "map[string][]Badge"}, {"Snapshot"}}
			}
			if rel == "internal/historyview/snapshot.go" {
				contracts["WithSearchDocument"] = [2][]string{{"historyrow.Document"}, {"Snapshot"}}
				contracts["ReadingIdentity"] = [2][]string{{}, {"string", "bool", "Reading"}}
			}
			contracts["WithFind"] = [2][]string{{"FindMatcher"}, {"Snapshot"}}
			if findModel {
				contracts["NewFindMatcher"] = [2][]string{{"string"}, {"FindMatcher"}}
				contracts["Matches"] = [2][]string{{"string", "string", "string", "string"}, {"bool"}}
				contracts["MessageMatches"] = [2][]string{{"Row"}, {"[]TextRange"}}
			}
			if !view && fn.Name.Name == "Values" && nodePublicationText(fn.Recv.List[0].Type) == "MenuSnapshot" {
				contracts["Values"] = [2][]string{{}, {"MenuValues"}}
			}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Render": {{"*ui.Context", "historyview.Snapshot", "historycommand.Client"}, {"Report"}}, "ReleaseScenes": {{"[]string"}, {}}, "Reading": {{"string"}, {"Report", "bool"}}, "Source": {{"string"}, {"ReadingSource"}}, "Read": {{}, {"Report", "bool"}}, "Focus": {{"*ui.Context", "string"}, {"bool"}}, "Focused": {{"*ui.Context", "string"}, {"bool"}}, "FocusWithin": {{"*ui.Context", "string"}, {"bool"}}, "ColumnsOutcome": {{"string", "bool"}, {}}, "QueryPending": {{"string"}, {"bool"}}}
			}
			contract, ok := contracts[fn.Name.Name]
			if !ok || !closedRendererAPI(fn, aliases, contract) {
				issue("API permits hidden authority")
			}
		}
		keyAny := map[*ast.Ident]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if a, ok := n.(*ast.AssignStmt); ok && view && len(a.Lhs) == 1 && nodePublicationText(a.Lhs[0]) == "p.list.Key" {
				valid := false
				if len(a.Rhs) == 1 {
					if f, ok := a.Rhs[0].(*ast.FuncLit); ok && nodePublicationText(f.Body) == "{\n\treturn frame.OID(i)\n}" {
						valid = true
						ast.Inspect(f.Type.Results, func(n ast.Node) bool {
							if id, ok := n.(*ast.Ident); ok && id.Name == "any" {
								keyAny[id] = true
							}
							return true
						})
					}
				}
				if !valid {
					issue("native list key captures authority")
				}
			}
			return true
		})
		directCalls := map[ast.Expr]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				directCalls[call.Fun] = true
			}
			return true
		})
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt:
				issue("UI starts unowned async work")
			case *ast.InterfaceType, *ast.ChanType:
				issue("UI hides authority carrier")
			case *ast.Ident:
				if x.Name == "any" && !keyAny[x] || slices.Contains([]string{"error", "App", "session", "page", "prefs", "Store", "Repo", "Binding", "UICommandRequest"}, x.Name) {
					issue("UI retains business owner")
				}
			case *ast.Field:
				ast.Inspect(x.Type, func(n ast.Node) bool {
					if _, ok := n.(*ast.FuncType); ok {
						issue("UI stores callback")
					}
					return true
				})

			case *ast.TypeSpec:
				if columnLayoutAlias(x, aliases) {
					break
				}

				if structure, ok := x.Type.(*ast.StructType); ok {
					for _, field := range structure.Fields.List {
						typ := settingsType(field.Type, aliases)
						allowed := slices.Contains([]string{"string", "bool", "int", "uint8", "uint64", "float32", "ui.Color"}, typ)
						if model {
							allowed = allowed || slices.Contains([]string{"IntentKind", "Control", "Field", "Reading", "ColumnLayout", "stdwidgets.ListPosition", "[]string", "[]Choice", "[]Control", "[]MenuItem", "[]Condition", "[]GroupMark", "[]Record", "[]TextRange", "[]Edge", "[]Badge", "[]Range", "[]ColumnWidth", "[]NamedControl"}, typ)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "GraphFocus" && name.Name == "Edges" && typ == "[]bool" || x.Name.Name == "Icon" && name.Name == "Image" && typ == "*ui.SVG" || x.Name.Name == "MenuSnapshot" && !name.IsExported() && map[string]string{"scope": "string", "failure": "string", "items": "[]MenuItem"}[name.Name] == typ || x.Name.Name == "Snapshot" && !name.IsExported() && map[string]string{"doc": "historyrow.Document", "commitStyle": "CommitStyle", "badges": "map[string][]Badge", "rowByOID": "map[string]int", "firstFocusedChild": "[]int", "parentLinks": "[]parentLink", "commitFocus": "[]uint8", "focus": "[]GraphFocus", "find": "FindMatcher", "values": "Values", "rows": "[]Row", "style": "Style", "icons": "[]Icon", "labels": "map[string]string"}[name.Name] == typ
								allowed = allowed || rowModel && x.Name.Name == "CommitStyle" && map[string]string{"Text": "historyrow.Format", "Now": "time.Time", "Palette": "[5]ui.Color", "Shared": "map[string]bool"}[name.Name] == typ
								allowed = allowed || findModel && x.Name.Name == "FindMatcher" && name.Name == "pattern" && typ == "*regexp.Regexp"
								allowed = allowed || x.Name.Name == "Style" && name.Name == "Avatars" && typ == "viewui.Avatars"
							}
						} else {
							allowed = allowed || slices.Contains([]string{"historyview.IntentKind", "historyview.Selection", "historyview.Reading", "[]Action", "[]Input", "historycommand.SelectionResult", "historycommand.Result"}, typ)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Input" && name.Name == "Element" && typ == "ui.Element"
								if !name.IsExported() {
									native := map[string]map[string]string{"ReadingSource": {"runtime": "*Runtime", "scene": "string"}, "Runtime": {"panes": "map[string]*pane"}, "pane": {"frame": "historyview.Snapshot", "values": "historyview.Values", "commands": "historycommand.Client", "menuCommands": "historycommand.Client", "spacingCommands": "historycommand.Client", "menu": "historyview.MenuSnapshot", "list": "ui.ListState", "anchor": "stdwidgets.ListAnchor", "columnResize": "stdwidgets.ColumnResize", "selected": "ui.Selection[string]", "graphScroll": "ui.ScrollState", "conditionScroll": "ui.ScrollState", "report": "Report", "composing": "map[string]bool", "queryObservation": "stdwidgets.Observation"}}
									allowed = allowed || native[x.Name.Name][name.Name] == typ || x.Name.Name == "hoverState" && slices.Contains([]string{"since", "away"}, name.Name) && typ == "time.Time"
									allowed = allowed || x.Name.Name == "pane" && name.Name == "hoverSeen" && typ == "time.Time" || x.Name.Name == "matchDetail" && name.Name == "matches" && typ == "[]historyview.TextRange"
								}
							}
						}
						if !allowed {
							issue("projection or report leaks authority field")
						}
					}
				}
				if x.Assign.IsValid() {
					issue("UI aliases authority")
				}
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI aliases callback")
				}
			case *ast.StarExpr:
				text := settingsType(x.X, aliases)
				if !(model && text == "ui.SVG" || findModel && text == "regexp.Regexp" || view && slices.Contains([]string{"Runtime", "pane", "ui.Context", "ui.Menu", "ui.Painter", "hoverState", "ReadingSource"}, text) || rel == "internal/historyui/subject.go" && nodePublicationText(x) == "*state") {
					issue("UI exposes writable pointer")
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && findModel && aliases[pkg.Name] == "xggit/internal/viewui" && !slices.Contains([]string{"MatchExcerptAround", "TextRange"}, x.Sel.Name) {
					issue("find model uses unreviewed view primitive")
				}
				if pkg, ok := x.X.(*ast.Ident); ok && rel == "internal/historyview/snapshot.go" && aliases[pkg.Name] == "xggit/internal/viewui" && x.Sel.Name != "Avatars" {
					issue("projection uses unreviewed view primitive")
				}
				if view {
					if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "xggit/internal/historycommand" && x.Sel.Name == "Bind" {
						issue("renderer constructs command callbacks")
					}
					if slices.Contains([]string{"Select", "Menu", "Choose"}, x.Sel.Name) {
						text := nodePublicationText(x)
						if strings.HasPrefix(text, "p.commands.") || strings.HasPrefix(text, "p.menuCommands.") || strings.HasPrefix(text, "p.spacingCommands.") {
							spacingInput := rel == "internal/historyui/spacing_dialog.go" && fn != nil && fn.Name.Name == "spacingDialog" && text == "p.spacingCommands.Choose"
							if !directCalls[x] || !spacingInput && !slices.Contains([]string{"p.commands.Select", "p.commands.Menu", "p.menuCommands.Choose"}, text) {
								issue("renderer aliases command authority")
							}
						}
					}
				}

				if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" {
					allowed := []string{"Color", "SVG", "ListPosition"}
					if view {
						allowed = []string{"Button", "TextInput", "InputText", "InputScroll", "Shift", "Cmd", "KeyBackspace", "KeySpace", "KeySlash", "Align", "Context", "Element", "ListState", "ScrollState", "Selection", "TableLayout", "Box", "Center", "InputCommand", "InputEvent", "KeyLeft", "KeyRight", "Menu", "Painter", "Path", "Rect", "RichText", "Row", "Table", "TableColumn", "Text", "ButtonBase", "Checkbox", "Column", "KeyEscape", "MenuButton", "Popover", "RoleButton", "Scroll", "ScrollHorizontal", "Color", "Icon", "InputKeyDown", "KeyDown", "KeyEnter", "KeyUp", "Span", "TextObservation", "Local", "Overlay", "RolePopup", "RGBA", "Start"}
					}
					spacingPrimitive := rel == "internal/historyui/spacing_dialog.go" && (x.Sel.Name == "Modal" || x.Sel.Name == "End" || x.Sel.Name == "PrimaryButton")
					if !slices.Contains(allowed, x.Sel.Name) && !spacingPrimitive {
						issue("UI uses unreviewed SDK entry")
					}
				}
				if view && slices.Contains([]string{"AutoFocus", "Window", "Application", "Services", "OpenURL", "WriteClipboard", "Exec", "Run", "ReadFile", "WriteFile", "Use", "Provide"}, x.Sel.Name) {
					issue("UI executes outside semantic port")
				}
			}
			return true
		})
		if fn != nil && model && fn.Name.Name == "ReadingIdentity" {
			if fn.Body == nil || len(fn.Body.List) != 2 || nodePublicationText(fn.Body.List[0]) != "r := s.values.Reading" || nodePublicationText(fn.Body.List[1]) != `return s.values.Projection, s.values.ComparisonView != "", Reading{Rows: r.Rows, Version: r.Version, GraphVersion: r.GraphVersion, ConditionVersion: r.ConditionVersion}` {
				issue("reading identity exposes mutable projection")
			}
		}
		if fn != nil && model && fn.Name.Name == "Values" {
			expected := "return cloneValues(s.values)"
			if nodePublicationText(fn.Recv.List[0].Type) == "MenuSnapshot" {
				expected = "cloneMenu(s.items)"
			}
			if !strings.Contains(nodePublicationText(fn.Body), expected) {
				issue("projection clone missing")
			}
		}
		if fn != nil && model {
			required := map[string][]string{"Reframe": {"cloneValues(values)", "slices.Clone(icons)", "maps.Clone(labels)"}, "New": {"cloneValues(values)", "cloneRow(rows[i])", "slices.Clone(icons)", "maps.Clone(labels)"}, "Values": {}, "Row": {"row = cloneRow(s.rows[index])", "row = s.commitRow(index)"}, "NewCommitRows": {"badges = maps.Clone(badges)", "cloneRow(Row{Badges: v})"}, "commitRow": {"d.Commit(i)", "row.Badges[j].Menu = cloneMenu(row.Badges[j].Menu)"}, "WithCommitFocus": {"slices.Clone(flags)"}, "WithGraphFocus": {"focus = slices.Clone(focus)", "focus[i].Edges = slices.Clone(focus[i].Edges)"}, "cloneRow": {"row.Edges = slices.Clone(row.Edges)", "row.Badges = slices.Clone(row.Badges)", "row.Badges[i].Menu = cloneMenu(row.Badges[i].Menu)", "cloneMenu(row.Menu)", "cloneMenu(row.AuthorMenu)"}, "cloneValues": {"v.Selected = slices.Clone(v.Selected)", "v.Reading.Columns.Order = slices.Clone(v.Reading.Columns.Order)", "v.Reading.Columns.Widths = slices.Clone(v.Reading.Columns.Widths)", "v.Conditions[i].Menu = cloneMenu(v.Conditions[i].Menu)"}}
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					issue("projection clone missing")
				}
			}
		}
	}
}
