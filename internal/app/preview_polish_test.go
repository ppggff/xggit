package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/body"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestPreviewPolishImageFitAndScrolling(t *testing.T) {
	a, p, wait := previewReadingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "pixel.png"})
	readRun(t, a, wait, "file.view", displayExample{Mode: "preview"})
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 345, 345)
	settleKeyboard(tt)
	if !tt.HasText("4 × 4 px") {
		t.Fatal(tt.Texts())
	}
	tt.Scroll(120, 225, 420, 0)
	settleKeyboard(tt)
	tt.Scroll(120, 225, 0, 205)
	settleKeyboard(tt)
	x, y := p.fileBodyImagePosition()
	if x < 200 || y < 150 {
		t.Fatal("did not pan both axes", x, y)
	}
	if err := tt.Click("适合窗口"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	result := mustUICommandResult(t, a, a.commands.LatestID())
	if result.CommandID != "image.zoom" || result.Status != "completed" || !p.fileBody.Fit() || !a.UIState().Repositories[0].Pages[0].ImageFit {
		t.Fatal(result.CommandID, result.Status, p.fileBody.Fit())
	}
	if x, y := p.fileBodyImagePosition(); x != 0 || y != 0 {
		t.Fatal("fit still clipped", x, y)
	}
	if fresh := restorePresentationPage(t, p); !fresh.fileBody.Fit() || fresh.fileBody.Zoom() != p.fileBody.Zoom() {
		t.Fatal("fit lost on restore")
	}
	if !checkpoints.reading.Decoded(checkpoints.reading.Encoded(*captureReading(p))).ImageFit {
		t.Fatal("codec dropped fit")
	}
	if err := tt.Click("缩小"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if p.fileBody.Fit() || p.fileBody.Zoom() >= .47 || p.fileBody.Zoom() < .25 {
		t.Fatal("zoom-out enlarged fitted bitmap", p.fileBody.Zoom())
	}
	readRun(t, a, wait, "image.zoom", displayExample{Direction: "reset"})
	settleKeyboard(tt)
	if p.fileBody.Fit() || p.fileBody.Zoom() != 1 {
		t.Fatal("reset", p.fileBody.Fit(), p.fileBody.Zoom())
	}
}

func TestPreviewPolishColorSearchAndKeyboard(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", themeExample{Target: "macos-dark"})
	tt := ui.NewTester(a.themeEditorView, 730, 490)
	if err := tt.Click("搜索颜色"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	settleKeyboard(tt)
	row, ok := tt.Find(themeShown(a).Role)
	if !ok || row.H < 15 || !tt.Focused("搜索颜色") || a.themes.Saved(a.themeHost()).Y == 0 {
		t.Fatal("selected role clipped", themeShown(a).Role, row)
	}
	original := themeShown(a).Draft.Colors["ui.Background"]
	for _, hex := range []string{original, strings.TrimPrefix(strings.ToUpper(original), "#"), original + "ff"} {
		themeRun(t, a, "theme.filter", themeExample{Query: cmdexec.Text(hex)})
		found := false
		for _, role := range themeReport(a).VisibleRoles {
			found = found || role == "ui.Background"
		}
		if !found {
			t.Fatal(hex, themeReport(a).VisibleRoles)
		}
	}
	themeRun(t, a, "theme.filter", themeExample{Query: cmdexec.Text("status.added")})
	settleKeyboard(tt)
	if !tt.HasText("所有分组") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("颜色值"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	before, _ := tt.Find("保存并应用")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12")
	settleKeyboard(tt)
	after, _ := tt.Find("保存并应用")
	if themeReport(a).Valid || before.Y != after.Y || before.H == 0 {
		t.Fatal("validation moved controls", before, after)
	}
	themeRun(t, a, "theme.edit", themeExample{Role: "ui.Text", Color: original})
	if !strings.Contains(themeWarning(themeShown(a).Draft), "正文 / 背景 1.00") {
		t.Fatal(themeWarning(themeShown(a).Draft))
	}
}

func TestPreviewPolishTOCNavigation(t *testing.T) {
	a, p, wait := previewReadingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	readRun(t, a, wait, "file.view", displayExample{Mode: "preview"})
	run := func(q string) {
		readRun(t, a, wait, "markdown.toc", markdownInput{Visible: cmdexec.Bool(true), Query: cmdexec.Text(q)})
	}
	run("")
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 630, 415)
	for _, query := range []string{"", "Last"} {
		run(query)
		settleKeyboard(tt)
		if err := tt.Click("筛选标题"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		if query == "" {
			tt.Key(0, ui.KeyDown)
			settleKeyboard(tt)
		}
		n := a.commands.Len()
		tt.Key(0, ui.KeyEnter)
		settleKeyboard(tt)
		if a.commands.Len() != n+1 || p.fileBody.Outline().Open() {
			t.Fatal("wrong number of commands", query, a.commands.Len()-n, p.fileBody.Outline().Open())
		}
		result := mustUICommandResult(t, a, a.commands.RequestID(n))
		facts := presentationFacts(result, "reading.navigation.requested")
		if result.CommandID != "markdown.toc" || len(facts) != 1 || feature.PresentationFact.In(facts[0].After).Target != p.fileBody.Outline().Headings()[1].Start {
			t.Fatal(query, result.CommandID, facts)
		}
	}
	run("missing")
	settleKeyboard(tt)
	if err := tt.Click("清除筛选"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	settleKeyboard(tt)
	if p.fileBody.Outline().Filter() != "" || !p.fileBody.Outline().Open() {
		t.Fatal("did not clear in place")
	}
}

func TestPreviewPolishActivityScopeAndFixedHeader(t *testing.T) {
	a, s, _ := operationFixture(t)
	showActivity(a, true)
	for _, scope := range []string{"unstaged", "all", "untracked", "conflicts", "staged"} {
		p := newPage(s.repo, "未提交 · repo", "working")
		p.installPageState(p.WithScope(scope))
		p.fileJob = cmdexec.Slot{Busy: true, Seq: 7}
		s.pages.Append(p)
	}
	jobs := a.activityJobs()
	if len(jobs) != 5 || jobs[0].Context == jobs[1].Context {
		t.Fatal(jobs)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.activityPanel(c, a.activityJobs()) }, 355, 290)
	settleKeyboard(tt)
	b, _ := tt.Find("关闭活动面板")
	tt.Scroll(150, 130, 0, 500)
	settleKeyboard(tt)
	u, ok := tt.Find("关闭活动面板")
	if !ok || u.H == 0 || b.Y != u.Y {
		t.Fatal(b, u)
	}
}

func TestPreviewPolishSubmoduleAndBell(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.prefs.History = 380
	p.fileBody = p.fileBody.WithNotice(&gitread.SubmoduleInfo{Initialized: true, Dirty: true, HasRecorded: true, Recorded: strings.Repeat("1", 40), LocalHead: strings.Repeat("2", 40), Path: p.CurrentPath()}, p.fileBody.Large(), p.fileBody.Size(), p.fileBody.DiffSize())
	p.installPageState(p.WithPreview(1))
	tt := ui.NewTester(a.view, 1010, 625)
	settleKeyboard(tt)
	box, ok := tt.Find("复制本地 HEAD")
	if !ok || box.W == 0 || box.X+box.W > 960 {
		t.Fatal(box, tt.Texts())
	}
	if err := tt.Click("复制本地 HEAD"); err != nil || tt.Clipboard() != p.fileBody.Module().LocalHead {
		t.Fatal(err, a.error, tt.Clipboard())
	}
	settleKeyboard(tt)
	if err := tt.Click("收起通知"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	settleKeyboard(tt)
	bell, ok := tt.Find("通知记录")
	if !ok || bell.X < 950 || bell.Y < 575 {
		t.Fatal("bell moved", bell)
	}
	if err := tt.Click("通知记录"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !tt.HasText("暂无通知记录") {
		t.Fatal(tt.Texts())
	}
}

func TestPreviewPolishPatchKeepsRawBytes(t *testing.T) {
	a, p, wait := readingFixture(t)
	git := func(args ...string) { t.Helper(); creationGit(t, p.repo.Path, args...) }
	git("config", "user.name", "林晓宁")
	if err := os.WriteFile(filepath.Join(p.repo.Path, "README.md"), []byte("# 文档\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("commit", "-qam", "更新项目说明")
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("更新项目说明")})
	readRun(t, a, wait, "artifact.open", tabExample{Kind: "patch"})
	artifact := a.current().current()
	raw := bytes.Clone(artifact.fileBody.Raw())
	tt := ui.NewTester(func(c *ui.Context) { a.artifactView(c, artifact) }, 670, 424)
	settleKeyboard(tt)
	if !tt.HasText("林晓宁 · 更新项目说明") || !bytes.Contains(raw, []byte("Subject:")) {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("复制全部"); err != nil || tt.Clipboard() != string(raw) {
		t.Fatal("copy changed source", err)
	}
	path := filepath.Join(t.TempDir(), "export.patch")
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
	r := wait(a.ExecuteUICommand(a.pageExportRequest("artifact.export", tabExample{Revision: cmdkernel.Key(string(raw))})))
	data, err := os.ReadFile(path)
	if err != nil || r.Status != "completed" || !bytes.Equal(raw, data) {
		t.Fatal("export changed source", r.Status, r.Error, err)
	}
}

func TestPreviewPolishSize(t *testing.T) {
	ui.NewTester(func(c *ui.Context) {
		for n, want := range map[int64]string{0: "0 字节", 5: "5 字节", 1024: "1.0 KiB", 34 << 20: "34.0 MiB"} {
			if got := body.PreviewSize(n, english.Text([]string{c.Locale()})); got != want {
				t.Errorf("size %d = %s", n, got)
			}
		}
	}, 300, 200)
}

func TestPreviewPolishSwatchInsideBorder(t *testing.T) {
	for _, base := range []string{"macos-dark", "macos-light"} {
		t.Run(base, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			a.prefs.Theme = base
			a.refreshTheme()
			themeRun(t, a, "theme.editor", themeExample{Target: base})
			themeRun(t, a, "theme.filter", themeExample{Query: cmdexec.Text("status.added")})
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.themeEditorView(c) }, 730, 490)
			settleKeyboard(tt)
			const key = "status.added color"
			box, ok := tt.Find(key)
			if !ok || box.W < 1 || box.H < 1 {
				t.Fatal("missing swatch", box)
			}
			img := tt.Image()
			x, y := int(box.X), int(box.Y+box.H/2)
			fill := img.RGBAAt(x+int(box.W/2), y)
			left, right := x+int(box.W/2), x+int(box.W/2)
			for left > x-1 && img.RGBAAt(left-1, y) == fill {
				left--
			}
			for right < x+int(box.W)+1 && img.RGBAAt(right+1, y) == fill {
				right++
			}
			if left <= x || right >= x+int(box.W)-1 || left-x != x+int(box.W)-1-right {
				t.Fatalf("color spans %d..%d outside centred inset of %+v", left, right, box)
			}
			if err := tt.Click(key); err != nil || !tt.HasText("Green") {
				t.Fatal("picker did not open", err)
			}
		})
	}
}
