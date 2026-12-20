package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/viewui"
	"xggit/internal/workspacesnapshot"
)

func TestHistoryListFindRevealsCompleteMatchesAndRestoresWithoutMoving(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	readRun(t, a, wait, "history.search", uiCommandArgs{Query: uiText("")})
	before := cloneUIQuery(p.query)
	commits := historyReadingRowsToken(p)
	selection, job := historySelectionToken(p), p.historyJob.seq
	queue := make(chan func(), 32)
	a.uiPost = func(fn func()) { queue <- fn }
	t.Cleanup(a.stopHistoryWake)
	wait = waitReadQueue(a, queue, t)
	awaitLocate := func() {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for cliLocateStatus(p) == "running" {
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("locate did not settle")
			}
		}
		if cliLocateStatus(p) != "complete" {
			t.Fatal("locate did not complete", cliLocateStatus(p))
		}
	}
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 650)
	if err := tt.Click("搜索模式 · 过滤"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("定位"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("定位历史匹配项"); err != nil {
		t.Fatal(err)
	}
	tt.Type("reading fixture")
	tt.Key(0, ui.KeyEnter)
	if p.historyFind.Current != "" || p.scan.step != "next" {
		t.Fatalf("Enter must queue a move while only the loaded hits are known: %+v", p.historyFind)
	}
	awaitLocate()
	if p.historyFind.Current != p.graph.Rows[0].Commit.OID {
		t.Fatalf("Enter did not locate first match: %+v, %s", p.historyFind, a.error)
	}
	readRun(t, a, wait, "history.find", uiCommandArgs{Direction: "previous"})
	if p.historyFind.Current != p.graph.Rows[1].Commit.OID || p.historyRevealIndex != 1 {
		t.Fatalf("previous did not wrap to second match: %+v", p.historyFind)
	}
	var frame historyFrame
	ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, s, p) }, 1100, 650)
	if frame.model.Count() != 2 || frame.model.Values().FindStatus != "2 / 2" || !strings.Contains(frame.model.Row(0).FindPreview, "Reading Fixture") || len(frame.model.Row(0).AuthorMatches) != 1 {
		t.Fatal("author match was not projected as a visible highlight", frame.model.Values().FindStatus)
	}
	if p.historyJob.seq != job || !reflect.DeepEqual(p.query, before) || historyReadingRowsToken(p) != commits || historySelectionToken(p) != selection {
		t.Fatal("locate changed the applied Git query, rows or selection")
	}
	tt.Frame()
	if p.historyRevealIndex >= 0 || p.historyFindReveal != 0 {
		t.Fatal("native reveal can replay on a later mount")
	}
	saved := roundTripFindPage(t, capturePage(p))
	restored := newPage(p.repo, p.title, p.kind)
	applyPageInputs(restored, saved)
	if restored.historyFind != p.historyFind || restored.historyRevealIndex >= 0 || restored.historyFindReveal != 0 {
		t.Fatal("restart did not restore mode and hit independently of motion")
	}
	readRun(t, a, wait, "history.find", uiCommandArgs{Query: uiText("missing")})
	readRun(t, a, wait, "history.find", uiCommandArgs{Direction: "next"})
	awaitLocate()
	if p.historyFind.Current != "" || len(p.historyFindResults().hits) != 0 || historyReadingRowsToken(p) != commits {
		t.Fatal("no-result locate changed the list or carried over a previous hit")
	}
}

func TestTodoListFindHighlightsAndScrollsWithoutChangingSelection(t *testing.T) {
	a, history, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", uiCommandArgs{})
	s := a.current()
	p := s.current()
	target := collabRun(t, a, p, "todo.create", collaboration.Request{Title: "长列表末尾", Body: "说明\nİ needle 中文"}).Data.(collaboration.Result).ID
	for i := range 24 {
		collabRun(t, a, p, "todo.create", collaboration.Request{Title: fmt.Sprintf("Task %02d", i)})
	}
	entries := a.collaborationModel(s, p, false, nil).Entries
	last := slices.IndexFunc(entries, func(entry collaboration.Entry) bool { return entry.ID == target })
	if last < 10 {
		t.Fatal("test match must start offscreen")
	}
	selection := p.todo.Selected
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "filter", Title: "Task"})
	tt := ui.NewTester(a.view, 1100, 780)
	if err := tt.Click("搜索模式 · 过滤"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("定位"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("定位 Todo 与评论"); err != nil {
		t.Fatal(err)
	}
	tt.Type("i NEEDLE 中文")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	list, found := tt.Find("Todo 列表")
	row, rowFound := tt.Find("完成：长列表末尾")
	if !found || !rowFound || row.Y < list.Y || row.Y >= list.Y+list.H || p.todo.ListScroll <= 0 {
		t.Fatalf("native list did not reveal match: list=%+v row=%+v position=%g find=%+v error=%s", list, row, p.todo.ListScroll, p.todo.Find, a.error)
	}
	var model collaborationui.Model
	ui.NewTester(func(c *ui.Context) {
		model = a.collaborationModel(s, p, false, nil)
		a.projectTodoFind(c, s, p, &model)
	}, 1100, 780)
	match := model.SearchMatches[target]
	if len(model.Entries) != 25 || model.LocateCount != 1 || model.LocateTarget != target || len(match.Excerpt) != 1 ||
		match.Snippet[match.Excerpt[0].Start:match.Excerpt[0].End] != "İ needle 中文" || p.todo.Selected != selection {
		t.Fatal("locate altered rows/selection or lost the exact excerpt", model.LocateCount, model.LocateTarget, match)
	}
	state := roundTripFindPage(t, capturePage(p))
	restored := newPage(p.repo, p.title, p.kind)
	applyPageInputs(restored, state)
	if restored.todo.Find != p.todo.Find || restored.todo.FindReveal != 0 || restored.todo.ListScroll != p.todo.ListScroll {
		t.Fatal("restart did not restore mode, row and pose independently of replays")
	}
	readRun(t, a, wait, "page.activate", uiCommandArgs{Page: history.id})
	tt.Frame()
	readRun(t, a, wait, "page.activate", uiCommandArgs{Page: p.id})
	tt.Frame()
	if p.todo.Find.Current != target || p.todo.ListScroll != restored.todo.ListScroll {
		t.Fatal("page change lost find state or moved viewport")
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "find-mode", Target: "filter"})
	if len(a.collaborationModel(s, p, false, nil).Entries) != 24 || p.todo.Query != "Task" {
		t.Fatal("leaving locate did not restore the prior filter")
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "filter", Title: "长列表"})
	project := ui.NewTester(func(c *ui.Context) {
		model = a.collaborationModel(s, p, false, nil)
		a.projectTodoFind(c, s, p, &model)
	}, 1100, 780)
	if len(model.Entries) != 1 || model.Entries[0].ID != target || model.LocateTarget != "" || model.LocateIndex != 0 || model.LocateCount != 0 {
		t.Fatal("filter mode projected the saved locate marker", model.LocateTarget, model.LocateIndex, model.LocateCount)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "find-mode", Target: "locate"})
	project.Frame()
	if model.LocateTarget != target || model.LocateReveal != 0 {
		t.Fatal("returning to locate must restore the marker without replaying motion", model.LocateTarget, model.LocateReveal)
	}
}

func TestTodoListFindMapsUnicodeRangesInOriginalText(t *testing.T) {
	text := "İKİ 中文 İ"
	want := []viewui.TextRange{{Start: 0, End: len("İ")}, {Start: len("İK"), End: len("İKİ")}, {Start: len("İKİ 中文 "), End: len(text)}}
	if got := todoMatchRanges(text, "i", -1); !slices.Equal(got, want) {
		t.Fatalf("all ranges = %v, want %v", got, want)
	}
	if got := todoMatchRanges(text, "i", 1); !slices.Equal(got, want[:1]) {
		t.Fatalf("first range = %v, want %v", got, want[:1])
	}
	entry := collaboration.Entry{Title: "标题", Body: "说明"}
	match := todoSearchMatch(entry, "题 说")
	if len(match.Excerpt) != 1 || match.Snippet[match.Excerpt[0].Start:match.Excerpt[0].End] != "题 说" {
		t.Fatal("search text spanning fields lost its excerpt", match)
	}
}

func BenchmarkTodoListFindProjection(b *testing.B) {
	rows := make([]collaboration.Entry, 10)
	for i := range rows {
		rows[i] = collaboration.Entry{ID: fmt.Sprint(i), Title: "状态记录", Body: strings.Repeat("项目进度更新 ", 1536), Status: "open"}
	}
	projection := &collaborationProjection{search: collaboration.NewEntrySearch(rows)}
	var p page
	var v todoPageState
	v.Find.Enabled, v.Find.Query = true, "项"
	b.ReportAllocs()
	for b.Loop() {
		p.todoFindCache = todoFindCache{}
		p.todoFindResults(projection, rows, v, "")
	}
}

func roundTripFindPage(t *testing.T, saved savedPage) savedPage {
	t.Helper()
	data, err := json.Marshal(encodeAppSavedPage(saved))
	if err != nil {
		t.Fatal(err)
	}
	var workspace workspacesnapshot.AppSavedPage
	if err := json.Unmarshal(data, &workspace); err != nil {
		t.Fatal(err)
	}
	return decodeAppSavedPage(workspace)
}

func TestHistoryFindTypingMatchesFreshScan(t *testing.T) {
	p := newPage(&gitread.Repo{Path: t.TempDir()}, "History", "history")
	p.historyFind.Enabled = true
	install := func(texts ...string) {
		var rows []graph.Row
		for i, message := range texts {
			rows = append(rows, graph.Row{Commit: &gitread.Commit{OID: fmt.Sprint(i), Message: message}})
		}
		p.graph.Rows = rows
	}
	fresh := newPage(p.repo, "History", "history")
	check := func(query string) {
		t.Helper()
		p.historyFind.Query = query
		fresh.historyFind, fresh.graph = p.historyFind, p.graph
		fresh.historyFindCache = historyFindCache{}
		want := fresh.historyFindResults().hits
		if got := p.historyFindResults().hits; !slices.Equal(got, want) {
			t.Fatalf("query %q: got %v, want %v", query, got, want)
		}
	}
	install("Kernel storage", "STORE", "another key", "中文")
	for _, q := range []string{"s", "st", "stor", "storage", "storagex", "storagexy", "sto", "k", "ke", "中", "中文"} {
		check(q)
	}
	install("中文新行", "中文")
	check("中文新")
}

func TestComparisonListSearchSharesToolbarAndKeepsOriginalRange(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		t.Run(fmt.Sprintf("fixed=%v", fixed), func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "history.search", uiCommandArgs{Query: uiText("")})
			old, next := p.commits[1].OID, p.commits[0].OID
			wait(selectHistory(t, a, p, uiCommandArgs{Mode: "replace", Commits: []string{old, next}}))
			if fixed {
				readRun(t, a, wait, "comparison.pin", uiCommandArgs{})
				p = a.current().current()
			} else {
				readRun(t, a, wait, "layout.panel", uiCommandArgs{Panel: "comparison-items", Visible: uiBool(true)})
			}
			before, job := p.comparison, p.historyJob.seq
			s := a.current()
			tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 670)
			if err := tt.Click("搜索当前比较列表"); err != nil {
				t.Fatal(err)
			}
			tt.Type("First")
			if !tt.HasText("First") || tt.HasText("Second") || p.comparisonFind.Query != "First" || p.historyFind.Query != "" {
				t.Fatal("comparison search did not filter actual rows independently", p.comparisonFind, a.error)
			}
			readRun(t, a, wait, "history.find", uiCommandArgs{Mode: "locate"})
			tt.Frame()
			if !tt.HasText("First") || !tt.HasText("Second") {
				t.Fatal("locate should retain the comparison rows")
			}
			readRun(t, a, wait, "history.find", uiCommandArgs{Direction: "next"})
			if p.comparisonFind.Current != old || p.comparison != before || p.historyJob.seq != job {
				t.Fatal("search moved the comparison while locating the matching row", p.comparisonFind)
			}
			tt.Frame()
			if p.historyFindReveal != 0 || p.historyRevealIndex != -1 {
				t.Fatal("compare list did not consume its reveal")
			}
			saved := roundTripFindPage(t, capturePage(p))
			restored := newPage(p.repo, p.title, p.kind)
			applyPageInputs(restored, saved)
			if restored.comparisonFind != p.comparisonFind || restored.historyFind != p.historyFind {
				t.Fatal("workspace did not retain independent list searches")
			}
		})
	}
}
