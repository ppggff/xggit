package app

import (
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/compare"
	"xggit/internal/gitread"
	"xggit/internal/refname"

	"github.com/egoist/mygo/ui"
)

func TestComparisonPolishWorktreeSuffixes(t *testing.T) {
	trees := []gitread.Worktree{{Path: "/client-a/src/project"}, {Path: "/client-b/src/project"}, {Path: "/client-c/project"}, {Path: "/client-a/docs"}}
	names := refname.WorktreeNames(trees)
	for i, want := range []string{"client-a/src/project", "client-b/src/project", "client-c/project", "docs"} {
		if names[trees[i].Path] != want {
			t.Fatal(names)
		}
	}
	a, p, _ := readingFixture(t)
	s := a.current()
	s.worktrees = trees
	p.sidebar = p.sidebar.WithFilter("client-b")
	found := 0
	for _, row := range a.buildSidebarRows(s, sidebarRefOrder{}) {
		if row.Kind == "worktree" {
			found++
			if row.Label != names[trees[1].Path] || row.Path != trees[1].Path {
				t.Fatal(row)
			}
		}
	}
	if found != 1 {
		t.Fatal("worktree filter", found)
	}
	badges := commitRowBadges(s, "")
	if len(badges) != len(trees) {
		t.Fatal("missing worktree badges", badges)
	}
	for _, b := range badges {
		if b.Label != "WT: "+names[b.Path] {
			t.Fatal(b)
		}
	}
}

func TestComparisonPolishHiddenCursorReveal(t *testing.T) {
	a, p, merge, side, wait := historyGraphFixture(t)
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{side}, Cursor: side})
	body, path, seq := p.fileBody.Model(), p.CurrentPath(), p.detailJob.Seq
	readRun(t, a, wait, "history.fold", historyFoldInput{Mode: "collapse", Target: merge})
	tt := ui.NewTester(a.view, 995, 620)
	settleKeyboard(tt)
	if !tt.HasText("含当前选择") {
		t.Fatal("missing owner marker")
	}
	if err := tt.Click("当前选择已折叠 · 展开定位"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if p.timeline.Row() < 0 || p.historyRevealIndex != p.timeline.Row() || historyGraphCursor(p) != side || p.timeline.Folds()[merge] || p.CurrentPath() != path || p.fileBody.Model() != body || p.detailJob.Seq != seq || tt.HasText("含当前选择") {
		t.Fatal("reveal replaced or lost current detail", a.error)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.fold", string(cmdexec.EncodeArgs(compareExample{Mode: "reveal"})))); r.Error == nil {
		t.Fatal("allowed stale reveal")
	}
}

func TestComparisonPolishPartialFindAndEmptyCommit(t *testing.T) {
	a, p, wait := historyLoadFixture(t)
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "locate", Query: cmdexec.Text("First")})
	tt := ui.NewTester(a.view, 1040, 653)
	settleKeyboard(tt)
	if !tt.HasText("搜索中…") || tt.HasText("无匹配") || tt.HasText("已加载 2 条中无匹配") || !tt.HasText("此提交没有文件变更") {
		t.Fatal("ambiguous scope", tt.Texts())
	}
	readRun(t, a, wait, "history.load", historyMenuInput{Mode: "all"})
	settleKeyboard(tt)
	if !tt.HasText("1 处") || tt.HasText("已加载 2 条中无匹配") {
		t.Fatal("stale locate status")
	}
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(p.timeline.Len() - 1)}})
	settleKeyboard(tt)
	if tt.HasText("此提交没有文件变更") || p.CurrentPath() == "" {
		t.Fatal("empty state survived a normal commit")
	}
}

func TestComparisonPolishDelayedRead(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	tt := ui.NewTester(a.view, 980, 590)
	settleKeyboard(tt)
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	p.detailJob.Started = time.Now().Add(-time.Second)
	settleKeyboard(tt)
	label := "暂显上次内容 · 正在读取 First"
	if !tt.HasText(label) {
		t.Fatal("missing delayed target")
	}
	if done := finishHistorySelection(t, a, queue, r); done.Status != "completed" {
		t.Fatal(done)
	}
	settleKeyboard(tt)
	if tt.HasText(label) {
		t.Fatal("pending label survived completion")
	}
}

func TestComparisonPolishCompactScopeAndRestore(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	old, next := p.timeline.Commits()[1], p.timeline.Commits()[0]
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{old.OID, next.OID}})
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	q := a.current().current()
	height := a.prefs.History
	tt := ui.NewTester(a.view, 800, 545)
	settleKeyboard(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
	}
	if comparisonOptions(q).History.Compact {
		t.Fatal("compact default")
	}
	click("紧凑显示")
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "commit-info", Visible: cmdexec.Bool(true)})
	settleKeyboard(tt)
	click("展开完整记录")
	if !comparisonOptions(q).Metadata || !comparisonOptions(q).History.Compact || height != a.prefs.History || p.compare.Compact() {
		t.Fatal("unscoped presentation", a.error)
	}
	decoded := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(q)))
	if !decoded.ComparisonMetadata || !decoded.ComparisonCompact {
		t.Fatal("wire snapshot lost panel choices")
	}
	restored := restorePresentationPage(t, q)
	if !restored.compare.Compact() || !restored.compare.Metadata() || !restored.info.Info() {
		t.Fatal("restored panel choices lost")
	}
	click("收起完整记录")
	click("提交差距")
	for a.comparisonHistoryRead.job.Busy {
		fileSelectionApply(t, queue)
	}
	settleKeyboard(tt)
	var history historyFrame
	var detail detailFrame
	ui.NewTester(func(c *ui.Context) {
		history = a.projectHistory(c, a.current(), q)
		detail = a.projectDetail(c, a.current(), q, true)
	}, 800, 545)
	if detail.workspace.CompactHistory || !q.compare.Compact() || !q.compare.Listed() || height != a.prefs.History {
		t.Fatal("gap must use the original height")
	}
	if history.model.Count() == 0 {
		t.Fatal("missing comparison rows")
	}
	for i := 0; i < history.model.Count(); i++ {
		row := history.model.Row(i)
		if row.ComparisonSide == "" {
			t.Fatal("lost side", row.Subject)
		}
	}
	narrow := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); a.historyView(c, a.current(), q) }, 310, 253)
	settleKeyboard(narrow)
	if err := narrow.Click("范围"); err != nil {
		t.Fatal(err)
	}
	if err := narrow.ChooseMenuItem("显示共同提交"); err != nil {
		t.Fatal(err, narrow.Menu())
	}
	settleKeyboard(narrow)
	if !q.compare.Shows(compare.Shared) || !q.compare.Compact() || !q.compare.Listed() {
		t.Fatal("narrow menu did not use the active comparison", a.error)
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	if a.current().current() != q || a.current().pages.Len() != 2 || !q.compare.Shows(compare.Shared) || !q.compare.Listed() {
		t.Fatal("repeated pin did not retain the existing comparison and scope")
	}
	readRun(t, a, wait, "comparison.swap", cmdexec.Empty{})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	var header pageHeaderFrame
	ui.NewTester(func(c *ui.Context) { header = a.projectPageHeader(c, a.current()) }, 1000, 600)
	tabs := header.model.Tabs()
	if len(tabs) != 3 || tabs[1].Title == tabs[2].Title || !strings.Contains(tabs[1].Title, "→") || !strings.Contains(tabs[1].Tooltip, old.OID) {
		t.Fatal("ambiguous comparison tabs", len(tabs))
	}
}
