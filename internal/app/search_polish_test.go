package app

import (
	"fmt"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestSearchPolishRecords(t *testing.T) {
	for _, kind := range []string{"history", "search"} {
		for _, act := range []string{"enter", "arrows", "confirm"} {
			t.Run(kind+"/"+act, func(t *testing.T) {
				a, p, wait := readingFixture(t)
				if kind == "search" {
					readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("hello")})
					p = a.current().current()
				}
				key := recordKey(p.repo)
				a.prefs.Searches = map[string][]search.Record{}
				for i := 0; i < 17; i++ {
					r := makeSearchRecord(a.current(), p, gitread.Query{Kind: "提交信息", Text: fmt.Sprintf("case-%02d", i)}, false)
					r.ID = r.Identified().ID
					r.Starred = i == 0
					a.prefs.Searches[key] = append(a.prefs.Searches[key], r)
				}
				tt := ui.NewTester(a.view, 725, 398)
				click := func(label string) {
					t.Helper()
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					settleKeyboard(tt)
				}
				settleKeyboard(tt)
				click("搜索记录与收藏")
				bulk := "清除未收藏记录 (16)"
				b, ok := tt.Find(bulk)
				if !ok || b.H < 10 || b.Y+b.H > 398 {
					t.Fatal("unreachable footer", b)
				}
				if act == "confirm" {
					click(bulk)
					if len(a.prefs.Searches[key]) != 17 {
						t.Fatal("cleared before confirmation")
					}
					tt.CloseMenu()
					settleKeyboard(tt)
					if len(a.prefs.Searches[key]) != 17 {
						t.Fatal("cancel cleared records")
					}
					click(bulk)
					if err := tt.ChooseMenuItem("确认清除本仓库全部未收藏记录"); err != nil {
						t.Fatal(err, tt.Menu())
					}
					settleKeyboard(tt)
					if got := a.prefs.Searches[key]; len(got) != 1 || !got[0].Starred {
						t.Fatal("confirmation did not keep just favorites", len(got), a.error)
					}
					return
				}
				click("筛选搜索记录")
				tt.Type("case-1")
				settleKeyboard(tt)
				if _, ok := tt.Find(bulk); ok {
					t.Fatal("global clear exposed while filtering")
				}
				if act == "enter" {
					tt.Type("2")
					settleKeyboard(tt)
				} else {
					for i := 0; i < 3; i++ {
						tt.Key(0, ui.KeyDown)
						settleKeyboard(tt)
					}
				}
				before := a.commands.Len()
				tt.Key(0, ui.KeyEnter)
				settleKeyboard(tt)
				if a.commands.Len() != before+1 {
					t.Fatal("replay count", a.commands.Len()-before, a.error)
				}
				result := wait(mustUICommandResult(t, a, a.commands.RequestID(before)))
				if result.CommandID != "search.replay" || result.Status != "completed" || a.current().current().timeline.Query().Text != "case-12" {
					t.Fatal(result.CommandID, result.Status, a.current().current().timeline.Query().Text, a.error)
				}
			})
		}
	}
}

func TestSearchPolishSelectedAndEmpty(t *testing.T) {
	a, p, wait := resultSearchFixture(t)
	readRun(t, a, wait, "search.select", searchExample{Mode: "all", Cursor: "1", ProjectionToken: resultProjectionToken(p)})
	tt := ui.NewTester(a.view, 1100, 580)
	settleKeyboard(tt)
	if !tt.HasText(fmt.Sprintf("已选 %d 行 · %d 个文件", len(p.search.Matches()), p.search.Files())) {
		t.Fatal("missing selected count")
	}
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("nonexistent-search-nine")})
	settleKeyboard(tt)
	if !tt.HasText("此版本中没有找到「nonexistent-search-nine」") || tt.HasText("layout-resize/search-results") {
		t.Fatal("empty results retained the split")
	}
	if err := tt.Click("修改搜索词"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if last := mustUICommandResult(t, a, a.commands.LatestID()); last.CommandID != "ui.focus" || last.Status != "completed" {
		t.Fatal("empty focus", last.CommandID, last.Status, a.error)
	}
	if err := tt.Click("搜索记录"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !a.current().current().searchPanel.Open() {
		t.Fatal("missing records from empty view", a.error)
	}
	tt.Key(0, ui.KeyEscape)
	settleKeyboard(tt)
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "code", Query: cmdexec.Text("hello")})
	settleKeyboard(tt)
	if !tt.HasText("layout-resize/search-results") {
		t.Fatal("split not restored")
	}
}
func TestSearchPolishRetryAndDraft(t *testing.T) {
	a, p, wait := resultSearchFixture(t)
	submitted := p.search.Query().Text
	r := wait(a.ExecuteUICommand(a.pageCommandRequest("history.search", string(cmdexec.EncodeArgs(searchExample{Page: p.ID(), Kind: "code", Regexp: cmdexec.Bool(true), Query: cmdexec.Text("[bad")})))))
	if r.Status != "failed" {
		t.Fatal(r.Status)
	}
	readRun(t, a, wait, "search.input", historyMenuInput{Query: cmdexec.Text("hello")})
	tt := ui.NewTester(a.view, 840, 565)
	settleKeyboard(tt)
	if !tt.HasText("当前结果来自「" + submitted + "」") {
		t.Fatal("missing applied query")
	}
	if err := tt.Click("重试原查询"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	rr := wait(mustUICommandResult(t, a, a.commands.LatestID()))
	if rr.CommandID != "page.query.retry" || rr.Status != "failed" || p.timeline.Draft().Text() != "hello" || p.queries.Failed().Query.Text != "[bad" {
		t.Fatal("retry changed the draft")
	}
}
func TestSearchPolishRawObjects(t *testing.T) {
	a, p, wait := readingFixture(t)
	for _, kind := range []string{"raw-blob", "raw-commit", "raw-tree", "lightweight", "nested"} {
		target, _ := typedTagFixture(t, a, kind)
		readRun(t, a, wait, "tag.open", tabExample{Target: target})
		page := a.current().current()
		raw := strings.HasPrefix(kind, "raw-")
		if page.tagContent.Raw() != raw {
			t.Fatal(kind)
		}
		tt := ui.NewTester(a.view, 990, 600)
		settleKeyboard(tt)
		if raw && (!tt.HasText(page.tagContent.Label()) || tt.HasText("轻量标签") || !tt.HasText("复制对象 ID")) {
			t.Fatal(kind, tt.Texts())
		}
		if kind == "lightweight" && !tt.HasText("轻量标签") {
			t.Fatal("lost tag")
		}
		readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	}
}

func TestSearchPolishBlameIdentityAndRevision(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	for i, path := range []string{"a/src/name.go", "b/src/name.go", "a/src/name.go"} {
		tab := newPage(p.repo, "Blame · name.go", "blame")
		tab.installPageState(tab.WithPath(path))
		tab.installPageState(tab.WithRevision(strings.Repeat("a", 40)))
		if i == 2 {
			tab.installPageState(tab.WithRevision(strings.Repeat("b", 40)))
		}
		s.pages.Append(tab)
	}
	var f pageHeaderFrame
	ui.NewTester(func(c *ui.Context) { f = a.projectPageHeader(c, s) }, 1280, 640)
	tabs := f.model.Tabs()
	for i, part := range []string{"a/…/name.go @ aaaaa", "b/…/name.go", "a/…/name.go @ bbbbb"} {
		tab := tabs[i+1]
		if !strings.Contains(tab.Title, part) || !strings.Contains(tab.Tooltip, s.pages.At(i+1).CurrentPath()) || tab.ID != s.pages.At(i+1).ID() {
			t.Fatal(tab.Title, tab.Tooltip)
		}
	}
}

func TestFileHistoryTabNamesKeepQueryPathAndRevision(t *testing.T) {
	a, origin, _ := readingFixture(t)
	s := a.current()
	for _, name := range []string{"client/main.go", "server/main.go", "client/main.go"} {
		tab := newPage(origin.repo, "file · main.go", "file")
		{
			nextQuery := tab.timeline.Query()
			nextQuery.Path, tab.State = name, tab.WithPath("old.go")
			tab.timeline = tab.timeline.WithQuery(nextQuery)
		}
		{
			nextQuery := tab.timeline.Query()
			nextQuery.Tips = []string{strings.Repeat("a", 40)}
			tab.timeline = tab.timeline.WithQuery(nextQuery)
		}
		if s.pages.Len() == 3 {
			{
				nextQuery := tab.timeline.Query()
				nextQuery.Tips = []string{strings.Repeat("b", 40)}
				tab.timeline = tab.timeline.WithQuery(nextQuery)
			}
		}
		s.pages.Append(tab)
	}
	for _, locale := range []string{"zh-Hans", "en"} {
		a.prefs.Language = locale
		var f pageHeaderFrame
		ui.NewTester(func(c *ui.Context) { f = a.projectPageHeader(c, s) }, 1280, 640)
		tabs := f.model.Tabs()
		for i, suffix := range []string{"client/main.go @ aaaaa", "server/main.go", "client/main.go @ bbbbb"} {
			if !strings.HasPrefix(tabs[i+1].Title, a.tr("文件历史")+" · "+suffix) || strings.Contains(tabs[i+1].Tooltip, "old.go") {
				t.Fatal(tabs[i+1])
			}
		}
		if tabs[0].Title != a.tr("历史") || a.pageTitle(newPage(origin.repo, "搜索 · 历史 · hello", "search")) != a.tr("代码搜索")+" · 历史 · hello" {
			t.Fatal("generated label changed the query or failed to localize", tabs[0])
		}
	}
}
