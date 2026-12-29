package commandaudit

import (
	"go/ast"
	"path"
	"slices"
	"strings"
)

// Adapters share the UI's existing authority. Projection packages can name only
// detached snapshot types. App models can calculate a plan without mounting a view.
func adapterMembers(rel, adapter string) string {
	if rel == "internal/feature/compare/controls.go" && adapter == "xggit/internal/stdwidgets" {
		return "ListPosition"
	}
	pkg := path.Base(path.Dir(rel))
	switch adapter {
	case "xggit/internal/stdreader":
		switch pkg {
		case "palette":
			return "ReadingState"
		case "app", "commandview", "filebodyview", "logs", "logview":
			return "ReadingState DiffReadingState ReadingOrigin DiffHunkRange DiffRegion"
		case "body":
			return "ReadingState DiffReadingState DiffHunkRange DiffRegion"
		case "workspacecodec":
			return "ReadingState DiffReadingState ReadingOrigin"
		case "filecontent":
			return "DiffHunkRange"
		case "filereading":
			return "FindSummaryCache ReadingControl State DiffState ReadingState DiffHunkRange DiffRegion DiffRangeOptions"
		case "readingcontrol":
			return "FindSummaryCache FindOptions ReadingControl State DiffState ReadingState DiffHunkRange DiffRegion"
		case "filebodyui":
			return "PreparedPatch PreparePatch State DiffState ReadingState View DiffView FindBar GoToLineBar DiffSeparator LineOutline"
		case "commandui", "logui":
			return "State DiffState ReadingState View DiffView FindBar GoToLineBar DiffSeparator LineOutline"
		}
	case "xggit/internal/stdwidgets":
		switch pkg {
		case "workspacecodec", "app", "files", "history", "blame", "blameview", "connectionview", "historyview", "logs", "logview", "filetreeview", "navigationview", "operationsview", "search", "searchview":
			return "ListPosition"
		case "viewui":
			return "Observation TextField"
		case "collaborationui":
			return "ListAnchor ContainVerticalScroll Observation TextField ListPosition SnapshotPosition RestorePosition PointerHeld"
		case "shellui", "filebodyui", "detailui":
			return "PointerHeld GuardedClick"
		case "historyui", "filetreeui":
			return "ListAnchor ListPosition SnapshotPosition RestorePosition PointerHeld Observation ColumnResize"
		case "logui", "operationsui", "connectionui":
			return "ListAnchor ListPosition SnapshotPosition RestorePosition PointerHeld Observation"
		case "catalog", "operations", "versions", "sidebar", "navigator":
			return "ListPosition"
		case "blameui", "searchui", "navigationui":
			return "ListAnchor ListPosition SnapshotPosition RestorePosition PointerHeld Observation GuardedClick"
		}
	}
	return ""
}

func permittedAdapterPackage(rel, dep string) bool {
	return adapterMembers(rel, dep) != ""
}

func standardAdapterSource(r *Report, rel string, file *ast.File) {
	fixedToolbarKeys(r, rel, file)
	pkg := path.Base(path.Dir(rel))
	own := pkg == "stdreader" || pkg == "stdwidgets"
	adapters := map[string]string{}
	for _, imp := range file.Imports {
		dep := literal(imp.Path)
		// Only the find bar inspects the standard library's typed regex parse error.
		parseError := rel == "internal/stdreader/bars.go" && dep == "regexp/syntax"
		if own && (imp.Name != nil || !parseError && !slices.Contains([]string{"fmt", "maps", "math", "regexp", "slices", "sort", "strconv", "strings", "unicode/utf8", "github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor"}, dep)) {
			r.Violations = append(r.Violations, "standard UI adapter imports external authority: "+rel+":"+dep)
		}
		if dep != "xggit/internal/stdreader" && dep != "xggit/internal/stdwidgets" {
			continue
		}
		if imp.Name != nil || !permittedAdapterPackage(rel, dep) {
			r.Violations = append(r.Violations, "unreviewed standard UI adapter import: "+rel+":"+dep)
		}
		adapters[path.Base(dep)] = dep
	}
	if !own && len(adapters) == 0 {
		return
	}
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok {
			if dep, ok := adapters[id.Name]; ok && !slices.Contains(strings.Fields(adapterMembers(rel, dep)), sel.Sel.Name) {
				r.Violations = append(r.Violations, "unreviewed standard UI adapter capability: "+rel+":"+sel.Sel.Name)
			}
		}
		if own && slices.Contains([]string{"Window", "Services", "Application", "OpenURL", "ReadClipboard", "WriteClipboard", "ReadBitmapFile", "Provide", "Use"}, sel.Sel.Name) {
			r.Violations = append(r.Violations, "standard UI adapter reaches native service: "+rel+":"+sel.Sel.Name)
		}
		return true
	})
}

// Fixed controls may use page, document and slot identities. Projection
// versions and availability belong to the gesture guard.
func fixedToolbarKeys(r *Report, rel string, file *ast.File) {
	fixed := map[string][]string{
		"internal/shellui/runtime.go":      {"RenderHeader", "button", "headerClick"},
		"internal/blameui/runtime.go":      {"toolbar"},
		"internal/searchui/widgets.go":     {"toolbar", "records", "control"},
		"internal/filebodyui/bars.go":      {"barButton", "findPanel", "gotoPanel"},
		"internal/detailui/runtime.go":     {"comparisonSwapButton"},
		"internal/navigationui/sidebar.go": {"Sidebar", "sidebarActions"},
	}[rel]
	if len(fixed) == 0 {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !slices.Contains(fixed, fn.Name.Name) {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || method.Sel.Name != "Key" {
				return true
			}
			key := call.Args[0]
			// Resolve a local key variable written with := in this lexical scope.
			if id, ok := key.(*ast.Ident); ok && id.Obj != nil {
				if assignment, ok := id.Obj.Decl.(*ast.AssignStmt); ok && len(assignment.Rhs) == 1 {
					key = assignment.Rhs[0]
				}
			}
			ast.Inspect(key, func(n ast.Node) bool {
				field, ok := n.(*ast.SelectorExpr)
				if ok && (strings.HasSuffix(field.Sel.Name, "Token") || slices.Contains([]string{"Disabled", "Enabled", "Selected", "Generation"}, field.Sel.Name)) {
					r.Violations = append(r.Violations, "fixed toolbar key depends on command state: "+rel+":"+fn.Name.Name)
					return false
				}
				return true
			})
			return true
		})
	}
}
