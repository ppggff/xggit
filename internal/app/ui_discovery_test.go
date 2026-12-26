package app

import (
	"bytes"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestDiscoverySettingsTextAndKeyboard(t *testing.T) {
	for _, c := range []struct {
		q, field string
		down     bool
	}{
		{"自动检查更新", "autoUpdateChecks", false}, {"自动检查更新", "autoUpdateCheckIntervalHours", true},
		{"新页显示", "showWhitespace", false}, {"显示不可见字符", "showWhitespace", false}, {"保留天数", "logDays", false},
	} {
		a, _, _ := operationFixture(t)
		auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
		tt := ui.NewTester(a.managementView, 684, 465)
		if err := tt.Click("搜索设置项"); err != nil {
			t.Fatal(err)
		}
		tt.Type(c.q)
		settleKeyboard(tt)
		if c.down {
			tt.Key(0, ui.KeyDown)
			settleKeyboard(tt)
		}
		tt.Key(0, ui.KeyEnter)
		settleKeyboard(tt)
		if s := a.settings.Report(a.settingsHost()); s.RevealedField != c.field || s.SearchQuery != "" || !a.settings.State.Open() {
			t.Errorf("%s: reveal=%q query=%q", c.q, s.RevealedField, s.SearchQuery)
		}
	}
}
func TestDiscoverySettingsEscape(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	tt := ui.NewTester(a.managementView, 684, 465)
	if err := tt.Click("搜索设置项"); err != nil {
		t.Fatal(err)
	}
	tt.Type("字号")
	settleKeyboard(tt)
	tt.Key(0, ui.KeyEscape)
	settleKeyboard(tt)
	if !a.settings.State.Open() || a.settings.Report(a.settingsHost()).SearchQuery != "" {
		t.Fatal("first Escape should just reset search")
	}
	tt.Key(0, ui.KeyEscape)
	settleKeyboard(tt)
	if a.settings.State.Open() {
		t.Fatal("second Escape should close")
	}
}
func TestDiscoveryShortCategoryLists(t *testing.T) {
	a := sidebarFixture(t)
	auxiliaryRun(t, a, "navigation.open", cmdexec.Args{})
	tt := ui.NewTester(a.paletteView, 545, 325)
	if err := tt.Click("快速跳转输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/")
	settleKeyboard(tt)
	tt.Key(0, ui.KeyUp)
	settleKeyboard(tt)
	if b, ok := tt.Find("最近"); !ok || b.H < 20 || b.Y+b.H > 325 {
		t.Error("unreachable recent", b)
	}
	if err := tt.Click("最近"); err != nil {
		t.Error(err)
	}
	for _, tc := range []struct{ filter, label, kind, query string }{
		{"", "正则条件", "提交", "/regex "},
		{"code", "版本代码", "版本代码", ""},
	} {
		t.Run(tc.label, func(t *testing.T) {
			b, p, _, _, _ := historyGraphFixture(t)
			h := ui.NewTester(func(c *ui.Context) { b.historyView(c, b.current(), p) }, 575, 245)
			if err := h.Click("选择搜索类型"); err != nil {
				t.Fatal(err)
			}
			settleKeyboard(h)
			if tc.filter == "" {
				h.Key(0, ui.KeyUp) // Wrap to the last syntax item in a short popover.
			} else {
				h.Type(tc.filter)
			}
			settleKeyboard(h)
			if box, ok := h.Find(tc.label); !ok || box.H < 20 || box.Y < 0 || box.Y+box.H > 245 {
				t.Fatalf("invisible history choice %q %v", tc.label, box)
			}
			h.Key(0, ui.KeyEnter)
			settleKeyboard(h)
			r := mustUICommandResult(t, b, b.commands.order[len(b.commands.order)-1])
			if r.CommandID != "search.input" || r.Status != "completed" || p.timeline.Draft().Kind() != tc.kind || p.timeline.Draft().Text() != tc.query {
				t.Fatal("history choice", r.CommandID, r.Status, p.timeline.Draft().Kind(), p.timeline.Draft().Text())
			}
		})
	}
}
func TestDiscoveryTemplateResize(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	a.refreshTheme()
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.commandLibraryView(c) }, 550, 445)
	if err := tt.Click("插入命令模板"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	tt.SetSize(740, 515)
	settleKeyboard(tt)
	tt.SetSize(550, 445)
	settleKeyboard(tt)
	if box, ok := tt.Find("ui.state"); !ok || box.H < 10 || box.Y+box.H > 169 {
		t.Error("selected row lost", box)
	}
	if err := tt.Click("插入到当前定义"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.commands.library.Selected() != d.ID {
		t.Fatal("draft target changed")
	}
}
func TestDiscoverySpacingStable(t *testing.T) {
	a, p, _, _, _ := historyGraphFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 840, 425)
	if err := tt.RightClick("提交 · " + a.short(p.commit.OID)); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("分支图间距", "自定义间距…"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	start, _ := tt.Find("应用")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("49")
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if end, ok := tt.Find("应用"); !ok || start != end || !tt.HasText("分支图间距必须是 16–48 点之间的整数") {
		t.Fatal("invalid field moved controls", start, end)
	}
}

func TestDiscoveryConditionPanelPreservesFilters(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	p := s.current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithFilter(gitread.HistoryFilter{Path: "unsent"}))
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path, nextQuery.Since = "src", "2026-01-01"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 500, 322)
	settleKeyboard(tt)
	for _, label := range []string{"收起已应用条件", "展开已应用条件"} {
		target := label
		if p.timeline.ConditionsHidden() {
			target = "条件 · 2"
		}
		if err := tt.Click(target); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		hide := label == "收起已应用条件"
		if p.timeline.ConditionsHidden() != hide || tt.HasText("当前筛选条件") == hide || p.timeline.Draft().Filter().Path != "unsent" || len(p.timeline.Included()) != 1 || len(p.timeline.Hidden()) != 1 {
			t.Fatal(label, a.error, tt.Texts())
		}
		r := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
		if r.CommandID != "layout.panel" || r.Status != "completed" {
			t.Fatal(r.CommandID, r.Status)
		}
		restored := newPage(p.repo, "restored", "history")
		state := decodeAppPageInputs(encodeAppPageInputs(*captureInputs(p)))
		count := len(a.commands.order)
		applyInputs(restored, &state)
		if restored.timeline.ConditionsHidden() != hide || restored.timeline.Draft().Filter().Path != "unsent" || len(a.commands.order) != count {
			t.Fatal("condition visibility not restored")
		}
	}
}

func TestDiscoveryReferenceFocus(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	p := s.current()
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{})
	for _, name := range []string{"linux", "macos", "windows"} {
		s.refs = append(s.refs, gitread.Ref{Name: "refs/heads/build-" + name + "-release-candidate-2026-12", Kind: "branch", OID: s.repo.Head})
	}
	a.refreshTheme()
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.sidebar(c, s) }, 236, 423)
	settleKeyboard(tt)
	for _, part := range []string{"linux", "macos", "windows"} {
		visible := false
		for _, name := range tt.Texts() {
			if strings.Contains(name, part) && strings.Contains(name, "…") {
				visible = true
			}
		}
		if !visible {
			t.Fatal(part, tt.Texts())
		}
	}
	if err := tt.Click("侧边栏过滤"); err != nil {
		t.Fatal(err)
	}
	tt.Type("linux")
	settleKeyboard(tt)
	if !tt.HasText("build-linux-release-candidate-2026-12") || tt.HasText("build-macos-release-candidate-2026-12") {
		t.Fatal("filter lost reference identity", tt.Texts())
	}
}
func TestDiscoveryInlineDraftUsesSpace(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
	anchor, err := collaborationLineAnchor(p, "new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 610, 370)
	settleKeyboard(tt)
	before, ok := tt.Find("讨论草稿")
	if !ok || tt.HasText("暂无评论") || tt.HasText("新建话题") {
		t.Fatal(before, tt.Texts())
	}
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type(strings.Repeat("一段用于检查行内草稿高度的文字。", 12))
	settleKeyboard(tt)
	settleKeyboard(tt)
	after, ok := tt.Find("讨论草稿")
	if !ok || after.H <= before.H || after.H > 136 || !tt.Focused("讨论草稿") {
		t.Fatal(before, after, tt.Texts())
	}
}

func TestDiscoveryEmptyFocusCue(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	themeRun(t, a, "ui.focus", cmdexec.Args{Page: p.id, Target: "sidebar"})
	settleKeyboard(tt)
	side := append([]byte(nil), tt.Image().Pix...)
	themeRun(t, a, "ui.focus", cmdexec.Args{Page: p.id, Target: "history"})
	settleKeyboard(tt)
	if a.UIState().Focus.Region != "history" || bytes.Equal(side, tt.Image().Pix) {
		t.Fatal("empty list focus is invisible")
	}
}
