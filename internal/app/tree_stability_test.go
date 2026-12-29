package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestDetailSnapshotOwnsTreeRowsAndExpansion(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = p.files.WithFiles([]gitread.File{{Path: "old/one.go"}, {Path: "old/two.go"}}, p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	p.files = p.files.Opening("old")
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 300, 400)
	rememberDetail(p)
	snapshot := p.detail.shown
	p.files = p.files.WithFiles([]gitread.File{{Path: "new/file.go"}}, p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
	tt.Frame()
	// A snapshot may be rendered after the live data has changed.
	st := ui.NewTester(func(c *ui.Context) { a.filesView(c, snapshot) }, 300, 400)
	st.Frame()
	if snapshot.files.Tree().Roots()[0] != "old" {
		t.Fatalf("snapshot row overwritten by live tree: %q", snapshot.files.Tree().Roots()[0])
	}
	snapshot.files = snapshot.files.Closing("old")
	if !p.files.Opened("old") {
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
	p.files = p.files.WithOptions(filelist.LayoutChange(true, false).Apply(p.files.Options()))
	p.files = p.files.WithFiles(small, p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
	display := p
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, display) }, 280, 400)
	for cycle := 0; cycle < 3; cycle++ {
		rememberDetail(p)
		display = p.detail.shown
		tt.Frame()
		p.files = p.files.WithFiles(large, p.Mode() == 1)
		p.files = p.files.Arranged(p.Mode() == 1, true)
		display = p
		tt.Frame()
		p.files = p.files.MovedTo(stdwidgets.ListPosition{Row: 15000}, "")
		tt.Frame()
		rememberDetail(p)
		display = p.detail.shown
		tt.Frame()
		p.files = p.files.WithFiles(small, p.Mode() == 1)
		p.files = p.files.Arranged(p.Mode() == 1, true)
		display = p
		tt.Frame()
		if len(p.files.Tree().Roots()) != 1 || p.files.Tree().Roots()[0] != "src/changed.go" {
			t.Fatal("small scope retained stale tree identity")
		}
	}
}

func TestTaskFailureCleanupDoesNotApplyOnCancellation(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.installPageState(p.WithPath("old.go"))
	cleanup := func() { p.installPageState(p.WithPath("")) }
	j := &cmdexec.Slot{}
	cmdexec.ApplyTaskResult(j, cleanup, context.Canceled, cmdkernel.DiscardCanceledRead)
	if p.CurrentPath() != "old.go" || j.Err != "" {
		t.Fatal("canceled cleanup altered content")
	}
	cmdexec.ApplyTaskResult(j, cleanup, errors.New("missing tree"), cmdkernel.DiscardCanceledRead)
	if p.CurrentPath() != "" || j.Err != "missing tree" {
		t.Fatal("failed tree retained stale file identity")
	}
}

func TestCanceledDetailIsNotTreatedAsLoaded(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.installPageState(p.WithCommit(gitread.Commit{OID: "old"}))
	p.installPageState(p.WithComparison(gitread.Comparison{Old: "parent", New: "old"}))
	rememberDetail(p)
	if !detailMatchesSnapshot(p) {
		t.Fatal("completed detail not recognized")
	}
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = "new"
		p.installPageState(p.WithCommit(updatedCommit))
	}
	{
		updatedComparison := p.Comparison()
		updatedComparison.New = "new"
		p.installPageState(p.WithComparison(updatedComparison))
	}
	p.detailJob.Busy = false
	if detailMatchesSnapshot(p) {
		t.Fatal("canceled new selection accepted old file contents")
	}
	rememberDetail(p)
	p.installPageState(p.WithMode(1))
	if detailMatchesSnapshot(p) {
		t.Fatal("unloaded file-tree mode accepted change-tree contents")
	}
}
