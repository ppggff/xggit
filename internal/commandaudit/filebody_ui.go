package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func fileBodyUISource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/filebodyui/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "file body UI "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		aliases[name] = path
		if imp.Name != nil || !slices.Contains([]string{"fmt", "unicode/utf8", "unicode/utf16", "strconv", "strings", "slices", "xggit/internal/viewui", "xggit/internal/collaborationui", "github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor", "xggit/internal/filebodyview"}, path) {
			issue("imports authority")
		}
	}
	for _, decl := range file.Decls {
		// CloseFind/CloseGoTo are also immutable ReaderLabels string fields.
		// Admit only receivers whose every local binding is that closed value;
		// a shadowed or aliased SDK control still fails the action check.
		labels, otherBindings := map[string]bool{}, map[string]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			bind := func(names []*ast.Ident, values []ast.Expr) {
				for i, name := range names {
					if i < len(values) && nodePublicationText(values[i]) == "n.frame.Options().ReaderLabels" {
						labels[name.Name] = true
					} else {
						otherBindings[name.Name] = true
					}
				}
			}
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					if id, ok := lhs.(*ast.Ident); ok {
						var values []ast.Expr
						if i < len(x.Rhs) {
							values = []ast.Expr{x.Rhs[i]}
						}
						bind([]*ast.Ident{id}, values)
					}
				}
			case *ast.ValueSpec:
				bind(x.Names, x.Values)
			}
			return true
		})
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("retains global authority")
		}
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.IsExported() {
			contracts := map[string][2][]string{"New": {{}, {"*Runtime"}}, "RenderText": {{"*ui.Context", "filebodyview.Snapshot"}, {"Report"}}, "Render": {{"*ui.Context", "filebodyview.Snapshot"}, {"Report"}}, "Source": {{"string"}, {"Source"}}, "ViewportRows": {{"string", "int"}, {"[]int"}}, "Owns": {{"uint64"}, {"bool"}}, "Read": {{}, {"Report", "bool"}}, "Reading": {{"string"}, {"Report", "bool"}}, "ReadCommentInput": {{"string"}, {"collaborationui.InputCapture", "bool"}}, "ReleaseScenes": {{"[]string"}, {}}, "Focus": {{"string"}, {"bool"}}, "Reject": {{"string"}, {}}, "Focused": {{"string"}, {"bool"}}, "FocusWithin": {{"string"}, {"bool"}}}
			contract, ok := contracts[fn.Name.Name]
			if !ok || !closedRendererAPI(fn, aliases, contract) {
				issue("API hides authority")
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt, *ast.InterfaceType, *ast.ChanType:
				issue("retains hidden authority")
			case *ast.Ident:
				if slices.Contains([]string{"any", "App", "page", "session", "prefs", "Repo", "Store", "UICommandRequest"}, x.Name) {
					issue("retains business owner")
				}
			case *ast.TypeSpec:
				if x.Assign.IsValid() {
					issue("aliases authority")
				}
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("stores callback")
				}
				if st, ok := x.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						typ := settingsType(field.Type, aliases)
						for _, name := range field.Names {
							allowed := slices.Contains([]string{"string", "bool", "uint64", "float32", "filebodyview.Reading", "[]ReaderAction", "[]Input"}, typ)
							allowed = allowed || x.Name.Name == "CommentReport" && name.Name == "Actions" && typ == "[]collaborationui.Action" || (x.Name.Name == "native" && name.Name == "commentActions" || x.Name.Name == "Report" && name.Name == "Comments") && typ == "[]CommentReport"
							allowed = allowed || (x.Name.Name == "Input" && name.Name == "Element" || x.Name.Name == "Report" && slices.Contains([]string{"ToolbarSlot", "ContentSlot"}, name.Name)) && typ == "ui.Element"
							allowed = allowed || x.Name.Name == "Report" && name.Name == "MarkVisibility" && typ == "[]filebodyview.MarkStatus" ||
								x.Name.Name == "native" && name.Name == "markVisibility" && typ == "[]filebodyview.MarkStatus"
							allowed = allowed || x.Name.Name == "Source" && !name.IsExported() && name.Name == "runtime" && typ == "*Runtime"
							if !name.IsExported() {
								allowed = allowed || x.Name.Name == "Runtime" && name.Name == "recent" && typ == "[2]*preparedBody" || x.Name.Name == "preparedBody" && map[string]string{"image": "*ui.Bitmap", "source": "*editor.Buffer", "patch": "*stdreader.PreparedPatch", "eof": "[]filebodyview.EOFMarker"}[name.Name] == typ || x.Name.Name == "Runtime" && name.Name == "readers" && typ == "map[string]*native" || x.Name.Name == "native" && map[string]string{"prepared": "*preparedBody", "commentInput": "collaborationui.InputRuntime", "commentHeights": "map[string]float32", "frame": "filebodyview.Snapshot", "diffPaintedOptions": "filebodyview.Options", "code": "*stdreader.State", "diff": "*stdreader.DiffState", "viewport": "ui.Handle", "bitmap": "*ui.Bitmap", "imageScroll": "ui.ScrollState"}[name.Name] == typ
							}
							if !allowed {
								issue("report leaks native or business authority")
							}
						}
					}
				}
			case *ast.Field:
				ast.Inspect(x.Type, func(n ast.Node) bool {
					if _, ok := n.(*ast.FuncType); ok {
						issue("stores callback")
					}
					return true
				})
			case *ast.StarExpr:
				if !slices.Contains([]string{"Runtime", "native", "preparedBody", "editor.Buffer", "stdreader.PreparedPatch", "collaborationui.InputRuntime", "stdreader.State", "stdreader.DiffState", "stdreader.FindBar", "stdreader.GoToLineBar", "ui.Context", "ui.Painter", "ui.Menu", "ui.Bitmap", "stdreader.DiffSeparator", "composing", "f.Query()", "f.CaseSensitive()", "f.WholeWord()", "f.Regexp()", "f.InSelection()", "g.Text()"}, nodePublicationText(x.X)) {
					issue("exposes writable pointer")
				}
			case *ast.CallExpr:
				if selector, ok := x.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "ExpandRegionAt" {
					fn, ok := decl.(*ast.FuncDecl)
					if !ok || rel != "internal/filebodyui/expansion.go" || fn.Name.Name != "installExpansionGeometry" {
						issue("executes business reading action")
					}
				}
				if fn, ok := x.Fun.(*ast.SelectorExpr); ok && fn.Sel.Name == "Run" && (len(x.Args) != 1 || nodePublicationText(x.Args[0]) != "editor.ScrollCursorCenter") {
					issue("replays business reading action")
				}
			case *ast.SelectorExpr:
				labelField := false
				if id, ok := x.X.(*ast.Ident); ok && labels[id.Name] && !otherBindings[id.Name] && slices.Contains([]string{"CloseFind", "CloseGoTo"}, x.Sel.Name) {
					labelField = true
				}
				if !labelField && slices.Contains([]string{"ExpandUp", "ExpandDown", "ExpandAll", "ExpandRegion", "CollapseAll", "OpenFind", "CloseFind", "ConfigureFind", "EditFind", "SelectAllFind", "ConfigureGoTo", "ApplyGoTo", "CloseGoTo", "FindNext", "FindPrevious", "GoTo", "GoToHunk"}, x.Sel.Name) {
					issue("executes business reading action")
				}
				if id, ok := x.X.(*ast.Ident); ok {
					allowed := []string{}
					switch aliases[id.Name] {
					case "github.com/egoist/mygo/ui":
						allowed = []string{"Context", "Element", "Font", "Column", "InputEvent", "InputKeyDown", "Cmd", "Shift", "Ctrl", "Alt", "KeyF", "KeyG", "KeyH", "KeyE", "KeyL", "KeyEscape", "KeyEnter", "Local", "ButtonBase", "Row", "Box", "Icon", "Text", "ToggleBase", "Center", "Start", "RoleButton", "RoleStatus", "RoleToolbar", "RoleDialog", "Handle", "Bitmap", "ScrollState", "DecodeBitmap", "ShapeText", "Menu", "Segmented", "Stretch", "CursorPointer", "Scroll", "ScrollBoth", "Image", "Contain", "Painter", "Rect", "Color"}
					case "github.com/egoist/mygo/ui/editor":
						allowed = []string{"FindBar", "GoToLineBar", "DiffSplit", "DiffSide", "Binding", "NoCommand", "DiffOld", "State", "DiffState", "Buffer", "NewBuffer", "LanguageFor", "DiffClassic", "WhitespaceNone", "WhitespaceAll", "DiffLayout", "View", "DiffView", "ScrollCursorCenter", "DiffSeparator", "DiffAnnotation", "DiffNew", "DiffLineRange", "LineOutline"}
					default:
						allowed = nil
					}
					if allowed != nil && !slices.Contains(allowed, x.Sel.Name) {
						issue("uses unreviewed SDK authority " + x.Sel.Name)
					}
				}
				if slices.Contains([]string{"Window", "Services", "Application", "Provide", "Use", "ReadFile", "WriteFile", "OpenURL", "WriteClipboard"}, x.Sel.Name) {
					issue("executes outside semantic port")
				}
			}
			return true
		})
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "installExpansionGeometry" {
			body := nodePublicationText(fn.Body)
			for _, guard := range []string{`hint.Kind != "expand"`, "hint.Version != values.ReadingVersion", "hint.FromVersion != n.readingVersion", `n.kind != "diff"`, `values.Kind != "diff"`, "n.diffPaintedDocument != values.DocumentID", "n.diffPaintedVersion != hint.FromVersion", "n.diffPaintedOptions != frame.Options()", "n.frame.Values().DocumentID != values.DocumentID", "!n.diff.ExpandRegionAt", "!slices.Equal(n.diff.SnapshotReading().Revealed, frame.Reading().Diff.Revealed)", "n.stagedExpansionVersion = hint.Version"} {
				if !strings.Contains(body, guard) {
					issue("native expansion geometry guard missing " + guard)
				}
			}
		}
	}
}
