package app

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
)

// Same-scope file reads keep the actual live reader and outline mounted. The
// old snapshot changes input instances, disables controls and resets list state.
func TestFileSwitchPendingKeepsLiveDetailPixels(t *testing.T) {
	for _, theme := range []string{"accent-light", "accent-dark"} {
		t.Run(theme, func(t *testing.T) {
			a, s, p := operationFixture(t)
			a.theme = appTheme(theme)
			p.commit = gitread.Commit{OID: "old", Message: "Old selection"}
			p.comparison = gitread.Comparison{Old: "parent", New: "old"}
			p.files = []gitread.File{{Path: "src/a.go", Status: "M"}, {Path: "src/b.go", Status: "M"}}
			p.buildTree()
			setFileIdentity(p, p.files[0])
			setBodySourceFixture(p, textCode(p.currentPath, []byte("package old\n")))
			p.preview = 1
			rememberDetail(p)
			// A subsequent user filter and summary choice must not jump back
			// to the last successful file's snapshot during another file read.
			p.fileFilter, p.infoOpen = "src", true
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.detailView(c, s, p) }, 900, 400)
			settleKeyboard(tt)
			before := append([]byte(nil), tt.Image().Pix...)
			input, _ := tt.Find("文件过滤")
			p.fileJob.busy = true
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
			p.fileJob.busy = false
			setFileIdentity(p, p.files[1])
			setBodySourceFixture(p, textCode(p.currentPath, []byte("package new\n")))
			p.preview = 1
			rememberDetail(p)
			settleKeyboard(tt)
			if !tt.HasText("b.go") || tt.HasText("更新详情…") || p.fileFilter != "src" {
				t.Fatal("new file not applied atomically or filter changed")
			}
		})
	}
}

func TestFileSelectBusySaveCancelAndLatestRequest(t *testing.T) {
	a, p, wait := readingFixture(t)
	tt := ui.NewTester(a.view, 900, 640)
	settleKeyboard(tt)
	oldPath, oldBody := p.currentPath, p.body
	before := capturePage(p)
	// The fixture deliberately queues UI completions, so this frame is taken
	// while a real Git worker may have finished but has not published its data.
	started := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	if started.Status != "accepted" || !p.fileJob.busy {
		t.Fatal("file read did not start", started)
	}
	settleKeyboard(tt)
	if p.currentPath != oldPath || p.body != oldBody || tt.HasText("更新详情…") {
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
	themeRun(t, a, "page.cancel", uiCommandArgs{})
	if p.fileJob.busy || p.currentPath != oldPath || p.body != oldBody {
		t.Fatal("cancel discarded retained content")
	}
	readRun(t, a, wait, "file.select", uiCommandArgs{Path: "other.txt"})
	settleKeyboard(tt)
	if p.currentPath != "other.txt" || p.body == oldBody || !p.hasSource() {
		t.Fatal("latest successful selection did not replace the reader")
	}
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	if q.currentPath != oldPath || q.fileJob.busy || q.detailJob.busy {
		t.Fatal("restore replayed the pending selection")
	}
	// Retained old content never means content commands target the requested
	// new file while that file is still loading.
	p.preview = 1
	p.fileJob.busy = true
	if result := a.ExecuteUICommand(a.pageCommandRequest("content.find", `{"target":"source","query":"pending"}`)); result.Status != "rejected" {
		t.Fatal("content command accepted a pending file target")
	}
	p.fileJob.busy = false
}
