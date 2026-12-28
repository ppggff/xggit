package app

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/settings"

	"github.com/egoist/mygo/ui"
)

func TestMaximizeReadingKeepsManualLayoutAndFocus(t *testing.T) {
	a, s, p, tt := keyboardFixture(t)
	for _, hidden := range []bool{false, true} {
		a.prefs.SidebarHidden = hidden
		settleKeyboard(tt)
		before := a.effectiveReadingOptions(p)
		count := a.commands.Len()
		if err := tt.Click("最大化详情"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		settleKeyboard(tt)
		if !p.info.Focused() || a.commands.Len() != count+1 || mustUICommandResult(t, a, a.commands.RequestID(count)).CommandID != "layout.detail" {
			t.Fatal("maximize did not use layout.detail", a.error)
		}
		for _, label := range []string{"历史列表", "侧栏列表"} {
			if _, ok := tt.Find(label); ok {
				t.Fatal("still mounted", label)
			}
		}
		if _, ok := tt.Find("文件列表"); !ok {
			t.Fatal("file list must remain available")
		}
		if err := tt.Click("还原布局"); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		if p.info.Focused() || a.prefs.SidebarHidden != hidden || a.UIState().Layout.SidebarVisible == hidden {
			t.Fatal("restore changed sidebar preference")
		}
		if _, ok := tt.Find("历史列表"); !ok {
			t.Fatal("missing history")
		}
		if _, ok := tt.Find("侧栏列表"); ok == hidden {
			t.Fatal("wrong sidebar visibility")
		}
		narrow := ui.NewTester(a.view, 680, 580)
		settleKeyboard(narrow)
		if a.effectiveReadingOptions(p) != before || a.prefs.SidebarHidden != hidden || p.files.Hidden() || p.info.Focused() {
			t.Fatal("window resize changed a manual choice")
		}
	}
	themeRun(t, a, "layout.detail", panelExample{Page: p.ID(), Expanded: cmdexec.Bool(true)})
	settleKeyboard(tt)
	themeRun(t, a, "ui.focus", panelExample{Page: p.ID(), Target: "sidebar"})
	settleKeyboard(tt)
	if s.current() != p || p.info.Focused() || a.UIState().Focus.Region != "sidebar" {
		t.Fatal("explicit sidebar focus failed", a.UIState().Focus)
	}
}

func TestUITrialDetailIsLocalToPage(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "layout.detail", panelExample{Expanded: cmdexec.Bool(true)})
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("e")})
	if !a.UIState().Layout.SidebarVisible || !p.info.Focused() {
		t.Fatal("new search page inherited the hidden sidebar")
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	if !p.info.Focused() || a.UIState().Layout.SidebarVisible {
		t.Fatal("maximized history was not restored")
	}
	readRun(t, a, wait, "layout.detail", panelExample{Expanded: cmdexec.Bool(false)})
	if !a.UIState().Layout.SidebarVisible {
		t.Fatal("restore did not reveal the sidebar")
	}
}

func TestUITrialHistorySearchOnlyCombinesMatchingDraft(t *testing.T) {
	a, p, _ := readingFixture(t)
	var merged bool
	tt := ui.NewTester(func(c *ui.Context) {
		v := a.projectHistory(c, a.current(), p).model.Values()
		merged = len(v.Conditions) == 1 && v.Conditions[0].Applied && v.ClearConditions.Key != ""
	}, 950, 500)
	tt.Frame()
	if !merged {
		t.Fatal("matching search and condition should share a row", p.timeline.Query(), p.timeline.Draft().Kind(), p.timeline.Draft().Text())
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("draft"))
	tt.Frame()
	if merged {
		t.Fatal("an unsubmitted draft obscured the applied condition")
	}
}

func TestUITrialEmptyDiscussionPreservesComposer(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	s := a.current()
	{
		v := p.collaborationValue()
		v.Open = true
		p.installCollaborationView(v)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 620)
	settleKeyboard(tt)
	if !a.collaborationModel(s, p, true, nil).HeaderOnly() {
		t.Fatal("empty discussion should use one row")
	}
	if err := tt.Click("新建话题"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	settleKeyboard(tt)
	m := a.collaborationModel(s, p, true, nil)
	if m.HeaderOnly() || m.Publish != "thread.create" {
		t.Fatal("composer lost after opening from header", m.Publish, a.error)
	}
}

func TestUITrialSettingsGroupFitsDefaultDialog(t *testing.T) {
	a, _, _ := collaborationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	submitSettings(a, settings.Edit{Category: "reading"})
	tt := ui.NewTester(a.managementView, 1000, 700)
	settleKeyboard(tt)
	footer, ok := tt.Find("保存")
	if !ok {
		t.Fatal("missing save")
	}
	for _, label := range []string{"固定栏", "命令结果自动换行", "代码预览"} {
		r, ok := tt.Find(label)
		if !ok || r.H <= 0 || r.Y+r.H > footer.Y-5 {
			t.Fatal("setting clipped by footer", label, r, footer)
		}
	}
}

func TestMaximizeLeavesSingleColumnAndHiddenFilesAlone(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "editor.configure", displayExample{Scope: "page", Columns: "1", WrapEditor: "diff", Wrap: cmdexec.Bool(true)})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "files", Visible: cmdexec.Bool(false)})
	opts := a.effectiveReadingOptions(p)
	if opts.Layout != 1 || !opts.Wrap || !p.files.Hidden() {
		t.Fatal("missing explicit single-column layout", opts)
	}
	for _, expanded := range []bool{true, false} {
		readRun(t, a, wait, "layout.detail", panelExample{Expanded: cmdexec.Bool(expanded)})
		for _, width := range []int{740, 1340} {
			tt := ui.NewTester(a.view, width, 720)
			settleKeyboard(tt)
			_, files := tt.Find("文件列表")
			if files || !p.files.Hidden() || a.effectiveReadingOptions(p) != opts || p.info.Focused() != expanded {
				t.Fatalf("manual file layout changed at width %d", width)
			}
		}
	}
}
