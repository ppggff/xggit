package app

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui"
)

// Same-scope file reads keep the actual live reader and outline mounted. The
// old snapshot changes input instances, disables controls and resets list state.
func TestFileSwitchPendingKeepsLiveDetailPixels(t *testing.T) {
	for _, theme := range []string{"accent-light", "accent-dark"} {
		t.Run(theme, func(t *testing.T) {
			a, s, p := operationFixture(t)
			a.colors = colors.New(theme, nil)
			p.installPageState(p.WithCommit(gitread.Commit{OID: "old", Message: "Old selection"}))
			p.installPageState(p.WithComparison(gitread.Comparison{Old: "parent", New: "old"}))
			p.files = p.files.WithFiles([]gitread.File{{Path: "src/a.go", Status: "M"}, {Path: "src/b.go", Status: "M"}}, p.Mode() == 1)
			p.files = p.files.Arranged(p.Mode() == 1, true)
			setFileIdentity(p, p.files.Files()[0])
			setBodySourceFixture(p, textCode(p.CurrentPath(), []byte("package old\n")))
			p.installPageState(p.WithPreview(1))
			rememberDetail(p)
			// A subsequent user filter and summary choice must not jump back
			// to the last successful file's snapshot during another file read.
			p.files, p.info = p.files.WithOptions(p.files.Options().WithFilter("src")), p.info.WithInfo(true)
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.detailView(c, s, p) }, 900, 400)
			settleKeyboard(tt)
			before := append([]byte(nil), tt.Image().Pix...)
			input, _ := tt.Find("文件过滤")
			p.fileJob.Busy = true
			settleKeyboard(tt)
			if tt.HasText("更新详情…") || !tt.HasText("a.go") {
				t.Fatal("file read replaced live detail with a loading snapshot")
			}
			if !bytes.Equal(before, tt.Image().Pix) {
				t.Fatal("pending file read repainted/dimmed or moved retained detail")
			}
			if err := tt.Click("文件过滤"); err != nil {
				t.Fatal(err)
			}
			settleKeyboard(tt)
			if !tt.Focused("文件过滤") {
				t.Fatal("file filter disabled while only the reader is changing", input)
			}
			p.fileJob.Busy = false
			setFileIdentity(p, p.files.Files()[1])
			setBodySourceFixture(p, textCode(p.CurrentPath(), []byte("package new\n")))
			p.installPageState(p.WithPreview(1))
			rememberDetail(p)
			settleKeyboard(tt)
			if !tt.HasText("b.go") || tt.HasText("更新详情…") || p.files.Options().Filter() != "src" {
				t.Fatal("new file not applied atomically or filter changed")
			}
		})
	}
}

func TestVisibleFileClickKeepsFileTreeViewport(t *testing.T) {
	for _, mode := range []string{"changes", "tree"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			if mode == "tree" {
				readRun(t, a, wait, "detail.mode", compareExample{Mode: mode})
			}
			// Insert enough fixture rows to expose unwanted centering. Both files
			// participating in the click and the read come from the real Git fixture.
			rows := make([]gitread.File, 150)
			for i := range rows {
				rows[i] = gitread.File{Path: fmtFileTreePath(i), Status: "M", Mode: "100644"}
			}
			rows[50].Path, rows[51].Path = p.CurrentPath(), "other.txt"
			if mode == "tree" {
				directory := p.files.Directory()
				directory = directory.WithFolder("", rows)
				p.files = p.files.WithDirectory(directory, p.Mode() == 1)
			} else {
				p.files = p.files.WithFiles(rows, p.Mode() == 1)
				p.files = p.files.Arranged(p.Mode() == 1, true)
			}
			rememberDetail(p)
			p.files = p.files.MovedTo(stdwidgets.ListPosition{Row: 50}, p.CurrentPath())
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.detailView(c, a.current(), p) }, 900, 400)
			settleKeyboard(tt)
			before, top := p.fileTreeViewport()
			projection, directory := p.files.Generation(), p.files.Directory()
			order := a.commands.Len()
			if err := tt.Click("other.txt"); err != nil {
				t.Fatal(err)
			}
			settleKeyboard(tt)
			if pos, path := p.fileTreeViewport(); pos != before || path != top || a.commands.Len() != order+1 || !p.fileJob.Busy {
				t.Fatal("click moved the list or failed to start the file read", before, top, pos, path)
			}
			command, _ := a.UICommandResult(a.commands.RequestID(order))
			if result := wait(command); result.Status != "completed" {
				t.Fatal(result)
			}
			settleKeyboard(tt)
			if pos, path := p.fileTreeViewport(); pos != before || path != top || p.files.Generation() != projection || p.files.Directory() != directory || p.CurrentPath() != "other.txt" {
				t.Fatal("file publication moved or rebuilt the outline", pos, path, p.CurrentPath())
			}
		})
	}
}

func TestDetailModeKeepsIndependentFileTreeReading(t *testing.T) {
	a, p, wait := readingFixture(t)
	p.files = p.files.MovedTo(stdwidgets.ListPosition{Row: 1}, "other.txt")
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "deep", Expanded: cmdexec.Bool(true)})
	p.files = p.files.MovedTo(stdwidgets.ListPosition{Row: 1}, "deep")
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "changes"})
	if _, path := p.fileTreeViewport(); path != "other.txt" || p.files.Opened("deep") {
		t.Fatal("changes adopted file tree reading state", path)
	}
	restored := restorePresentationPage(t, p)
	if other := restored.files.Left(1, restored.Comparison()); other == nil || other.Anchor != "deep" || len(other.OpenDirs) != 1 || other.OpenDirs[0] != "deep" {
		t.Fatal("inactive mode reading was not restored", other)
	}
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	if _, path := p.fileTreeViewport(); path != "deep" || !p.files.Opened("deep") {
		t.Fatal("file tree reading was lost after round trip", path)
	}
}

func TestFileSelectBusySaveCancelAndLatestRequest(t *testing.T) {
	a, p, wait := readingFixture(t)
	tt := ui.NewTester(a.view, 900, 640)
	settleKeyboard(tt)
	oldPath, oldBody := p.CurrentPath(), p.fileBody.Model()
	before := capturePage(p)
	// The fixture deliberately queues UI completions, so this frame is taken
	// while a real Git worker may have finished but has not published its data.
	started := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	if started.Status != "accepted" || !p.fileJob.Busy {
		t.Fatal("file read did not start", started)
	}
	settleKeyboard(tt)
	if p.CurrentPath() != oldPath || p.fileBody.Model() != oldBody || tt.HasText("更新详情…") {
		t.Fatal("pending read replaced old identity/reader")
	}
	data, err := json.Marshal(capturePage(p))
	if err != nil {
		t.Fatal(err)
	}
	var saved savedPage
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.CurrentPath != before.CurrentPath || !reflect.DeepEqual(saved.Comparison, before.Comparison) {
		t.Fatal("workspace persisted an uncommitted file request")
	}
	themeRun(t, a, "page.cancel", cmdexec.Empty{})
	if p.fileJob.Busy || p.CurrentPath() != oldPath || p.fileBody.Model() != oldBody {
		t.Fatal("cancel discarded retained content")
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	settleKeyboard(tt)
	if p.CurrentPath() != "other.txt" || p.fileBody.Model() == oldBody || !p.hasSource() {
		t.Fatal("latest successful selection did not replace the reader")
	}
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	if q.CurrentPath() != oldPath || q.fileJob.Busy || q.detailJob.Busy {
		t.Fatal("restore replayed the pending selection")
	}
	// Retained old content never means content commands target the requested
	// new file while that file is still loading.
	p.installPageState(p.WithPreview(1))
	p.fileJob.Busy = true
	if result := a.ExecuteUICommand(a.pageCommandRequest("content.find", `{"target":"source","query":"pending"}`)); result.Status != "rejected" {
		t.Fatal("content command accepted a pending file target")
	}
	p.fileJob.Busy = false
}
