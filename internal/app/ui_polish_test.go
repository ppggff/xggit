package app

import (
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

func TestPolishDialogLinksUseReadableInk(t *testing.T) {
	for _, name := range []string{"", "macos-light", "macos-dark", "ocean", "accent-light", "gitweb"} {
		th := colors.Theme(name)
		a := &App{colors: colors.New(name, nil)}
		link := a.aboutProjection().Values().LinkText
		var ssh ui.Color
		ui.NewTester(func(c *ui.Context) { c.SetTheme(th); ssh = a.connectionStyle(c).LinkText }, 700, 500)
		ratio := viewui.Contrast(link, th.Background)
		if link != ssh || ratio < 4.5 {
			t.Fatalf("%s: link=%v, ssh=%v, contrast=%.2f", name, link, ssh, ratio)
		}
		t.Logf("%s %.2f", name, ratio)
		custom := *th
		custom.Background = link
		if viewui.Contrast(colors.Link(&custom), custom.Background) < 4.5 {
			t.Fatal("custom background hid link", name)
		}
	}
}

func TestPolishNavigatorSummaryAndKeyboardDoNotOverlap(t *testing.T) {
	a, _, _ := readingFixture(t)
	auxiliaryRun(t, a, "navigation.open", cmdexec.Args{})
	for _, z := range []int{100, 125} {
		a.prefs.InterfaceZoom = z
		a.refreshTheme()
		tt := ui.NewTester(a.view, 1060, 735)
		settleKeyboard(tt)
		var frame navigationFrame
		ui.NewTester(func(c *ui.Context) { frame = a.navigatorProjection(c) }, 1060, 735)
		nav := frame.model.Values().Navigator
		if nav.Selected < 0 || nav.Selected >= len(nav.Rows) {
			t.Fatal("no selection")
		}
		row := nav.Rows[nav.Selected]
		id := frame.candidates[row.ID].Target
		if len(id) < 40 || !strings.Contains(row.Description, id) || strings.Contains(row.Summary, id) || !strings.Contains(row.Summary, a.short(id)) {
			t.Fatal("short display must preserve source", row, id)
		}
		hint, visible := tt.Find(row.ActionHint)
		footer, ok := tt.Find("/ 类型 · ↑↓ 选择 · ↵ 打开 · Esc 关闭")
		if !visible || !ok || hint.H <= 0 || footer.H <= 0 || hint.Y+hint.H > footer.Y {
			t.Fatal(z, hint, footer, row.ActionHint)
		}
	}
}

func TestPolishManagementFooterAndCompactTabs(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	tt := ui.NewTester(a.managementView, 992, 690)
	settleKeyboard(tt)
	add, ok := tt.Find("添加")
	closeBox, ok2 := tt.Find("关闭")
	if !ok || !ok2 || add.Y != closeBox.Y || add.X < 800 {
		t.Fatal("repository footer", add, closeBox)
	}
	if err := tt.Click("连接配置"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	catalogRun(t, a, "catalog.profile.select", map[string]any{"kind": "connection", "target": "test-connection"})
	settleKeyboard(tt)
	save, ok := tt.Find("保存")
	remove, ok2 := tt.Find("删除配置")
	if !ok || !ok2 || save.X != add.X || save.Y != add.Y || remove.X+remove.W >= save.X {
		t.Fatal(add, save, remove)
	}
	a.prefs.Language = "en"
	tt.SetLocale("en")
	tt.SetSize(535, 440)
	settleKeyboard(tt)
	port, visible := tt.Find("SSH port")
	if !visible || port.H < 12 || port.Y+port.H > 370 {
		t.Fatal("single profile obscures port", port)
	}
	tab, ok := tt.Find("Execution")
	if !ok || tab.X+tab.W > 510 || tab.W < 40 {
		t.Fatal("compact tab clipped", tab)
	}
	if err := tt.Click("Execution"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if shownCatalog(a).Section != "executions" {
		t.Fatal("section not changed", a.error)
	}
}

func TestPolishPanelCloseKeepsRecordsAndShortEnums(t *testing.T) {
	a, _, tt := operationsRecordFixture(t)
	settleKeyboard(tt)
	closeBox, ok := tt.Find("关闭操作历史")
	clear, ok2 := tt.Find("清空操作记录")
	if !ok || !ok2 || clear.Y < closeBox.Y+closeBox.H {
		t.Fatal(clear, closeBox)
	}
	before := len(a.actions.Snapshot())
	if err := tt.Click("关闭操作历史"); err != nil {
		t.Fatal(err)
	}
	if a.UIState().Panels.Operations || len(a.actions.Snapshot()) < before {
		t.Fatal("closing affected history")
	}
	a.selectPanelCommand("diff.context")
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	form := ui.NewTester(a.commandPanelView, 850, 580)
	settleKeyboard(form)
	b, ok := form.Find("上下文行数")
	if !ok || b.W < 75 || b.W > 160 {
		t.Fatal("short selector", b)
	}
	if err := form.Click("关闭"); err != nil || a.commands.panel.Open() {
		t.Fatal("close panel", err)
	}
}
