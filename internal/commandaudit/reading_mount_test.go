package commandaudit

import (
	"strings"
	"testing"
)

func TestReadingMountOwnsSceneRelease(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"workspace_state.go", `func(a *App)endWorkspaceFrame(){a.fileTreeUI.ReleaseScenes(nil);a.fileTreeMount.page.captureFilesComponentPose()}`, "released outside its capture order"},
		{"workspace_state.go", `func(a *App)endWorkspaceFrame(){a.historyUI.ReleaseScenes(nil)}`, "released outside its capture order"},
		{"tag_host.go", `func(a *App)tagView(){a.pageUI.ReleaseTags([]string{"x"})}`, "released outside its capture order"},
		{"detail_host.go", `func(a *App)detailView(){a.detailUI.Release(nil)}`, "released outside its capture order"},
		{"helper.go", `func(a *App)helper(){drop:=a.blameUI.ReleaseScenes;drop(nil)}`, "released outside its capture order"},
		{"helper.go", `func(a *App)helper(){a.otherMount.show(p,scene,(*page).captureBlameComponentPose,a.blameUI.ReleaseScenes)}`, "released outside its capture order"},
		{"history_reading.go", `func(a *App)historyView(){a.historyMount.show(p,scene,(*page).captureBlameComponentPose,a.historyUI.ReleaseScenes)}`, "pairs a component with another capture or release"},
		{"workspace_state.go", `func(a *App)endWorkspaceFrame(){a.historyMount.releaseHidden(func(*page){},a.historyUI.ReleaseScenes)}`, "pairs a component with another capture or release"},
		{"workspace_state.go", `func(a *App)endWorkspaceFrame(){a.tagMount.releaseHidden((*page).captureTagComponentPose,a.blameUI.ReleaseScenes)}`, "pairs a component with another capture or release"},
		{"filetree_reading.go", `func(a *App)filesView(){a.fileTreeMount.show(p,scene,(*page).captureFilesComponentPose,a.fileTreeUI.ReleaseScenes)}`, "moves the file tree scene before capture"},
		{"reading_mount.go", `func(m *readingMount)show(){release(nil);capture(m.page)}`, "releases a scene before capture"},
		{"reading_mount.go", `func(m *readingMount)releaseHidden(){release(nil)}`, "releases a scene before capture"},
		{"blame_host.go", `func(a *App)blameView(){a.blameMount.show(p,scene,(*page).captureBlameComponentPose,a.blameUI.ReleaseScenes)}`, ""},
		{"reading_mount.go", `func(m *readingMount)releaseHidden(){capture(m.page);release(nil)}`, ""},
	} {
		t.Run(tc.file+"/"+tc.source, func(t *testing.T) {
			root := t.TempDir()
			writeSource(t, root, "base.go", fixture)
			writeSource(t, root, tc.file, "package app\n"+tc.source)
			report, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			issues := strings.Join(report.Violations, "\n")
			if tc.want == "" && strings.Contains(issues, "reading mount") || !strings.Contains(issues, tc.want) {
				t.Fatal("unexpected reading mount review", issues)
			}
		})
	}
}
