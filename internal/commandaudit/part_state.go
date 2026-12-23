package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// Packages or files that hold the state of one part of a page. Each names
// everything it may use from other packages.
var partStates = map[string]map[string][]string{
	"internal/readwait/": {},
	"internal/blamestate/": {
		"math":                             {"IsInf"},
		"github.com/egoist/mygo/ui/editor": {"Token"},
		"xggit/internal/blameview":         {"Document", "DocumentValues", "NewDocument", "Row", "Delivery"},
		"xggit/internal/gitread":           {"BlameLine"},
		"xggit/internal/readwait":          {"Wait", "Phase"},
		"xggit/internal/stdwidgets":        {"ListPosition"},
	},
	"internal/historyread/draft.go": {
		"strconv":                {"Atoi"},
		"xggit/internal/gitread": {"HistoryFilter", "HistoryTerm", "Query"},
	},
}

// A part holds values: it cannot reach the App, a task or a component, and only
// its methods change what it holds.
func partStateSource(r *Report, rel string, file *ast.File) {
	for root, allowed := range partStates {
		if !strings.HasPrefix(rel, root) {
			continue
		}
		issue := func(reason string) { r.Violations = append(r.Violations, "Part state "+reason+": "+rel) }
		names := map[string][]string{}
		for _, imp := range file.Imports {
			path := literal(imp.Path)
			uses, ok := allowed[path]
			if imp.Name != nil || !ok {
				issue("imports authority " + path)
				continue
			}
			names[path[strings.LastIndex(path, "/")+1:]] = uses
		}
		types, changed := map[string]bool{}, map[string]bool{}
		receivers, declared := map[ast.Node]bool{}, map[ast.Node]bool{}
		for _, decl := range file.Decls {
			switch x := decl.(type) {
			case *ast.GenDecl:
				if x.Tok == token.VAR {
					issue("declares a mutable global")
				}
				for _, spec := range x.Specs {
					if spec, ok := spec.(*ast.TypeSpec); ok {
						types[spec.Name.Name] = true
					}
				}
			case *ast.FuncDecl:
				declared[x.Type] = true
				if x.Recv == nil {
					continue
				}
				star, ok := x.Recv.List[0].Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				receivers[star], changed[nodePublicationText(star.X)] = true, true
				if self := x.Recv.List[0].Names; len(self) == 1 {
					ast.Inspect(x, func(n ast.Node) bool {
						if star, ok := n.(*ast.StarExpr); ok && nodePublicationText(star.X) == self[0].Name {
							receivers[star] = true
						}
						return true
					})
				}
			}
		}
		for name := range changed {
			if !types[name] {
				issue("changes " + name + " away from its fields")
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeSpec:
				if x.TypeParams != nil {
					issue("hides a type behind a parameter")
				}
				if fields, ok := x.Type.(*ast.StructType); ok && changed[x.Name.Name] {
					for _, field := range fields.Fields.List {
						if len(field.Names) == 0 || slices.ContainsFunc(field.Names, func(id *ast.Ident) bool { return id.IsExported() }) {
							issue("lets others change " + x.Name.Name)
						}
					}
				}
			case *ast.FuncType:
				if x.TypeParams != nil {
					issue("hides a type behind a parameter")
				}
				if !declared[x] {
					issue("holds a capability")
				}
			case *ast.Ident:
				if x.Name == "any" || x.Name == "error" {
					issue("holds a capability")
				}
			case *ast.StarExpr:
				if !receivers[x] {
					issue("holds a capability")
				}
			case *ast.InterfaceType, *ast.ChanType, *ast.GoStmt:
				issue("holds a capability")
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok {
					if uses, imported := names[id.Name]; imported && !slices.Contains(uses, x.Sel.Name) {
						issue("uses authority " + id.Name + "." + x.Sel.Name)
					}
				}
			}
			return true
		})
	}
}
