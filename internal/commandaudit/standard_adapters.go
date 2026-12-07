package commandaudit

import (
	"go/ast"
	"path"
	"slices"
	"strings"
)

// Adapters share the UI's existing authority. Projection packages can name only
// detached snapshot types. App models can calculate a plan without mounting a view.
func adapterMembers(pkg, adapter string) string {
	switch adapter {
	case "xggit/internal/stdreader":
		switch pkg {
		case "app", "commandview", "filebodyview", "logview":
			return "ReadingState DiffReadingState ReadingOrigin DiffHunkRange DiffRegion"
		case "readingcontrol", "filereading":
			return "FindSummaryCache FindOptions ReadingControl State DiffState ReadingState DiffHunkRange DiffRegion"
		case "filebodyui":
			return "PreparedPatch PreparePatch State DiffState ReadingState View DiffView FindBar GoToLineBar DiffSeparator LineOutline"
		case "commandui", "logui":
			return "State DiffState ReadingState View DiffView FindBar GoToLineBar DiffSeparator LineOutline"
		}
	case "xggit/internal/stdwidgets":
		switch pkg {
		case "app", "blameview", "connectionview", "historyview", "logview", "filetreeview", "navigationview", "operationsview", "searchview":
			return "ListPosition"
		case "viewui":
			return "Observation TextField"
		case "collaborationui":
			return "ListAnchor ContainVerticalScroll Observation TextField ListPosition SnapshotPosition RestorePosition PointerHeld"
		case "shellui", "detailui", "filebodyui":
			return "PointerHeld"
		case "historyui", "filetreeui":
			return "ListAnchor ListPosition SnapshotPosition RestorePosition PointerHeld Observation ColumnResize"
		case "logui", "blameui", "operationsui", "connectionui", "searchui", "navigationui":
			return "ListAnchor ListPosition SnapshotPosition RestorePosition PointerHeld Observation"
		}
	}
	return ""
}

func permittedAdapterPackage(rel, dep string) bool {
	return adapterMembers(path.Base(path.Dir(rel)), dep) != ""
}

func standardAdapterSource(r *Report, rel string, file *ast.File) {
	pkg := path.Base(path.Dir(rel))
	own := pkg == "stdreader" || pkg == "stdwidgets"
	adapters := map[string]string{}
	for _, imp := range file.Imports {
		dep := literal(imp.Path)
		if own && (imp.Name != nil || !slices.Contains([]string{"fmt", "maps", "math", "regexp", "slices", "sort", "strconv", "strings", "unicode/utf8", "github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor"}, dep)) {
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
			if dep, ok := adapters[id.Name]; ok && !slices.Contains(strings.Fields(adapterMembers(pkg, dep)), sel.Sel.Name) {
				r.Violations = append(r.Violations, "unreviewed standard UI adapter capability: "+rel+":"+sel.Sel.Name)
			}
		}
		if own && slices.Contains([]string{"Window", "Services", "Application", "OpenURL", "ReadClipboard", "WriteClipboard", "ReadBitmapFile", "Provide", "Use"}, sel.Sel.Name) {
			r.Violations = append(r.Violations, "standard UI adapter reaches native service: "+rel+":"+sel.Sel.Name)
		}
		return true
	})
}
