package app

import (
	"testing"
	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/shellui"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestTitleBarRespectsNativeControlsAndRepoActions(t *testing.T) {
	a := navFixture()
	a.colors = colors.New("", nil)
	a.prefs.Language = "en"
	a.sessions.Append(&session{repo: &gitread.Repo{Path: "/second", Common: "/second/.git"}})
	second := a.sessions.At(1)
	second.pages = workspacenav.Of(newPage(second.repo, "历史", "history"))
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.titleBarView(c, 1000) }, 1000, 200)
	tt.SetLocale("en")
	tt.SetTitleBar(ui.TitleBar{Left: 90, Right: 120, Height: 42})
	bar, ok := tt.Find("Repository and app toolbar")
	if !ok || bar.Y != 0 || bar.H != 42 {
		t.Fatal("header not filling native bar", bar)
	}
	for _, label := range []string{"repo", "second", "Open", "Application menu", "Quick navigation"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 90 || r.X+r.W > 880 {
			t.Fatal("overlaps native controls", label, r, ok)
		}
	}
	if err := tt.Click("second"); err != nil {
		t.Fatal(err)
	}
	if a.sessions.Index() != 1 {
		t.Fatal("repo tab did not activate")
	}
	if err := tt.Click("Application menu"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Settings"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.State.Open() {
		t.Fatal("interactive control was treated as a drag")
	}
	tt.SetTitleBar(ui.TitleBar{})
	bar, _ = tt.Find("Repository and app toolbar")
	if bar.H != shellui.TitleHeight(ui.TitleBar{}) {
		t.Fatal("fullscreen retained native gutter height", bar)
	}
}
func TestTitleBarCompactLayoutKeepsActions(t *testing.T) {
	for _, theme := range []string{"", "gitweb"} {
		a := navFixture()
		a.colors = colors.New(theme, nil)
		a.sessions.Append(&session{repo: &gitread.Repo{Path: "/second", Common: "/second/.git"}})
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.titleBarView(c, 600) }, 600, 200)
		tt.SetLocale("en")
		tt.SetTitleBar(ui.TitleBar{Left: 90, Height: 38})
		for _, label := range []string{"Application menu", "Open", "Quick navigation"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 90 || r.X+r.W > 600 {
				t.Fatal(theme, label, r, ok)
			}
		}
	}
}

func TestNativeCompactBandCentersControls(t *testing.T) {
	a := navFixture()
	a.colors = colors.New("", nil)
	for _, height := range []float32{0, 28, 32, 42} {
		tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1000) }, 1000, 160)
		tt.SetTitleBar(ui.TitleBar{Left: 69, Height: height})
		bar, _ := tt.Find("仓库与应用工具栏")
		for _, label := range []string{"打开", "应用菜单", "快速跳转"} {
			r, ok := tt.Find(label)
			if !ok || r.Y+r.H/2 != bar.H/2 {
				t.Fatal("control not centered in native band", height, label, r, bar)
			}
		}
	}
}

func TestTitleBarSidebarSeamAndCompactActions(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"accent-light", "accent-dark", "prism-dark"} {
			for _, width := range []int{640, 757, 1380} {
				a, _, _, tt := keyboardFixture(t)
				a.prefs.Theme, a.prefs.Language = theme, locale
				a.refreshTheme()
				tt.SetLocale(locale)
				tt.SetSize(width, 480)
				tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
				settleKeyboard(tt)
				seam, ok := tt.Find(a.tr("侧栏标题分隔线"))
				body, bodyOK := tt.Find("Divider")
				if !ok || !bodyOK || seam.W != 1 || seam.X != body.X || seam.H != 32 || seam.Y != 0 {
					t.Fatal("sidebar does not continue into title bar", width, locale, seam, body)
				}
				for _, label := range []string{"打开", "快速跳转", "应用菜单", "收起侧栏"} {
					r, ok := tt.Find(a.tr(label))
					if !ok || r.X < 69 || r.X+r.W > float32(width) || r.Y+r.H/2 != 16 {
						t.Fatal("essential title action clipped or misaligned", label, r)
					}
				}
				for _, label := range []string{"设置", "仓库管理", "操作历史"} {
					if _, ok := tt.Find(a.tr(label)); ok {
						t.Fatal("secondary action still consumes title space", label)
					}
				}
				if err := tt.Click(a.tr("应用菜单")); err != nil {
					t.Fatal(err)
				}
				if err := tt.ChooseMenuItem(a.tr("设置")); err != nil || !a.settings.State.Open() {
					t.Fatal("secondary settings entry unreachable", err)
				}
			}
		}
	}
}

func TestTitleBarUsesAvailableTabSpaceAndRestoresHiddenSidebar(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.loadWorkspace()
	t.Cleanup(func() { a.resume.store.Close() })
	r := &gitread.Repo{Path: "/second", Common: "/second/.git"}
	a.sessions.Append(&session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history"))})
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 757) }, 757, 80)
	tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
	settleKeyboard(tt)
	if _, ok := tt.Find("second"); !ok {
		t.Fatal("short repo tabs collapsed while space is available")
	}
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !a.prefs.SidebarHidden {
		t.Fatal("sidebar action not shared with command")
	}
	if _, ok := tt.Find("侧栏标题分隔线"); ok {
		t.Fatal("hidden sidebar leaves an empty title section")
	}
	data, err := a.workspaceSnapshot()
	if err != nil || len(data) == 0 {
		t.Fatal("layout snapshot failed", err)
	}
	a.save()
	restored := &App{}
	restored.load()
	if !restored.prefs.SidebarHidden || restored.prefs.Sidebar != a.prefs.Sidebar {
		t.Fatal("restart lost hidden sidebar or rewrote preferred split width")
	}
	if err = tt.Click("显示侧栏"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.prefs.SidebarHidden {
		t.Fatal("sidebar did not reopen")
	}
}
