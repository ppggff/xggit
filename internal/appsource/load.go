// Package appsource loads the production host with its compiler-resolved types
// for the navigation inventory and command-boundary audit.
package appsource

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const Path = "xggit/internal/app"

type Package struct {
	FileSet        *token.FileSet
	Files          []*ast.File
	Info           *types.Info
	IgnoredGoFiles []string
	Host           *types.Package
}

func Load(root string, tags ...string) (*Package, error) {
	// Use the same toolchain and build tags as the app. Reading compiler
	// exports lets go/types distinguish workspace selection from command execution.
	args := []string{"list", "-deps", "-export", "-json=ImportPath,Export,Dir,GoFiles,IgnoredGoFiles"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), append(args, "./internal/app")...)
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	files := token.NewFileSet()
	var sources []*ast.File
	var ignored []string
	exports := map[string]string{}
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg struct {
			ImportPath, Export, Dir string
			GoFiles, IgnoredGoFiles []string
		}
		if err := decoder.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		exports[pkg.ImportPath] = pkg.Export
		if pkg.ImportPath == Path {
			ignored = pkg.IgnoredGoFiles
			for _, name := range pkg.GoFiles {
				f, err := parser.ParseFile(files, filepath.Join(pkg.Dir, name), nil, parser.SkipObjectResolution)
				if err != nil {
					return nil, err
				}
				sources = append(sources, f)
			}
		}
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("no production sources for %s", Path)
	}
	cfg := types.Config{Importer: importer.ForCompiler(files, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })}
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}, Instances: map[*ast.Ident]types.Instance{}}
	host, err := cfg.Check(Path, files, sources, info)
	if err != nil {
		return nil, err
	}
	return &Package{FileSet: files, Files: sources, Info: info, IgnoredGoFiles: ignored, Host: host}, nil
}
