package app

import (
	"fmt"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/files"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func directoryFixture() *page {
	p := newPage(&gitread.Repo{Path: "/repo"}, "history", "history")
	p.mode = 1
	p.Comparison.New = "one"
	d := files.NewDirectory(files.Read{Key: treeKey(p)})
	d = d.WithFolder("", []gitread.File{{Path: "src", Mode: "040000"}, {Path: "other", Mode: "040000"}, {Path: "top", Mode: "100644"}})
	p.files = p.files.WithDirectory(d, p.mode == 1)
	return p
}
func TestDirectoryModelIsShallowAndSnapshotsStayIndependent(t *testing.T) {
	p := directoryFixture()
	if p.files.Len() != 1 || len(p.files.Tree().Roots()) != 3 || p.fileRows("src") == nil {
		t.Fatal("unloaded directory lost disclosure", p.files.Tree().Roots(), p.files)
	}
	rememberDetail(p)
	old := p.detail.shown
	next := p.files.Directory()
	next = next.WithFolder("src", []gitread.File{{Path: "src/nested", Mode: "040000"}, {Path: "src/one.go", Mode: "100644"}})
	p.files = p.files.WithDirectory(next, p.mode == 1)
	if p.files.Len() != 2 || len(p.fileRows("src")) != 2 {
		t.Fatal("directory not published")
	}
	if old.files.Len() != 1 || len(old.fileRows("src")) != 0 || len(old.files.Directory().Folders()) != 1 {
		t.Fatal("snapshot mutated")
	}
	p.files = p.files.WithOptions(p.files.Options().WithFilter("one"))
	p.files = p.files.Arranged(p.mode == 1, true)
	if _, ok := p.files.Listed("src/one.go"); !ok {
		t.Fatal("loaded filter lost file")
	}
	if p.fileRows("other") == nil {
		t.Fatal("filter hid unqueried directory")
	}
	next = p.files.Directory()
	next = next.WithAll([]gitread.File{{Path: "other/unloaded.go", Mode: "100644"}, {Path: "src/one.go", Mode: "100644"}})
	p.files = p.files.WithOptions(p.files.Options().WithWhole(true))
	p.files = p.files.WithOptions(p.files.Options().WithFilter("unloaded"))
	p.files = p.files.WithDirectory(next, p.mode == 1)
	if _, ok := p.files.Listed("other/unloaded.go"); !ok || p.files.Tree().FileCount() != 1 {
		t.Fatal("whole-tree result missing")
	}
	p.files = p.files.WithOptions(p.files.Options().WithWhole(false))
	p.files = p.files.WithOptions(p.files.Options().WithFilter(""))
	p.files = p.files.WithDirectory(next, p.mode == 1)
	if p.files.Len() != 2 {
		t.Fatal("clearing global mode did not return to loaded directories")
	}
}
func TestDirectoryCacheVersionIsolationAndBound(t *testing.T) {
	p := directoryFixture()
	one := p.files.Directory()
	for i := 0; i < 5; i++ {
		p.Comparison.New = fmt.Sprint(i)
		p.files = p.files.WithDirectory(files.NewDirectory(files.Read{Key: treeKey(p)}), p.mode == 1)
	}
	if p.files.Kept(one.Key()) != nil {
		t.Fatal("cache unbounded")
	}
	before := p.files.Directory()
	a := &App{sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	j := &p.treeJob
	j.Seq = 4
	j.Busy = true
	a.completeTask(j, 3, func() { p.files = p.files.WithDirectory(one, p.mode == 1) }, nil, cmdkernel.DiscardCanceledRead)
	if p.files.Directory() != before {
		t.Fatal("late directory installed")
	}
	j.Stop()
	a.completeTask(j, 4, func() { p.files = p.files.WithDirectory(one, p.mode == 1) }, nil, cmdkernel.DiscardCanceledRead)
	if p.files.Directory() != before {
		t.Fatal("canceled directory installed")
	}
}
func TestDirectoryInputsSurvivePageRestore(t *testing.T) {
	p := directoryFixture()
	p.files = p.files.WithOptions(p.files.Options().WithWhole(true))
	p.files = p.files.WithOptions(filelist.LayoutChange(true, false).Apply(p.files.Options()))
	p.files = p.files.WithOptions(p.files.Options().WithFilter("needle"))
	p.currentPath = "src/deep/file"
	p.Side = 1
	p.files = p.files.Opening("src")
	saved := capturePage(p)
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	if q.Side != 1 || !q.files.Options().Whole() || !q.files.Options().Flat() || q.files.Options().Filter() != "needle" || q.detail.next.path != "src/deep/file" || !reflect.DeepEqual(saved.OpenDirs, capturePage(q).OpenDirs) {
		t.Fatal("restored tree intent changed", saved, capturePage(q))
	}
	if q.files.Directory() != nil {
		t.Fatal("saved Git metadata instead of view intent")
	}
}

func TestDirectoryCollapseCancelsHiddenChildButNotWholeSearch(t *testing.T) {
	p := directoryFixture()
	p.files = p.files.Opening("src/nested")
	p.editFilesReading(func(r *files.Reading) { r.Folder = "src/nested" })
	canceled := false
	p.treeJob = cmdexec.Slot{Busy: true, Cancel: func() { canceled = true }}
	a := &App{sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	a.maintainDirectoryReads()
	if !canceled || p.treeJob.Busy {
		t.Fatal("hidden child kept reading")
	}
	p.treeJob = cmdexec.Slot{Busy: true}
	p.editFilesReading(func(r *files.Reading) { r.Folder = "*" })
	p.editFilesReading(func(r *files.Reading) { r.All = true })
	a.maintainDirectoryReads()
	if !p.treeJob.Busy {
		t.Fatal("whole-commit search mistaken for collapsed directory")
	}
	p.files = p.files.Opening("src")
	if !p.files.Expanded("src/nested") {
		t.Fatal("expanded ancestor chain rejected")
	}
	p.files = p.files.Closing("src")
	if p.files.Expanded("src/nested") {
		t.Fatal("collapsed ancestor ignored")
	}
}

func TestHistoryRefreshPreservesDirectoryReadingIntent(t *testing.T) {
	p := directoryFixture()
	p.commit = gitread.Commit{OID: "one"}
	p.currentPath = "src/file.go"
	p.Side = 1
	p.files = p.files.WithOptions(p.files.Options().WithWhole(true))
	p.files = p.files.WithOptions(filelist.LayoutChange(true, false).Apply(p.files.Options()))
	p.files = p.files.Opening("src")
	prepareHistoryRefresh(p)
	if p.listTarget() == nil {
		t.Fatal("refresh discarded detail")
	}
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, *p.listTarget())
	if q.mode != 1 || q.Side != 1 || q.detail.next.path != "src/file.go" || !q.files.Options().Whole() || !q.files.Options().Flat() || !q.files.Opened("src") {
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
