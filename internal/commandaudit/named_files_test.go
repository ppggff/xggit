package commandaudit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A rule that names a file does nothing once that file is gone, so a file that
// moves has to take its rules along.
func TestRulesNameFilesThatExist(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			path, _, _ := strings.Cut(literal(lit), ":")
			if strings.HasPrefix(path, "app/") || strings.HasPrefix(path, "feature/") {
				path = "internal/" + path
			}
			if !strings.HasPrefix(path, "internal/") || !strings.HasSuffix(path, ".go") || strings.Contains(path, "*") {
				return true
			}
			named++
			if _, err := os.Stat(filepath.Join("..", "..", path)); err != nil {
				t.Error(name, "has a rule for", path, "which is gone")
			}
			return true
		})
	}
	if named < 100 {
		t.Error("found only", named, "named files")
	}
}
