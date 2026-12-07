package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

// Closed renderer APIs cannot smuggle mutable authority through a named map,
// alias, behavioral error, callback or a new parameter on an approved method.
func closedRendererAPI(fn *ast.FuncDecl, aliases map[string]string, contract [2][]string) bool {
	if fn.Type.TypeParams != nil {
		return false
	}
	for i, fields := range []*ast.FieldList{fn.Type.Params, fn.Type.Results} {
		var got []string
		if fields != nil {
			for _, field := range fields.List {
				text := nodePublicationText(field.Type)
				for alias, path := range aliases {
					canonical := path[strings.LastIndex(path, "/")+1:]
					text = strings.ReplaceAll(text, alias+".", canonical+".")
				}
				for range max(1, len(field.Names)) {
					got = append(got, text)
				}
			}
		}
		if !slices.Equal(got, contract[i]) {
			return false
		}
	}
	return true
}
