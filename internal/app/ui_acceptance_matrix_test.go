package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/feature/discussion"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

// TestUIAcceptanceMatrix exports review images from isolated fixtures. A new
// directory per run keeps incomplete and previous results distinguishable.
func TestUIAcceptanceMatrix(t *testing.T) {
	out := os.Getenv("XGGIT_UI_ACCEPTANCE_DIR")
	if out == "" {
		t.Skip("set XGGIT_UI_ACCEPTANCE_DIR to a new output directory")
	}
	if !filepath.IsAbs(out) {
		t.Fatal("expected an absolute output path")
	}
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal(err)
	}
	capture := func(t *testing.T, name string, a *App, draw func(*ui.Context), controls ...string) {
		t.Helper()
		for _, theme := range []string{"macos-light", "macos-dark"} {
			if name == "theme" {
				themeRun(t, a, "theme.editor", themeExample{Target: theme})
			}
			for _, v := range []struct {
				suffix     string
				w, h, zoom int
			}{{"normal", 1280, 800, 100}, {"narrow", 760, 510, 100}, {"zoom", 1080, 690, 150}} {
				t.Run(name+"/"+theme+"/"+v.suffix, func(t *testing.T) {
					a.prefs.Theme = theme
					a.prefs.Language = "zh-Hans"
					a.prefs.InterfaceZoom = v.zoom
					a.refreshTheme()
					tt := ui.NewTester(func(c *ui.Context) {
						c.SetZoom(float32(v.zoom) / 100)
						c.SetTheme(a.colors.Theme())
						draw(c)
					}, v.w, v.h)
					tt.SetLocale("zh-Hans")
					settleKeyboard(tt)
					path := filepath.Join(out, name+"-"+theme+"-"+v.suffix+".png")
					im := tt.Image()
					if im.Bounds().Dx() != v.w || im.Bounds().Dy() != v.h {
						t.Fatal("frame dimensions", im.Bounds())
					}
					f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
					if err != nil {
						t.Fatal(err)
					}
					if err = png.Encode(f, im); err != nil {
						f.Close()
						t.Fatal(err)
					}
					if err = f.Close(); err != nil {
						t.Fatal(err)
					}
					if len(tt.Texts()) == 0 {
						t.Error("empty view")
					}
					if name == "history" || name == "diff" || name == "workspace" || name == "compare" || name == "preview" {
						left, hasLeft := tt.Find("文件过滤")
						right, hasRight := tt.Find("文件操作")
						if !hasLeft || !hasRight || math.Abs(float64(left.Y+left.H/2-right.Y-right.H/2)) > 1 {
							t.Errorf("file toolbar centerline mismatch: filter=%v actions=%v", left, right)
						}
					}
					for _, label := range controls {
						r, ok := tt.Find(label)
						if !ok || r.W < 8 || r.H < 8 || r.X < 0 || r.Y < 0 || r.X+r.W > float32(v.w)+1 || r.Y+r.H > float32(v.h)+1 {
							t.Errorf("%s not reachable in %dx%d: %+v", label, v.w, v.h, r)
						}
					}
				})
			}
		}
	}
	t.Run("reading", func(t *testing.T) {
		a, p, wait := readingFixture(t)
		capture(t, "history", a, a.view, "最大化详情", "通知记录")
		readRun(t, a, wait, "layout.detail", panelExample{Expanded: cmdexec.Bool(true)})
		capture(t, "diff", a, a.view, "还原布局", "通知记录")
		readRun(t, a, wait, "layout.detail", panelExample{Expanded: cmdexec.Bool(false)})
		if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("changed\n"), 0600); err != nil {
			t.Fatal(err)
		}
		readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
		capture(t, "workspace", a, a.view, "通知记录")
		readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
		readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("hello")})
		capture(t, "search", a, a.view, "通知记录")
	})
	t.Run("compare", func(t *testing.T) {
		a, p, queue := historyReadFixture(t)
		wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
		readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1), p.timeline.ID(0)}})
		readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
		capture(t, "compare", a, a.view, "通知记录")
	})
	t.Run("files", func(t *testing.T) {
		a, _, _ := blameFixture(t)
		capture(t, "blame", a, a.view, "通知记录")
		a, _, wait := previewReadingFixture(t)
		readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
		readRun(t, a, wait, "file.view", displayExample{Mode: "preview"})
		capture(t, "preview", a, a.view, "通知记录")
	})
	t.Run("collaboration", func(t *testing.T) {
		a, p, wait := collaborationFixture(t)
		key := "thread:commit:" + p.CommitID()
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
		draft, _, err := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(a.current()), p.ID(), key)
		if err != nil {
			t.Fatal(err)
		}
		draft.Body = "请核对 README 在预览和双栏视图中的显示。"
		collabRun(t, a, p, "collaboration.draft", draft)
		capture(t, "comment", a, a.view, "通知记录", "下一改动", "发布评论或保存 Todo")
		readRun(t, a, wait, "todo.open", cmdexec.Empty{})
		p = a.current().current()
		collabRun(t, a, p, "todo.create", collaboration.Request{Title: "核对文件预览与提交历史"})
		editor := "todo:new-composite"
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: editor})
		req, cmd, err := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(a.current()), p.ID(), editor)
		if err != nil {
			t.Fatal(err)
		}
		req.Title = "阅读流程验收"
		collabRun(t, a, p, "collaboration.draft", req)
		item := collabRun(t, a, p, cmd, req).Data.(collaboration.Result)
		readRun(t, a, wait, "todo.open", actionExample{Target: item.ID})
		a.prefs.InterfaceZoom = 100
		tt := ui.NewTester(a.view, 1000, 662)
		settleKeyboard(tt)
		if err := tt.Click("添加引用"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("搜索全部可引用项…"); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		tt.Type("#1")
		settleKeyboard(tt)
		tt.Key(0, ui.KeyEnter)
		settleKeyboard(tt)
		todo := a.collaboration.store.NumberedSnapshot().Todos[item.ID]
		if len(todo.Items) != 1 {
			t.Fatal("missing reference")
		}
		capture(t, "todo", a, a.view, "添加引用", "通知记录")
		settleKeyboard(tt)
		if err := tt.Click(fmt.Sprintf("引用 #%d 操作", todo.Items[0].PublicNumber)); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("编辑说明"); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		capture(t, "note", a, a.view, "保存说明", "收起（保留草稿）")
	})
	t.Run("connection", func(t *testing.T) {
		a, entry, _ := draftCatalogFixture(t)
		openCatalogWindow(t, a)
		catalogRun(t, a, "catalog.select", map[string]any{"repository": entry})
		capture(t, "catalog", a, a.managementView, "关闭", "保存")
		a, repo, wait := appSSHFixture(t)
		t.Setenv("HOME", repo)
		if err := os.Mkdir(filepath.Join(repo, "mobile-kit"), 0700); err != nil {
			t.Fatal(err)
		}
		r := a.ExecuteUICommand(a.pageExportRequest("repo.open", cmdexec.Empty{}))
		if r.Status == "accepted" {
			r = wait(r.RequestID)
		}
		if r.Status != "completed" {
			t.Fatal(r.Status)
		}
		tt := ui.NewTester(a.browseView, 735, 480)
		if err := tt.Click("mobile-kit"); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		capture(t, "browser", a, a.browseView, "取消", "打开")
	})
	t.Run("ssh", func(t *testing.T) {
		a, _, _ := appSSHFixture(t)
		openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Empty{})
		auxiliaryRun(t, a, "repo.draft", formExample{Target: "ssh", Fields: []cmdexec.FormField{{Name: "host", Value: "demo-server"}, {Name: "port", Value: "99999"}, {Name: "path", Value: "/srv/project"}, {Name: "adapter", Value: "ssh-helper"}}})
		capture(t, "ssh", a, a.sshOpenView, "取消", "打开", "测试连接")
	})
	t.Run("management", func(t *testing.T) {
		a, _, _ := operationFixture(t)
		auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
		capture(t, "settings", a, a.managementView, "关闭", "保存")
		a, _, _ = operationFixture(t)
		capture(t, "theme", a, a.themeEditorView, "保存并应用", "取消")
		a = diagnosticCommandFixture(t)
		capture(t, "diagnostics", a, a.logsView, "关闭")
		a, s, _ := operationFixture(t)
		toggleFavoriteForTest(t, a, s, bookmark.Bookmark{Kind: "branch", Label: "release-next", Target: "refs/heads/release-next"})
		installOperationsViewFixture(a)
		capture(t, "operations", a, a.operationsView, "关闭操作历史")
	})
}

// A visible comment editor previously pushed Next Change below the window
// or into the notification bell. Both commands need separate hit regions.
func TestCommentDraftKeepsDiffNavigationClear(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	height := a.prefs.History
	key := "thread:commit:" + p.CommitID()
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
	tt := ui.NewTester(a.view, 1280, 800)
	for _, v := range []struct{ w, h, zoom int }{{760, 510, 100}, {1080, 690, 150}, {1280, 800, 100}} {
		a.prefs.InterfaceZoom = v.zoom
		tt.SetSize(v.w, v.h)
		settleKeyboard(tt)
		next, ok := tt.Find("下一改动")
		bell, shown := tt.Find("通知记录")
		send, editing := tt.Find("发布评论或保存 Todo")
		if !ok || !shown || !editing || next.H < 10 || send.H < 10 || send.Y+send.H > next.Y || next.Y+next.H > bell.Y || next.X+next.W > float32(v.w)+1 || bell.Y+bell.H > float32(v.h)+1 {
			t.Errorf("%+v: send=%+v next=%+v bell=%+v", v, send, next, bell)
		}
		if height != a.prefs.History || p.notes.Editing() != key {
			t.Fatal("layout changed preference or draft target")
		}
	}
}
