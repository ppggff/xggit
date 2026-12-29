package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/discussion"

	"github.com/egoist/mygo/ui"
)

func TestReviewOperationsScopeAndTarget(t *testing.T) {
	a, s, _ := operationFixture(t)
	for _, name := range []string{"release-next", "fix-search"} {
		toggleFavoriteForTest(t, a, s, bookmark.Bookmark{Kind: "branch", Label: name, Target: "refs/heads/" + name})
	}
	installOperationsViewFixture(a)
	tt := ui.NewTester(a.operationsView, 625, 450)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
	}
	settleKeyboard(tt)
	if !tt.HasText("fix-search") || !tt.HasText("release-next") {
		t.Fatal("missing targets", tt.Texts())
	}
	click("搜索操作历史")
	tt.Type("release-next")
	settleKeyboard(tt)
	v := a.UIState().Operations
	if v.Visible != 1 || v.Retained <= v.Visible || !tt.HasText(fmt.Sprintf("显示 1 / %d", v.Retained)) {
		t.Fatal("matched unrelated snapshots", v.Visible, tt.Texts())
	}
	if _, ok := tt.Find("清空操作记录"); ok {
		t.Fatal("clear exposed while filtering")
	}
	click("清除操作筛选")
	click("当前仓库")
	if _, ok := tt.Find("清空操作记录"); ok {
		t.Fatal("clear exposed in repository scope")
	}
	click("清除操作筛选")
	before := len(a.actions.Snapshot())
	click("清空操作记录")
	tt.CloseMenu()
	settleKeyboard(tt)
	if len(a.actions.Snapshot()) != before {
		t.Fatal("cancellation removed records")
	}
	click("清空操作记录")
	seedOperation(a, "search", "late", "/repo")
	_ = tt.ChooseMenuItem(fmt.Sprintf("确认清空所有仓库的 %d 条操作记录", before))
	settleKeyboard(tt)
	if len(a.actions.Snapshot()) != before+1 {
		t.Fatal("old confirmation matched new records")
	}
	click("搜索操作历史")
	tt.Type("absent-branch")
	settleKeyboard(tt)
	click("撤销 · 添加收藏 · fix-search")
	if a.UIState().Operations.Visible != 0 || len(a.prefs.Stars[s.repo.Identity()]) != 1 || !tt.HasText("已完成 · 撤销 · 添加收藏 · fix-search") {
		t.Fatal("wrong inverse", tt.Texts())
	}
	click("重做 · 添加收藏 · fix-search")
	if len(a.prefs.Stars[s.repo.Identity()]) != 2 {
		t.Fatal("redo failed")
	}
}

// A step that is still running is not announced as made.
func TestHistoryDoesNotAnnounceAnUnfinishedStep(t *testing.T) {
	a, _, wait := draftFixture(t)
	readRun(t, a, wait, "history.filter.add", historyMenuInput{Path: "deep"})
	installOperationsViewFixture(a)
	tt := ui.NewTester(a.operationsView, 625, 450)
	settleKeyboard(tt)
	at := slices.IndexFunc(tt.Texts(), func(text string) bool { return strings.HasPrefix(text, "撤销 · ") })
	if at < 0 {
		t.Fatal("no step back is offered", tt.Texts())
	}
	if err := tt.Click(tt.Texts()[at]); err != nil {
		t.Fatal(err)
	}
	defer a.cancelUICommands()
	settleKeyboard(tt)
	if !a.current().undoRun.progress.Busy() {
		t.Fatal("the step back is not running")
	}
	if texts := tt.Texts(); slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, "已完成 · ") }) {
		t.Fatal("announced early", texts)
	}
}

func TestReviewDiagnosticCompactAndReader(t *testing.T) {
	a := diagnosticCommandFixture(t)
	tt := ui.NewTester(a.logsView, 510, 400)
	settleKeyboard(tt)
	if !tt.HasText("log") || !tt.HasText("读取文件") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("日志类型 · 全部类型", "Git 调用"); err != nil {
		t.Fatal(err, tt.Menu())
	}
	settleKeyboard(tt)
	if !tt.HasText("筛选 · 1") || a.UIState().Diagnostics.Visible != 2 {
		t.Fatal("scope", tt.Texts(), a.error)
	}
	tt.Click("搜索诊断日志")
	tt.Type("none")
	settleKeyboard(tt)
	if tt.HasText("任务 / Git 调用") || !tt.HasText("暂无匹配日志") {
		t.Fatal("bad empty list", tt.Texts())
	}
	if err := tt.Click("清除全部日志条件"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.UIState().Diagnostics.Visible != 3 || mustUICommandResult(t, a, a.commands.LatestID()).CommandID != "diagnostics.filters.clear" {
		t.Fatal("reset", a.error, tt.Texts())
	}
	diagnosticExecute(t, a, "select", `{"target":"`+diagnostic.Default.Run()+`/2"}`)
	diagnosticExecute(t, a, "section", `{"section":"stdin"}`)
	settleKeyboard(tt)
	if !tt.HasText("本次命令没有标准输入") {
		t.Fatal(tt.Texts())
	}
	diagnosticExecute(t, a, "section", `{"section":"stdout"}`)
	settleKeyboard(tt)
	tt.Click("搜索输出")
	tt.Click("查找文本")
	tt.Type("[")
	tt.Click("正则表达式")
	settleKeyboard(tt)
	if !tt.HasText("正则无效 · 缺少 ]") {
		t.Fatal(tt.Texts())
	}
	tt.Click("查找文本")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("nothing")
	settleKeyboard(tt)
	if !tt.HasText("没有匹配") || tt.HasText("正则无效") {
		t.Fatal(tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Alpha")
	settleKeyboard(tt)
	if !tt.HasText("/ 3") {
		t.Fatal("match count not restored", tt.Texts())
	}
	for _, d := range []*diagnostic.Detail{{Omitted: "unavailable"}, {InputTruncated: true}, {Incomplete: true}, {InputBytes: 12}} {
		showLogRecord(a, diagnostic.Entry{ID: 9, Run: "r", Detail: d}, "stdin")
		if strings.Contains(logPanel(a).Model.Detail().Note, "没有标准输入") {
			t.Fatal("unknown stream reported empty")
		}
	}
}
func TestReviewReferencePickerAndNote(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	p := a.current().current()
	create := func(title string) collaboration.Result {
		return collabRun(t, a, p, "todo.create", collaboration.Request{Title: title}).Data.(collaboration.Result)
	}
	first := create("应能查到的早期条目")
	for i := 0; i < 25; i++ {
		create(fmt.Sprintf("其他项目 %d", i))
	}
	editor := "todo:new-composite"
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: editor})
	req, cmd, err := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(a.current()), p.ID(), editor)
	if err != nil {
		t.Fatal(err)
	}
	req.Title = "汇总"
	collabRun(t, a, p, "collaboration.draft", req)
	x := collabRun(t, a, p, cmd, req).Data.(collaboration.Result)
	readRun(t, a, wait, "todo.open", actionExample{Target: x.ID})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "tag", Target: "composite"})
	tt := ui.NewTester(a.view, 1000, 662)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
	}
	open := func() {
		t.Helper()
		click("添加引用")
		if err := tt.ChooseMenuItem("搜索全部可引用项…"); err != nil {
			t.Fatal(err, tt.Menu())
		}
		settleKeyboard(tt)
	}
	open()
	tt.Type("早期")
	settleKeyboard(tt)
	if !tt.HasText("应能查到的早期条目") {
		t.Fatal(tt.Texts())
	}
	click("取消")
	open()
	tt.Type("#1")
	settleKeyboard(tt)
	if !tt.HasText("1 项 · ↑↓") {
		t.Fatal("number query must be exact", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	settleKeyboard(tt)
	todo := a.collaboration.store.NumberedSnapshot().Todos[x.ID]
	if len(todo.Items) != 1 || todo.Items[0].Target != first.ID || p.notes.List().Tag != "composite" {
		t.Fatal("wrong target or filter", a.error)
	}
	item := todo.Items[0]
	tt.SetSize(640, 445)
	settleKeyboard(tt)
	add, ok := tt.Find("添加引用")
	bell, _ := tt.Find("通知记录")
	if !ok || add.W == 0 || add.X+add.W >= bell.X {
		t.Fatal(add, bell)
	}
	tt.SetSize(1000, 660)
	settleKeyboard(tt)
	click(fmt.Sprintf("引用 #%d 操作", item.PublicNumber))
	if err := tt.ChooseMenuItem("编辑说明"); err != nil {
		t.Fatal(err)
	}
	split := a.tabLayouts[p.Kind()].PaneSplit
	tt.SetSize(720, 442)
	settleKeyboard(tt)
	for _, name := range []string{"保存说明", "收起（保留草稿）", "引用说明"} {
		r, ok := tt.Find(name)
		if !ok || r.H == 0 || r.Y+r.H > 442 {
			t.Fatal(name, r)
		}
	}
	if !tt.HasText("→ #1") {
		t.Fatal(tt.Texts())
	}
	click("引用说明")
	tt.Type(strings.Repeat("文", 171))
	settleKeyboard(tt)
	if !tt.HasText("超出 1 字节") {
		t.Fatal(tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	settleKeyboard(tt)
	if p.notes.Editing() == "" {
		t.Fatal("oversize note published")
	}
	tt.Key(0, ui.KeyBackspace)
	settleKeyboard(tt)
	if !tt.HasText("510 / 512 字节") {
		t.Fatal(tt.Texts())
	}
	click("保存说明")
	if len(a.collaboration.store.Snapshot().Todos[x.ID].Items[0].Note) != 510 || a.tabLayouts[p.Kind()].PaneSplit != split || p.notes.List().Tag != "composite" {
		t.Fatal("note or split", a.error)
	}
}
