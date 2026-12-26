package app

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

func TestLayoutPassSettingsOverflowAndStableChrome(t *testing.T) {
	for _, c := range []struct {
		w                 int
		locale, menu, tab string
	}{{535, "zh-Hans", "全部分类", "诊断"}, {670, "en", "All categories", "Diagnostics"}} {
		a, _, _ := operationFixture(t)
		a.prefs.Language = c.locale
		a.refreshTheme()
		auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
		tt := ui.NewTester(a.managementView, c.w, 500)
		tt.SetLocale(c.locale)
		settleKeyboard(tt)
		if err := tt.Click(c.menu); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(c.tab); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		b, ok := tt.Find(c.tab)
		if !ok || b.W < 21 || b.X+b.W > float32(c.w) || a.settings.State.Category() != "diagnostics" {
			t.Fatal(c, b, a.settings.State.Category())
		}
	}
	a, _, _ := collaborationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	tt := ui.NewTester(a.managementView, 1024, 735)
	settleKeyboard(tt)
	nav, _ := tt.Find("仓库管理")
	closeBox, _ := tt.Find("关闭")
	for _, label := range []string{"仓库管理", "草稿", "设置"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err)
		}
		settleKeyboard(tt)
		n, _ := tt.Find("仓库管理")
		x, _ := tt.Find("关闭")
		if nav != n || closeBox != x {
			t.Fatal(label, nav, n, closeBox, x)
		}
	}
}

func TestLayoutPassFieldRevealPreservesDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	editSetting(a, "fontSize", "bad")
	before := a.prefs.FontSize
	tt := ui.NewTester(a.managementView, 715, 480)
	settleKeyboard(tt)
	where := "请检查  阅读与 Diff › 字号"
	if err := tt.Click(where); err != nil {
		t.Fatal(err, tt.Texts())
	}
	settleKeyboard(tt)
	s := a.settings.Report(a.settingsHost())
	if s.Category != "reading" || s.RevealedField != "fontSize" || a.settings.State.Numbers(a.tr)["fontSize"].Text != "bad" || a.prefs.FontSize != before {
		t.Fatal(s.Category, s.RevealedField)
	}
}

func TestLayoutPassStashManualExpand(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	creationStash(t, a, p)
	readRun(t, a, wait, "stash.open", cmdexec.Args{Target: s.stashes[0].Name})
	page := s.current()
	tt := ui.NewTester(a.view, 675, 535)
	for _, z := range []int{100, 125} {
		a.prefs.InterfaceZoom = z
		w := 675
		if z == 125 {
			w = 910
		}
		tt.SetSize(w, 610)
		settleKeyboard(tt)
		b, ok := tt.Find("最大化详情")
		if !ok || b.W < 25 || b.X+b.W > float32(w) {
			t.Fatal(z, b)
		}
		before := a.effectiveReadingOptions(page)
		if err := tt.Click("最大化详情"); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		if !page.info.Focused() || a.prefs.SidebarHidden {
			t.Fatal("maximum changed user preference", a.error)
		}
		if err := tt.Click("还原布局"); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		if page.info.Focused() || a.effectiveReadingOptions(page) != before {
			t.Fatal("restore changed reading choices")
		}
	}
	if err := tt.Click("整体"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("已暂存"); err != nil {
		t.Fatal(err)
	}
	r := wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
	if r.CommandID != "comparison.configure" || r.Status != "completed" || page.info.Part() != 1 {
		t.Fatal(r.CommandID, r.Status, page.info.Part(), a.error)
	}
}

func TestLayoutPassOutsideFilterNeverEditsAnotherTarget(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.refreshTheme()
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: "macos-dark"})
	original := themeShown(a).Role
	themeRun(t, a, "theme.filter", cmdexec.Args{Query: cmdexec.Text("status.added"), ModifiedOnly: cmdexec.Bool(true)})
	tt := ui.NewTester(a.themeEditorView, 685, 515)
	settleKeyboard(tt)
	if err := tt.Click("显示此项"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if themeShown(a).Role != original || themeShown(a).ModifiedOnly || themeShown(a).Query != original || tt.HasText("筛选外") {
		t.Fatal(a.error, themeShown(a).Role, themeShown(a).Query)
	}
	b, _, _ := draftCatalogFixture(t)
	openCatalogWindow(t, b)
	catalogRun(t, b, "catalog.section", map[string]any{"mode": "connections"})
	catalogRun(t, b, "catalog.profile.select", map[string]any{"kind": "connection", "target": "test-connection"})
	auxiliaryRun(t, b, "catalog.filter", cmdexec.Args{Query: cmdexec.Text("staging")})
	prev := shownCatalog(b).ProfileSelected
	u := ui.NewTester(b.managementView, 650, 505)
	settleKeyboard(u)
	if !u.HasText("筛选外") || !u.HasText("没有匹配的配置") {
		t.Fatal(u.Texts())
	}
	if err := u.Click("显示此项"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(u)
	if shownCatalog(b).Query != "" || shownCatalog(b).ProfileSelected != prev || u.HasText("筛选外") {
		t.Fatal(b.error)
	}
}

func TestLayoutPassDraftFilterAndDiscardConfirmation(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	_, space := registerManagementRepo(t, a, p)
	state := a.collaboration.store.Snapshot()
	d := collaboration.Draft{ID: "gone/todo:new", Space: space, Page: "gone", Kind: "todo:new", Title: "请复核所有分支的版本回退方案和发布计划", Updated: 123}
	state.Drafts[d.ID] = d
	if err := a.collaboration.store.Commit(state.Revision, state); err != nil {
		t.Fatal(err)
	}
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{Target: "drafts"})
	managementRun(t, a, "collaboration.management", collaboration.Request{Kind: "drafts", Target: space})
	tt := ui.NewTester(a.managementView, 535, 440)
	settleKeyboard(tt)
	b, ok := tt.Find(d.Title)
	if !ok || b.W < 180 {
		t.Fatal(b, tt.Texts())
	}
	if err := tt.Click("other"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("全部仓库"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.managementRepoFilter() != "" {
		t.Fatal(a.managementRepoFilter())
	}
	if err := tt.Click("丢弃"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !tt.HasText("确认丢弃草稿") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.collaboration.store.Snapshot().Drafts[d.ID]; !ok {
		t.Fatal("discarded draft on cancel")
	}
}

func TestLayoutPassImageResetAndCurrentSection(t *testing.T) {
	a, p, wait := previewReadingFixture(t)
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "pixel.png"})
	readRun(t, a, wait, "file.view", cmdexec.Args{Mode: "preview"})
	readRun(t, a, wait, "image.zoom", cmdexec.Args{Direction: "set", Value: "1.6"})
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, a.current(), p) }, 820, 360)
	settleKeyboard(tt)
	if err := tt.Click("160%"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if p.fileBody.Zoom() != 1 || !tt.HasText("100%") {
		t.Fatal(p.fileBody.Zoom(), tt.Texts())
	}
	b, _ := logDetailTester(t)
	log := ui.NewTester(b.logRecordView, 810, 540)
	settleKeyboard(log)
	if err := log.Click("stderr"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(log)
	if !log.HasText("复制分区 · stderr") {
		t.Fatal(log.Texts())
	}
}
