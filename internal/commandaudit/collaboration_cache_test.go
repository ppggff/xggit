package commandaudit

import (
	"strings"
	"testing"
)

func TestCollaborationCacheIdentityHasOnlyConfiguredReadCapability(t *testing.T) {
	for _, name := range []string{"collaborationIndexKeyForProjection", "maintainCollaborationIndex"} {
		root := t.TempDir()
		writeSource(t, root, "collaboration_index.go", "package app\nfunc(a *App) "+name+"(){a.configuredExecutionForLocation(path)}")
		r, e := Scan(root)
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "page restore capability escapes") {
			t.Fatal("configured read rejected")
		}
		root = t.TempDir()
		writeSource(t, root, "collaboration_index.go", "package app\nfunc(a *App) "+name+"(){a.snapshotReadResources(path)}")
		r, e = Scan(root)
		if e != nil {
			t.Fatal(e)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "page restore capability escapes") {
			t.Fatal("identity helper gained execution binding authority")
		}
	}
}
