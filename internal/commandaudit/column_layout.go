package commandaudit

import (
	"go/ast"
	"strings"
)

// A table's view and its renderer hold column layouts in the shape that
// internal/tablecolumns gives them.
const columnLayouts = "xggit/internal/tablecolumns"

// columnLayoutUse reports whether the import may be there: the view names the
// layout, and the renderer copies what its table shows.
func columnLayoutUse(rel string, imp *ast.ImportSpec) bool {
	return imp.Name == nil && literal(imp.Path) == columnLayouts && (strings.HasSuffix(rel, "view/snapshot.go") || strings.HasSuffix(rel, "ui/runtime.go"))
}

func columnLayoutAlias(x *ast.TypeSpec, aliases map[string]string) bool {
	typ := settingsType(x.Type, aliases)
	return x.Assign.IsValid() && aliases["tablecolumns"] == columnLayouts && (x.Name.Name == "ColumnWidth" && typ == "tablecolumns.Width" || x.Name.Name == "ColumnLayout" && typ == "tablecolumns.Layout")
}
