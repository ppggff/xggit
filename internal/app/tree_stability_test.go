package app

import "xggit/internal/stdwidgets"

import (
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestDetailSnapshotOwnsTreeRowsAndExpansion(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = []gitread.File{{Path: "old/one.go"}, {Path: "old/two.go"}}
	p.buildTree()
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	p.openDirs.Add("old")
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 300, 400)
	rememberDetail(p)
	snapshot := p.detail.shown
	p.files = []gitread.File{{Path: "new/file.go"}}
	p.buildTree()
	tt.Frame()
	// A snapshot may be rendered after the live data has changed.
	st := ui.NewTester(func(c *ui.Context) { a.filesView(c, snapshot) }, 300, 400)
	st.Frame()
	if snapshot.roots[0] != "old" {
		t.Fatalf("snapshot row overwritten by live tree: %q", snapshot.roots[0])
	}
	snapshot.openDirs.Remove("old")
	if !p.openDirs.Has("old") {
		t.Fatal("snapshot expansion mutated live tree")
	}
}

func TestTreeScopeTransitionsWithDeepScroll(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "history", "history")
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	small := []gitread.File{{Path: "src/changed.go", Status: "M"}}
	large := make([]gitread.File, 15362)
	for i := range large {
		large[i] = gitread.File{Path: fmt.Sprintf("files/%05d.go", i)}
	}
	p.fileOptions = filelist.LayoutChange(true, false).Apply(p.fileOptions)
	p.files = small
	p.buildTree()
	display := p
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, display) }, 280, 400)
	for cycle := 0; cycle < 3; cycle++ {
		rememberDetail(p)
		display = p.detail.shown
		tt.Frame()
		p.files = large
		p.buildTree()
		display = p
		tt.Frame()
		p.restoreFilesPosition(stdwidgets.ListPosition{Row: 15000}, "")
		tt.Frame()
		rememberDetail(p)
		display = p.detail.shown
		tt.Frame()
		p.files = small
		p.buildTree()
		display = p
		tt.Frame()
		if len(p.roots) != 1 || p.roots[0] != "src/changed.go" {
			t.Fatal("small scope retained stale tree identity")
		}
	}
}

func TestTaskFailureCleanupDoesNotApplyOnCancellation(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.currentPath = "old.go"
	cleanup := func() { p.currentPath = "" }
	j := &cmdexec.Slot{}
	applyTaskResult(j, cleanup, context.Canceled, cmdkernel.DiscardCanceledRead)
	if p.currentPath != "old.go" || j.Err != "" {
		t.Fatal("canceled cleanup altered content")
	}
	applyTaskResult(j, cleanup, errors.New("missing tree"), cmdkernel.DiscardCanceledRead)
	if p.currentPath != "" || j.Err != "missing tree" {
		t.Fatal("failed tree retained stale file identity")
	}
}

func TestCanceledDetailIsNotTreatedAsLoaded(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.commit = gitread.Commit{OID: "old"}
	p.comparison = gitread.Comparison{Old: "parent", New: "old"}
	rememberDetail(p)
	if !detailMatchesSnapshot(p) {
		t.Fatal("completed detail not recognized")
	}
	p.commit.OID = "new"
	p.comparison.New = "new"
	p.detailJob.Busy = false
	if detailMatchesSnapshot(p) {
		t.Fatal("canceled new selection accepted old file contents")
	}
	rememberDetail(p)
	p.mode = 1
	if detailMatchesSnapshot(p) {
		t.Fatal("unloaded file-tree mode accepted change-tree contents")
	}
}
