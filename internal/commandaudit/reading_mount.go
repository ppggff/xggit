package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

// readingMounts pairs each mount with the only capture and release it may use.
var readingMounts = map[string][2]string{
	"a.searchMount":   {"(*page).captureSearchComponentPose", "a.searchUI.ReleaseScenes"},
	"a.blameMount":    {"(*page).captureBlameComponentPose", "a.blameUI.ReleaseScenes"},
	"a.fileBodyMount": {"(*page).captureBodyComponentPose", "a.fileBodyUI.ReleaseScenes"},
	"a.fileTreeMount": {"(*page).captureFilesComponentPose", "a.fileTreeUI.ReleaseScenes"},
	"a.historyMount":  {"(*page).captureHistoryComponentPose", "a.historyUI.ReleaseScenes"},
	"a.tagMount":      {"(*page).captureTagComponentPose", "a.pageUI.ReleaseTags"},
	"a.detailMount":   {"(*page).captureInfoComponentPose", "a.detailUI.Release"},
}

// readingMountSource keeps native reading scenes behind readingMount, which
// captures the outgoing page's position before the scene is dropped.
func readingMountSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "reading mount "+reason+": "+rel) }
	mounted := map[ast.Expr]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			name := callName(x.Fun)
			mount, show := strings.CutSuffix(name, ".show")
			mount, hidden := strings.CutSuffix(mount, ".releaseHidden")
			if pair, ok := readingMounts[mount]; ok && (show || hidden) && len(x.Args) >= 2 {
				capture, release := x.Args[len(x.Args)-2], x.Args[len(x.Args)-1]
				if nodePublicationText(capture) != pair[0] || nodePublicationText(release) != pair[1] {
					issue("pairs a component with another capture or release")
				}
				mounted[release] = true
			}
		case *ast.SelectorExpr:
			release := slices.Contains([]string{"ReleaseScenes", "ReleaseTags"}, x.Sel.Name) || nodePublicationText(x) == "a.detailUI.Release"
			if release && !mounted[x] {
				issue("released outside its capture order")
			}
		}
		return true
	})
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		body := nodePublicationText(fn.Body)
		if fn.Name.Name == "filesView" {
			moved, show := strings.Index(body, "p.captureFilesComponentPose()"), strings.Index(body, "a.fileTreeMount.show(")
			if show >= 0 && (moved < 0 || moved > show) {
				issue("moves the file tree scene before capture")
			}
		}
		if rel != "internal/app/reading_mount.go" {
			continue
		}
		capture, release := strings.Index(body, "capture(m.page)"), strings.Index(body, "release(")
		if release >= 0 && (capture < 0 || capture > release) {
			issue("releases a scene before capture")
		}
	}
}
