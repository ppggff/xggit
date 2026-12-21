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
		for p.historyLocate().status == "running" {
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("locate did not settle")
			}
		}
		if p.historyLocate().status != "complete" {
			t.Fatal("locate did not complete", p.historyLocate().status)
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
	if _, total := p.historyFindResults().position(p.historyFind.Current); p.historyFind.Current != "" || total != 0 || historyReadingRowsToken(p) != commits {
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

func TestHistoryFindConditionsFollowDraftAndKeepSnapshots(t *testing.T) {
	p := newPage(&gitread.Repo{Path: t.TempDir()}, "History", "history")
	f := workspacesnapshot.AppListFind{Enabled: true, Query: "storage"}
	first := p.resolveLocate(f)
	if first.key == "" || len(first.terms) != 1 {
		t.Fatal("missing literal condition")
	}
	f.Current = "another row"
	if p.resolveLocate(f) != first {
		t.Fatal("moving the current hit rebuilt the query")
	}
	snapshot := *p
	check := func() {
		t.Helper()
		want := findTerms(f)
		got := p.resolveLocate(f)
		if !slices.Equal(got.terms, want) || got.key != gitread.EncodeTerms(want) {
			t.Fatalf("stale resolution for %+v: got %v, want %v", f, got.terms, want)
		}
		if len(want) != 0 {
			want[0].Text = "edited"
			if got.terms[0].Text == "edited" {
				t.Fatal("command edit mutated published conditions")
			}
		}
	}
	f.Kind = "author"
	check()
	f.Regexp = true
	check()
	f.Pinned = first.key
	check()
	f.Editing = "0"
	check()
	f = workspacesnapshot.AppListFind{Enabled: true, Query: "/message x OR", PreviousTerms: first.key}
	check()
	f.PreviousTerms = ""
	check()
	f.Query = "/message x OR /author y"
	check()
	if snapshot.locateConditions != first || first.terms[0].Text != "storage" {
		t.Fatal("editing a query changed the old page")
	}

	list := p.historyListProjection()
	p.scan = historyScan{key: p.resolveLocate(f).key, result: &historyLocateResult{ids: []string{"hidden"}}}
	if allocs := testing.AllocsPerRun(100, func() {
		if i, n := p.findInHistoryList(list, f).position("hidden"); i != 1 || n != 1 {
			t.Fatal("lost complete results")
		}
	}); allocs != 0 {
		t.Fatalf("reading completed results allocated %.1f times", allocs)
	}
	p.historyIndex = &gitread.HistoryIndex{}
	if _, n := p.findInHistoryList(list, f).position("hidden"); n != 0 {
		t.Fatal("resolved conditions reused results from another index")
	}
}

func TestHistoryFindLocalHitsKeepPublishedRowsAndOrder(t *testing.T) {
	p := newPage(&gitread.Repo{Path: t.TempDir()}, "History", "history")
	p.historyFind.Enabled = true
	var all, even, odd, sparse []listFindHit
	for i := range 260 {
		h := listFindHit{id: fmt.Sprintf("%040x", i+1), row: i}
		message := "sample"
		all = append(all, h)
		if i%2 == 0 {
			message += " even"
			even = append(even, h)
			switch i / 2 {
			case 0, 63, 64, 65, 127, 128, 129:
				message += " special"
				sparse = append(sparse, h)
			}
		} else {
			message += " odd"
			odd = append(odd, h)
		}
		p.graph.Rows = append(p.graph.Rows, graph.Row{Commit: &gitread.Commit{OID: h.id, Message: message}})
	}
	check := func(query string, want []listFindHit) []listFindHit {
		t.Helper()
		p.historyFind.Query = query
		hits := p.historyFindResults().hits
		if !slices.Equal(hits, want) || cap(hits) != len(hits) {
			t.Fatalf("%q: got %d hits (cap %d), want %d in row order", query, len(hits), cap(hits), len(want))
		}
		return hits
	}
	first := check("sam", all)
	if same := check("sample", all); &same[0] != &first[0] {
		t.Fatal("unchanged result copied during prefix extension")
	}
	previous := check("sample even", even)
	snapshot := *p
	check("sample even spec", sparse)
	check("sample even", even)
	check("sample odd", odd)
	check("sample odd!", nil)
	check("sample", all)
	check("sample even spec", sparse)
	if !slices.Equal(first, all) || !slices.Equal(previous, even) || !slices.Equal(snapshot.historyFindResults().hits, even) {
		t.Fatal("later edits modified an earlier result or copied page")
	}
	// Equal cardinality on a different document cannot justify reuse.
	p.graph.Rows = []graph.Row{{Commit: &gitread.Commit{OID: "one", Message: "sample"}}}
	check("sample", []listFindHit{{id: "one", row: 0}})
	p.graph.Rows = []graph.Row{{Commit: &gitread.Commit{OID: "two", Message: "sample"}}}
	check("sam", []listFindHit{{id: "two", row: 0}})
}

func TestHistoryFindLocalHitsRespectEnrichmentIndex(t *testing.T) {
	p := newPage(&gitread.Repo{Path: t.TempDir()}, "History", "history")
	p.historyIndex = &gitread.HistoryIndex{}
	one := gitread.Commit{OID: "one", SummaryOnly: true, Message: "title"}
	two := gitread.Commit{OID: "two", SummaryOnly: true, Message: "title"}
	full := gitread.Commit{OID: "one", Message: "title\n\nHidden body"}.WithIdentity(gitread.CommitIdentity{Committer: "Reviewer"})
	p.graph.Rows = []graph.Row{{Commit: &one}, {Commit: &two}}
	p.enrich = historyEnrichment{index: p.historyIndex, blocks: []map[string]gitread.Commit{{"one": full}}}
	p.historyFind.Enabled = true
	check := func(q string, want ...listFindHit) historyFindCache {
		t.Helper()
		p.historyFind.Query = q
		got := p.historyFindResults()
		if !slices.Equal(got.hits, want) {
			t.Fatalf("query %q: got %v, want %v", q, got.hits, want)
		}
		return got
	}
	check("hidden", listFindHit{"one", 0})
	check("REVIEWER", listFindHit{"one", 0})
	check("later")
	p.enrich.blocks = append(p.enrich.blocks, map[string]gitread.Commit{
		"two":    {OID: "two", Message: "title\n\nLater body"},
		"hidden": {OID: "hidden", Message: "Later outside visible graph"},
	})
	before := check("later", listFindHit{"two", 1})
	after := check("body", listFindHit{"one", 0}, listFindHit{"two", 1})
	if len(before.blockByRow) != 2 || len(after.blockByRow) != 2 || &before.blockByRow[0] != &after.blockByRow[0] {
		t.Fatal("query edit rebuilt the same body index")
	}
	p.graph.Rows = []graph.Row{{Commit: &two}}
	check("body", listFindHit{"two", 0})
	if !slices.Equal(before.blockByRow, []uint8{1, 2}) || !one.SummaryOnly || !two.SummaryOnly {
		t.Fatal("new graph mutated previous snapshot or original summaries")
	}
	// A block number that does not fit must fall back to an OID lookup.
	p.enrich.blocks = append(p.enrich.blocks, make([]map[string]gitread.Commit, 254)...)
	p.enrich.blocks[1], p.enrich.blocks[255] = nil, p.enrich.blocks[1]
	if got := check("later", listFindHit{"two", 0}); got.blockByRow != nil {
		t.Fatal("block number would wrap")
	}
	p.historyIndex = &gitread.HistoryIndex{}
	check("later")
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
