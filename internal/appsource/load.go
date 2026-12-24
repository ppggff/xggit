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
	"slices"
	"strings"
)

const Path = "xggit/internal/app"

// Owns reports whether path is one of the packages that may hold commands,
// page state or tasks: the host, the command kernel, executions and the features.
func Owns(path string) bool {
	return path == Path || strings.HasPrefix(path+"/", "xggit/internal/cmdkernel/") || strings.HasPrefix(path+"/", "xggit/internal/cmdexec/") || strings.HasPrefix(path+"/", "xggit/internal/feature/")
}

type Package struct {
	Path           string
	FileSet        *token.FileSet
	Files          []*ast.File
	Info           *types.Info
	IgnoredGoFiles []string
	Host           *types.Package
}

// File names one of the package's files relative to the repository.
func (p *Package) File(name string) string {
	return strings.TrimPrefix(p.Path, "xggit/") + "/" + filepath.Base(name)
}

// Load returns the host package.
func Load(root string, tags ...string) (*Package, error) {
	packages, err := load(root, "./internal/app", func(path string) bool { return path == Path }, tags)
	if err != nil {
		return nil, err
	}
	return packages[0], nil
}

// LoadOwned returns every package Owns reports, the host last.
func LoadOwned(root string, tags ...string) ([]*Package, error) {
	return load(root, "./internal/...", Owns, tags)
}

// LoadPackages returns the packages at the given import paths.
func LoadPackages(root string, paths []string) ([]*Package, error) {
	return load(root, "./internal/...", func(path string) bool { return slices.Contains(paths, path) }, nil)
}

func load(root, pattern string, want func(string) bool, tags []string) ([]*Package, error) {
	// Use the same toolchain and build tags as the app. Reading compiler
	// exports lets go/types distinguish workspace selection from command execution.
	args := []string{"list", "-deps", "-export", "-json=ImportPath,Export,Dir,GoFiles,IgnoredGoFiles"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), append(args, pattern)...)
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	files := token.NewFileSet()
	exports := map[string]string{}
	var packages []*Package
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		var listed struct {
			ImportPath, Export, Dir string
			GoFiles, IgnoredGoFiles []string
		}
		if err := decoder.Decode(&listed); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		exports[listed.ImportPath] = listed.Export
		if !want(listed.ImportPath) {
			continue
		}
		pkg := &Package{Path: listed.ImportPath, FileSet: files, IgnoredGoFiles: listed.IgnoredGoFiles}
		for _, name := range listed.GoFiles {
			f, err := parser.ParseFile(files, filepath.Join(listed.Dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			pkg.Files = append(pkg.Files, f)
		}
		packages = append(packages, pkg)
	}
	if len(packages) == 0 {
		return nil, fmt.Errorf("no production sources for %s", pattern)
	}
	shared := importer.ForCompiler(files, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })
	for _, pkg := range packages {
		pkg.Info = &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}, Instances: map[*ast.Ident]types.Instance{}}
		cfg := types.Config{Importer: shared}
		if pkg.Host, err = cfg.Check(pkg.Path, files, pkg.Files, pkg.Info); err != nil {
			return nil, err
		}
	}
	return packages, nil
}
