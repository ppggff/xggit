package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// The virtual table may hold only value data. In particular, importing the
// Git value types here must never introduce a Repo, executor, or I/O method.
func historyRowSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/historyrow/") {
		return
	}
	issue := func() { r.Violations = append(r.Violations, "history row document escapes detached values: "+rel) }
	for _, imp := range file.Imports {
		if imp.Name != nil || !slices.Contains([]string{"fmt", "maps", "regexp", "slices", "time", "xggit/internal/gitread", "xggit/internal/graph"}, literal(imp.Path)) {
			issue()
		}
	}
	api := map[string][2][]string{
		"WithLocate":        {{"map[string]struct{}", "bool", "map[string]gitread.Commit"}, {"Document"}},
		"Highlight":         {{"string"}, {"bool"}},
		"WithSearch":        {{"[]map[string]gitread.Commit", "map[string]*regexp.Regexp"}, {"Document"}},
		"FieldMatches":      {{"string", "string"}, {"[][]int"}},
		"FromPublished":     {{"graph.Layout", "*graph.CommitIndex", "map[string]bool", "map[string]bool", "*regexp.Regexp", "*regexp.Regexp"}, {"Document"}},
		"Freeze":            {{"graph.Layout", "map[string]bool", "map[string]bool", "*regexp.Regexp", "*regexp.Regexp"}, {"Document"}},
		"Count":             {{}, {"int"}},
		"Index":             {{"string"}, {"int", "bool"}},
		"OID":               {{"int"}, {"string"}},
		"Commit":            {{"int"}, {"gitread.Commit"}},
		"Lane":              {{"int"}, {"string", "int", "int", "bool", "bool", "bool"}},
		"ParentLink":        {{"int"}, {"int", "int", "bool"}},
		"HasChildIndex":     {{}, {"bool"}},
		"FirstRelatedChild": {{"int", "[]uint8"}, {"int"}},
		"ColorIndex":        {{"string"}, {"int"}},
		"ColorSlot":         {{"int"}, {"int"}},
		"EdgeWithTarget":    {{"int", "int"}, {"graph.Edge", "int"}},
		"EdgeCount":         {{"int"}, {"int"}},
		"Edge":              {{"int", "int"}, {"graph.Edge"}},
		"Matches":           {{"string", "bool"}, {"[][]int"}},
		"RelativeTime":      {{"int64", "time.Time"}, {"string"}},
		"Date":              {{"gitread.Commit", "time.Time"}, {"string"}},
		"Person":            {{"gitread.Commit"}, {"string"}},
		"FirstMessageMatch": {{"string"}, {"int", "int"}},
	}
	for _, decl := range file.Decls {
		if g, ok := decl.(*ast.GenDecl); ok && g.Tok == token.VAR {
			issue()
		}
		if f, ok := decl.(*ast.FuncDecl); ok && f.Name.IsExported() {
			contract, ok := api[f.Name.Name]
			if !ok || !closedRendererAPI(f, nil, contract) {
				issue()
			}
			if f.Name.Name == "Commit" && !strings.Contains(nodePublicationText(f.Body), "slices.Clone(c.Parents)") {
				issue()
			}
			if f.Name.Name == "ColorIndex" && strings.Join(strings.Fields(nodePublicationText(f.Body)), " ") != "{ return graph.ColorIndex(key) }" {
				issue()
			}
			if f.Name.Name == "ColorSlot" && strings.Join(strings.Fields(nodePublicationText(f.Body)), " ") != "{ return d.layout.ColorSlot(i) }" {
				issue()
			}
			// Focus flags are borrowed only by this scalar layout query.
			if f.Name.Name == "FirstRelatedChild" && strings.Join(strings.Fields(nodePublicationText(f.Body)), " ") != "{ return d.layout.FirstRelatedChild(parent, flags) }" {
				issue()
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok {
					switch id.Name {
					case "gitread":
						if x.Sel.Name != "Commit" {
							issue()
						}
					case "graph":
						if !slices.Contains([]string{"Layout", "Edge", "CommitIndex", "IndexRows", "ColorIndex"}, x.Sel.Name) {
							issue()
						}
					case "time":
						if x.Sel.Name != "Time" && x.Sel.Name != "Unix" {
							issue()
						}
					}
				}
			case *ast.TypeSpec:
				if x.Assign.IsValid() {
					issue()
				}
				if x.Name.Name == "Document" {
					if body, ok := x.Type.(*ast.StructType); ok {
						for _, field := range body.Fields.List {
							for _, name := range field.Names {
								if name.IsExported() {
									issue()
								}
							}
						}
					}
				}
			case *ast.GoStmt, *ast.ChanType, *ast.InterfaceType:
				issue()
			case *ast.StructType:
				for _, field := range x.Fields.List {
					if !slices.Contains([]string{"bool", "string", "int64", "graph.Layout", "*graph.CommitIndex", "map[string]bool", "map[string]struct{}", "map[string]gitread.Commit", "*regexp.Regexp", "[]map[string]gitread.Commit", "map[string]*regexp.Regexp"}, nodePublicationText(field.Type)) {
						issue()
					}
				}
			}
			return true
		})
	}
}
