package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestCLIInvocationArchitecture(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	consumers := map[string]bool{
		"runTyped": false, "parseArgs": false, "parseObject": false,
		"runGuide": false, "runFeedback": false, "beginUsage": false,
	}
	parses := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if _, checked := consumers[fn.Name.Name]; checked {
				for _, arg := range fn.Type.Params.List {
					if ident, ok := arg.Type.(*ast.Ident); ok && ident.Name == "cliInvocation" {
						consumers[fn.Name.Name] = true
					}
					if arr, ok := arg.Type.(*ast.ArrayType); ok {
						if ident, ok := arr.Elt.(*ast.Ident); ok && ident.Name == "string" {
							t.Errorf("%s accepts raw argv", fn.Name.Name)
						}
					}
				}
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.SelectorExpr:
					if ident, ok := n.X.(*ast.Ident); ok && ident.Name == "os" && n.Sel.Name == "Args" && fn.Name.Name != "main" {
						t.Errorf("%s bypasses CLI invocation", fn.Name.Name)
					}
				case *ast.CallExpr:
					if ident, ok := n.Fun.(*ast.Ident); ok && ident.Name == "parseInvocation" {
						parses++
						if fn.Name.Name != "runCLI" {
							t.Errorf("%s reinterprets CLI arguments", fn.Name.Name)
						}
					}
				}
				return true
			})
		}
	}
	if parses != 1 {
		t.Errorf("production calls to the argument parser = %d, want 1", parses)
	}
	for name, found := range consumers {
		if !found {
			t.Errorf("%s does not consume the shared invocation", name)
		}
	}
}
