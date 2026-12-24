package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func directoryFixture() *page {
	p := newPage(&gitread.Repo{Path: "/repo"}, "history", "history")
	p.mode = 1
	p.comparison.New = "one"
	d := newDirectoryTree(treeKey(p))
	d.dirs[""] = []gitread.File{{Path: "src", Mode: "040000"}, {Path: "other", Mode: "040000"}, {Path: "top", Mode: "100644"}}
	p.publishDirectory(d)
	return p
}
func TestDirectoryModelIsShallowAndSnapshotsStayIndependent(t *testing.T) {
	p := directoryFixture()
	if len(p.files) != 1 || len(p.roots) != 3 || p.children["src"] == nil {
		t.Fatal("unloaded directory lost disclosure", p.roots, p.files)
	}
	rememberDetail(p)
	old := p.detail.shown
	next := p.directory.copy()
	next.dirs["src"] = []gitread.File{{Path: "src/nested", Mode: "040000"}, {Path: "src/one.go", Mode: "100644"}}
	p.publishDirectory(next)
	if len(p.files) != 2 || len(p.children["src"]) != 2 {
		t.Fatal("directory not published")
	}
	if len(old.files) != 1 || len(old.children["src"]) != 0 || len(old.directory.dirs) != 1 {
		t.Fatal("snapshot mutated")
	}
	p.fileOptions = p.fileOptions.WithFilter("one")
	p.buildTree()
	if _, ok := p.fileMap["src/one.go"]; !ok {
		t.Fatal("loaded filter lost file")
	}
	if p.children["other"] == nil {
		t.Fatal("filter hid unqueried directory")
	}
	next = p.directory.copy()
	next.full = []gitread.File{{Path: "other/unloaded.go", Mode: "100644"}, {Path: "src/one.go", Mode: "100644"}}
	next.fullLoaded = true
	p.fileOptions = p.fileOptions.WithWhole(true)
	p.fileOptions = p.fileOptions.WithFilter("unloaded")
	p.publishDirectory(next)
	if _, ok := p.fileMap["other/unloaded.go"]; !ok || len(p.fileMap) != 1 {
		t.Fatal("whole-tree result missing")
	}
	p.fileOptions = p.fileOptions.WithWhole(false)
	p.fileOptions = p.fileOptions.WithFilter("")
	p.publishDirectory(next)
	if len(p.files) != 2 {
		t.Fatal("clearing global mode did not return to loaded directories")
	}
}
func TestDirectoryCacheVersionIsolationAndBound(t *testing.T) {
	p := directoryFixture()
	one := p.directory
	for i := 0; i < 5; i++ {
		p.comparison.New = fmt.Sprint(i)
		p.publishDirectory(newDirectoryTree(treeKey(p)))
	}
	if len(p.directoryCache) != 4 || p.directoryCache[one.key] != nil {
		t.Fatal("cache unbounded")
	}
	before := p.directory
	a := &App{sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	j := &p.treeJob
	j.Seq = 4
	j.Busy = true
	a.completeTask(j, 3, func() { p.publishDirectory(one) }, nil, cmdkernel.DiscardCanceledRead)
	if p.directory != before {
		t.Fatal("late directory installed")
	}
	j.Stop()
	a.completeTask(j, 4, func() { p.publishDirectory(one) }, nil, cmdkernel.DiscardCanceledRead)
	if p.directory != before {
		t.Fatal("canceled directory installed")
	}
}
func TestDirectoryInputsSurvivePageRestore(t *testing.T) {
	p := directoryFixture()
	p.fileOptions = p.fileOptions.WithWhole(true)
	p.fileOptions = filelist.LayoutChange(true, false).Apply(p.fileOptions)
	p.fileOptions = p.fileOptions.WithFilter("needle")
	p.currentPath = "src/deep/file"
	p.side = 1
	p.openDirs.Add("src")
	saved := capturePage(p)
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	if q.side != 1 || !q.fileOptions.Whole() || !q.fileOptions.Flat() || q.fileOptions.Filter() != "needle" || q.detail.next.path != "src/deep/file" || !reflect.DeepEqual(saved.OpenDirs, capturePage(q).OpenDirs) {
		t.Fatal("restored tree intent changed", saved, capturePage(q))
	}
	if q.directory != nil {
		t.Fatal("saved Git metadata instead of view intent")
	}
}

func TestDirectoryCollapseCancelsHiddenChildButNotWholeSearch(t *testing.T) {
	p := directoryFixture()
	p.openDirs.Add("src/nested")
	p.directoryLoading = "src/nested"
	canceled := false
	p.treeJob = cmdexec.Slot{Busy: true, Cancel: func() { canceled = true }}
	a := &App{sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	a.maintainDirectoryReads()
	if !canceled || p.treeJob.Busy {
		t.Fatal("hidden child kept reading")
	}
	p.treeJob = cmdexec.Slot{Busy: true}
	p.directoryLoading = "*"
	p.directoryReadFull = true
	a.maintainDirectoryReads()
	if !p.treeJob.Busy {
		t.Fatal("whole-commit search mistaken for collapsed directory")
	}
	p.openDirs.Add("src")
	if !directoryExpanded(p, "src/nested") {
		t.Fatal("expanded ancestor chain rejected")
	}
	p.openDirs.Remove("src")
	if directoryExpanded(p, "src/nested") {
		t.Fatal("collapsed ancestor ignored")
	}
}

func TestHistoryRefreshPreservesDirectoryReadingIntent(t *testing.T) {
	p := directoryFixture()
	p.commit = gitread.Commit{OID: "one"}
	p.currentPath = "src/file.go"
	p.side = 1
	p.fileOptions = p.fileOptions.WithWhole(true)
	p.fileOptions = filelist.LayoutChange(true, false).Apply(p.fileOptions)
	p.openDirs.Add("src")
	prepareHistoryRefresh(p)
	if p.listTarget() == nil {
		t.Fatal("refresh discarded detail")
	}
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, *p.listTarget())
	if q.mode != 1 || q.side != 1 || q.detail.next.path != "src/file.go" || !q.fileOptions.Whole() || !q.fileOptions.Flat() || !q.openDirs.Has("src") {
		t.Fatal("refresh reset directory state", p.listTarget())
	}
}

func TestRestoredDirectoryHighlightsCurrentFile(t *testing.T) {
	p := directoryFixture()
	p.currentPath = "top"
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 300, 400)
	tt.Frame()
	pose, ok := a.fileTreeUI.Reading(a.fileTreeScene(a.current(), p))
	if !ok || pose.Cursor != "top" {
		t.Fatal("restored file not selected", pose.Cursor)
	}
}
