package commandaudit

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// Package dependencies, rather than view-function naming, protect application
// process authority. A new helper/UI package cannot become a hidden import
// bridge. Formal startup/restart owners must be admitted explicitly when wired.
func applicationProcessDependencies(root string) ([]string, error) {
	graph := map[string]map[string]bool{}
	var violations []string
	const processPackage = "xggit/internal/appexec"
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		owner := "xggit/" + filepath.ToSlash(filepath.Dir(rel))
		if graph[owner] == nil {
			graph[owner] = map[string]bool{}
		}
		for _, imp := range file.Imports {
			dependency := literal(imp.Path)
			graph[owner][dependency] = true
			const navigation = "xggit/internal/workspacenav"
			if owner == navigation && dependency != "iter" && dependency != "slices" && dependency != "sync/atomic" {
				violations = append(violations, "workspace navigation acquired a service dependency: "+rel+":"+dependency)
			}
			if dependency == navigation && owner != "xggit/internal/app" && rel != "internal/feature/workspace/tabs.go" && !strings.Contains(rel, "/testdata/") {
				violations = append(violations, "workspace navigation used outside the application host: "+rel)
			}
			if dependency == updateControlPackage && owner != updatesFeature {
				violations = append(violations, "update control used outside its feature: "+rel)
			}
			if dependency == updateExecutionPackage && !slices.Contains([]string{updatesFeature, updateControlPackage}, owner) && rel != "internal/app/updates_pages.go" {
				violations = append(violations, "update execution used outside its owners: "+rel)
			}
			if (dependency == processPackage || strings.HasPrefix(dependency, processPackage+"/")) && owner != processPackage && !strings.HasPrefix(owner, processPackage+"/") && owner != restartFeature && rel != "internal/app/native_process_host.go" {
				violations = append(violations, "unowned application process dependency: "+rel+":"+dependency)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, origin := range []string{processPackage, "xggit/internal/selfupdate", "xggit/internal/updateexec"} {
		seen := map[string]bool{}
		var visit func(string, []string)
		visit = func(owner string, chain []string) {
			if seen[owner] {
				return
			}
			seen[owner] = true
			dependencies := make([]string, 0, len(graph[owner]))
			for name := range graph[owner] {
				dependencies = append(dependencies, name)
			}
			slices.Sort(dependencies)
			for _, dependency := range dependencies {
				path := append(append([]string(nil), chain...), dependency)
				if dependency == "github.com/egoist/mygo/ui" || strings.HasPrefix(dependency, "github.com/egoist/mygo/ui/") || appsource.Owns(dependency) || strings.HasPrefix(dependency, "xggit/internal/app/") {
					violations = append(violations, "execution dependency reaches UI authority: "+strings.Join(path, " -> "))
					continue
				}
				if strings.HasPrefix(dependency, "xggit/internal/") {
					visit(dependency, path)
				}
			}
		}
		visit(origin, []string{origin})
	}
	return violations, nil
}
