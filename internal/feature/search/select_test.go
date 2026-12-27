package search

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/tablecolumns"
)

// pageHost keeps a page with four matches, the first of which is selected and
// has its file.
type pageHost struct {
	featuretest.Host
	page    Page
	columns tablecolumns.Columns
	epoch   uint64
	stopped int
	reads   []string
	unsaved error
	saved   int
	refuse  bool
}

func newPageHost() *pageHost {
	s := shown()
	v, _ := s.Unread("rev")
	return &pageHost{page: Page{Open: true, Window: true, Revision: "rev", List: "list", Selection: "selection", State: s.Asking(v).WithNearby(v, fileA)}}
}

func (h *pageHost) Page() Page       { return h.page }
func (h *pageHost) SetState(v State) { h.page.State = v }
func (h *pageHost) StopOpening()     { h.stopped++ }
func (h *pageHost) ReadNearby(*cmdexec.Execution) {
	if v, ok := h.page.State.Unread(h.page.Revision); ok {
		h.reads = append(h.reads, v.Hit.Path)
	}
}
func (h *pageHost) Place() (string, cmdkernel.Guard) {
	return "/repo", cmdkernel.Guard{Owner: cmdkernel.Owner{RepoIdentity: "repo", PageID: "page"}, SourceEpoch: h.epoch + 1, PageIncarnation: 1}
}
func (h *pageHost) Columns() tablecolumns.Columns     { return h.columns }
func (h *pageHost) SetColumns(v tablecolumns.Columns) { h.columns = v }
func (h *pageHost) SaveColumns(*cmdexec.Execution) (bool, error) {
	h.saved++
	return true, h.unsaved
}
func (h *pageHost) Commit(e *cmdexec.Execution, effects []cmdkernel.Effect, apply func()) error {
	if h.refuse {
		return errors.New("refused")
	}
	_, guard := h.Place()
	return e.Kernel.Commit(guard, effects, func() cmdkernel.StateToken { apply(); return cmdkernel.StateToken{} })
}

func pages(h *pageHost) featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func TestSelectingAMatchTellsWhatChanged(t *testing.T) {
	h := newPageHost()
	e := pages(h).Run(t, "search.select", `{"path":"z.go","line":"9","projectionToken":"list","selectionToken":"selection"}`)
	featuretest.ExpectKinds(t, e, "search.selection.applied")
	effect := featuretest.Effects(e)[0]
	before, after := feature.SelectionFact.In(effect.Before), feature.SelectionFact.In(effect.After)
	if before.Path != "a.go" || before.Line != 1 || before.Index != 1 || before.SelectedCount != 1 || after.Path != "z.go" || after.Line != 9 || after.Index != 4 || after.Count != 4 || after.Kind != "code" || after.Revision != "rev" || before.SelectionKey == after.SelectionKey || effect.Before.Owner.PageID != "page" || effect.After.Owner.PageID != "page" {
		t.Error(before, after)
	}
	asked := feature.LifecycleFact.In(e.Kernel.Result.Target)
	if asked == nil || asked.Operation != "search.select" || asked.Location != "/repo" || feature.SelectionFact.In(e.Kernel.Result.Target).Line != 9 {
		t.Error(asked)
	}
	s := h.page.State
	if s.Row() != 3 || !slices.Equal(s.Marked().Sorted(), []int{3}) || s.Delivery().Row != 3 || h.stopped != 1 || !slices.Equal(h.reads, []string{"z.go"}) {
		t.Error(s.Row(), s.Marked().Sorted(), s.Delivery(), h.stopped, h.reads)
	}
}

func TestSelectingWithoutScrolling(t *testing.T) {
	h := newPageHost()
	version := h.page.State.Version()
	pages(h).Run(t, "search.select", `{"path":"a.go","line":"3","reveal":false}`)
	if s := h.page.State; s.Row() != 1 || s.Version() != version || h.stopped != 1 {
		t.Error(s.Row(), s.Version(), h.stopped)
	}
	// Selecting more leaves alone what the cursor opens or reads.
	h = newPageHost()
	e := pages(h).Run(t, "search.select", `{"mode":"all","projectionToken":"list","reveal":false}`)
	if featuretest.ExpectKinds(t, e, "search.selection.applied"); h.stopped != 0 || h.page.State.Marked().Len() != 4 || h.reads != nil {
		t.Error(h.stopped, h.page.State.Marked().Sorted(), h.reads)
	}
	// The same selection changes nothing, and scrolls all the same.
	e = pages(h).Run(t, "search.select", `{"mode":"all","projectionToken":"list"}`)
	if featuretest.ExpectKinds(t, e); h.stopped != 0 || h.page.State.Delivery().Version == 0 {
		t.Error(h.stopped, h.page.State.Delivery())
	}
}

func TestWaysToSelect(t *testing.T) {
	for _, c := range []struct {
		arguments string
		row       int
		rows      []int
	}{
		{`{"path":"a.go","line":"3"}`, 1, []int{1}},
		{`{"mode":"replace","path":"a.go","line":"3"}`, 1, []int{1}},
		{`{"mode":"toggle","path":"a.go","line":"3"}`, 1, []int{0, 1}},
		{`{"mode":"toggle","path":"a.go","line":"1"}`, 0, nil},
		{`{"mode":"all","projectionToken":"list"}`, 0, []int{0, 1, 2, 3}},
		{`{"mode":"clear"}`, 0, nil},
		{`{"mode":"clear","cursor":"4"}`, 3, nil},
		{`{"mode":"range","projectionToken":"list","first":"2","last":"3"}`, 0, []int{1, 2}},
		{`{"mode":"range","projectionToken":"list","first":"4","last":"3","operation":"add","cursor":"2"}`, 1, []int{0, 2, 3}},
		{`{"mode":"range","projectionToken":"list","first":"1","last":"1","operation":"remove"}`, 0, nil},
		{`{"mode":"range","projectionToken":"list","first":"2","last":"2","operation":"replace"}`, 0, []int{1}},
		{`{"mode":"ranges","projectionToken":"list","ranges":[{"first":"1","last":"4","operation":"add"},{"first":"2","last":"3","operation":"remove"}]}`, 0, []int{0, 3}},
	} {
		h := newPageHost()
		pages(h).Run(t, "search.select", c.arguments)
		if s := h.page.State; s.Row() != c.row || !slices.Equal(s.Marked().Sorted(), c.rows) {
			t.Error(c.arguments, s.Row(), s.Marked().Sorted())
		}
	}
}

func TestBulkSelectionLeavesTheCursor(t *testing.T) {
	for _, arguments := range []string{`{"mode":"all","projectionToken":"list"}`, `{"mode":"clear"}`, `{"mode":"range","projectionToken":"list","first":"1","last":"2"}`} {
		h := newPageHost()
		h.page.State = h.page.State.WithSelection(2, []int{2})
		if pages(h).Run(t, "search.select", arguments); h.page.State.Row() != 2 {
			t.Error(arguments, h.page.State.Row())
		}
	}
}

func TestSelectingAMatchWhoseFileWasNeverRead(t *testing.T) {
	h := newPageHost()
	h.page.State = shown()
	pages(h).Run(t, "search.select", `{"mode":"clear"}`)
	if h.stopped != 1 || !slices.Equal(h.reads, []string{"a.go"}) {
		t.Error(h.stopped, h.reads)
	}
}

func TestSelectionsThatAreRefused(t *testing.T) {
	const bulk = `"projectionToken":"list"`
	for _, c := range []struct{ arguments, reason string }{
		{`{}`, "请同时指定结果路径和行号"},
		{`{"path":"a.go"}`, "请同时指定结果路径和行号"},
		{`{"mode":"toggle","line":"1"}`, "请同时指定结果路径和行号"},
		{`{"path":"a.go","line":"x"}`, "请输入有效的行号"},
		{`{"path":"a.go","line":"0"}`, "请输入有效的行号"},
		{`{"path":"a.go","line":"2"}`, "此路径和行号不在当前搜索结果中"},
		{`{"mode":"clear","path":"a.go"}`, "此选择方式不接受结果路径和行号"},
		{`{"mode":"clear","line":"1"}`, "此选择方式不接受结果路径和行号"},
		{`{"mode":"clear","first":"1"}`, "此选择方式不接受单个结果区间"},
		{`{"mode":"clear","last":"1"}`, "此选择方式不接受单个结果区间"},
		{`{"mode":"ranges","operation":"add",` + bulk + `}`, "此选择方式不接受单个结果区间"},
		{`{"mode":"range","ranges":[],` + bulk + `}`, "此选择方式不接受结果区间数组"},
		{`{"mode":"all"}`, "批量选择需要结果列表版本"},
		{`{"mode":"range","first":"1","last":"1"}`, "批量选择需要结果列表版本"},
		{`{"mode":"ranges","ranges":[{"first":"1","last":"1"}]}`, "批量选择需要结果列表版本"},
		{`{"mode":"ranges",` + bulk + `}`, "请指定结果区间"},
		{`{"mode":"range","first":"0","last":"1",` + bulk + `}`, "请输入当前结果列表内的行序号"},
		{`{"mode":"range","first":"1","last":"5",` + bulk + `}`, "请输入当前结果列表内的行序号"},
		{`{"mode":"clear","cursor":"5"}`, "请输入当前结果列表内的行序号"},
		{`{"mode":"clear","projectionToken":"older"}`, "结果列表已变化"},
		{`{"mode":"clear","selectionToken":"older"}`, "结果选择已变化"},
	} {
		h := newPageHost()
		pages(h).Refuses(t, "search.select", c.arguments, c.reason)
		if s := h.page.State; s.Row() != 0 || s.Marked().Len() != 1 || h.stopped != 0 {
			t.Error(c.arguments, "changed the page")
		}
	}
	if _, _, err := shown().chosenBy(SelectRequest{Mode: "other"}); err == nil {
		t.Error("another way to select")
	}
	if _, _, err := shown().chosenBy(SelectRequest{Mode: "range", First: "1", Last: "1", Operation: "other", ProjectionToken: "list"}); err == nil {
		t.Error("another operation")
	}
}

func TestPagesWithoutMatchesToSelect(t *testing.T) {
	for _, c := range []struct {
		change      func(*Page)
		reason      string
		unavailable string
	}{
		{func(p *Page) { p.Unavailable = true }, "仓库暂不可用", ""},
		{func(p *Page) { p.Reading = true }, "请等待读取完成", "请等待读取完成"},
		{func(p *Page) { p.Restoring = true }, "请等待读取完成", "请等待读取完成"},
		{func(p *Page) { p.State = p.State.Awaiting(Target{}) }, "请等待读取完成", "请等待读取完成"},
		{func(p *Page) { p.Open, p.History = false, true }, "请先打开代码搜索结果", "请先打开代码搜索结果"},
		{func(p *Page) { p.Open = false }, "当前页面没有搜索结果", "当前页面没有搜索结果"},
		{func(p *Page) { p.State = New() }, "当前页面没有搜索结果", "当前页面没有搜索结果"},
		{func(p *Page) { p.Covered = true }, "", "请先关闭当前面板"},
	} {
		h := newPageHost()
		c.change(&h.page)
		if c.reason != "" {
			pages(h).Refuses(t, "search.select", `{"path":"a.go","line":"3"}`, c.reason)
			if _, err := Step(h, StepRequest{}); err == nil || !strings.Contains(err.Error(), c.reason) {
				t.Error(c.reason, err)
			}
		}
		if got := unavailable(h, feature.Question{}); got != c.unavailable {
			t.Error(c.unavailable, got)
		}
	}
	// Without a window only the files that are there already can be shown.
	h := newPageHost()
	h.page.Window = false
	serial := h.page.State.Version()
	pages(h).Run(t, "search.select", `{"path":"a.go","line":"1","reveal":true}`)
	if h.page.State.Version() <= serial || h.page.State.Delivery().Row != 0 {
		t.Error("explicit reveal of a loaded row was ignored")
	}
	pages(h).Refuses(t, "search.select", `{"path":"z.go","line":"9"}`, "此命令需要应用窗口")
	pages(h).Run(t, "search.select", `{"path":"a.go","line":"3"}`)
	if h.page.State.Row() != 1 {
		t.Error("a known file needs a window")
	}
}

func TestStepping(t *testing.T) {
	for _, c := range []struct {
		previous  bool
		row, want int
	}{{false, 0, 1}, {false, 3, 3}, {true, 2, 1}, {true, 0, 0}, {false, -1, 0}, {true, -1, 0}} {
		h := newPageHost()
		h.page.State = h.page.State.WithSelection(c.row, []int{0, 1, 2})
		intent, err := Step(h, StepRequest{Previous: c.previous, ProjectionToken: "list", SelectionToken: "selection"})
		if err != nil {
			t.Fatal(err)
		}
		start, err := intent.Start(h)
		if asked := feature.LifecycleFact.In(start.Target); err != nil || asked == nil || asked.Operation != "search.navigate" {
			t.Error(err, start)
		}
		v := intent.(*selecting)
		if v.row != c.want || !slices.Equal(v.rows, []int{c.want}) || !v.reveal {
			t.Error(c, v.row, v.rows)
		}
	}
	for _, args := range []StepRequest{{ProjectionToken: "older"}, {SelectionToken: "older"}} {
		if _, err := Step(newPageHost(), args); err == nil {
			t.Error("stepping in older results", args)
		}
	}
}

func TestSelectionDoesNotOutliveItsPage(t *testing.T) {
	for name, change := range map[string]func(*pageHost){
		"list": func(h *pageHost) { h.page.List = "later" }, "selection": func(h *pageHost) { h.page.Selection = "later" },
		"page": func(h *pageHost) { h.epoch++ }, "refused": func(h *pageHost) { h.refuse = true },
	} {
		h := newPageHost()
		v, err := pages(h).Prepare("search.select", `{"path":"a.go","line":"3"}`)
		if err != nil {
			t.Fatal(err)
		}
		e := pages(h).Start(t, "search.select", v)
		change(h)
		if err := v.Apply(h, e); err == nil || h.page.State.Row() != 0 || h.reads != nil {
			t.Error(name, err, h.page.State.Row())
		}
	}
}

func TestFileArrivesWhileTheCursorStays(t *testing.T) {
	h := newPageHost()
	v, err := pages(h).Prepare("search.select", `{"path":"z.go","line":"9"}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Apply(h, pages(h).Start(t, "search.select", v)); err != nil {
		t.Fatal(err)
	}
	guard := func() cmdkernel.Guard { return v.(feature.Reader).TaskGuard(7) }
	_, want := h.Place()
	want.Requests = []cmdkernel.RequestFence{{Lane: "search-context", Generation: 7}}
	if got := guard(); !reflect.DeepEqual(got, want) {
		t.Error(got)
	}
	h.page.State, h.page.Selection = h.page.State.WithSelection(3, []int{0, 1}), "later"
	if reflect.DeepEqual(guard(), feature.Gone()) {
		t.Error("selecting more gives up the file of the cursor")
	}
	for name, change := range map[string]func(*pageHost){
		"closing": func(h *pageHost) { h.Closes = true }, "page": func(h *pageHost) { h.epoch++ },
		"list": func(h *pageHost) { h.page.List = "later" }, "cursor": func(h *pageHost) { h.page.State = h.page.State.WithSelection(1, nil) },
	} {
		kept := *h
		change(h)
		if !reflect.DeepEqual(guard(), feature.Gone()) {
			t.Error(name, "still wants the file")
		}
		*h = kept
	}
}

func TestArrangingColumns(t *testing.T) {
	h := newPageHost()
	seen := feature.NewColumnsState(h.columns).Token
	e := pages(h).Run(t, "search.columns", `{"columnOrder":["text","line","path"]}`)
	featuretest.ExpectKinds(t, e, "reading.presentation.applied", "search.columns.saved")
	if feature.PresentationFact.In(featuretest.Effects(e)[0].After).Kind != "search-columns" || !slices.Equal(h.columns.Order, []string{"text", "line", "path"}) || h.saved != 1 {
		t.Error(h.columns, h.saved)
	}
	pages(h).Refuses(t, "search.columns", `{"reset":true,"projectionToken":"`+seen+`"}`, "搜索列布局已变化")
	for _, c := range []struct {
		change func(*Page)
		reason string
	}{
		{func(p *Page) { p.Unavailable = true }, "仓库暂不可用"},
		{func(p *Page) { p.Restoring = true }, "请等待页面恢复完成"},
		{func(p *Page) { p.State = p.State.Awaiting(Target{}) }, "请等待搜索恢复完成"},
		{func(p *Page) { p.Open = false }, "当前页面不支持搜索列布局"},
	} {
		h := newPageHost()
		c.change(&h.page)
		pages(h).Refuses(t, "search.columns", `{"reset":true}`, c.reason)
	}
	h.page.Reading = true
	if _, err := pages(h).Prepare("search.columns", `{"reset":true}`); err != nil {
		t.Error("columns wait for a read", err)
	}
}

func TestFormOfTheSelection(t *testing.T) {
	want := map[string]string{"path": " replace toggle", "line": " replace toggle", "first": "range", "last": "range", "operation": "range", "ranges": "ranges", "cursor": " replace toggle all clear range ranges"}
	for argument, modes := range want {
		var got []string
		for _, mode := range []string{"", "replace", "toggle", "all", "clear", "range", "ranges"} {
			if AsksToSelect(argument, mode) {
				got = append(got, mode)
			}
		}
		if strings.Join(got, " ") != modes {
			t.Error(argument, got)
		}
	}
	if v := shown().WithSelection(3, nil).FormValues(); !reflect.DeepEqual(v, map[string]string{"path": "z.go", "line": "9"}) || len(New().FormValues()) != 0 {
		t.Error(v)
	}
}

func (h *pageHost) Actions() PageActions     { return h }
func (*pageHost) SavedSearches() RecordStore { panic("page command reached saved searches") }

func TestSingleSearchRegistration(t *testing.T) {
	f := Feature()
	if f.Name != "search" || len(f.Parts) != 3 || len(f.Commands) != 3 || len(f.Rules) != 1 {
		t.Fatal("incomplete search registration")
	}
	expected := map[string]feature.Needs{"search.record.manage": feature.NeedsRepository, "search.select": feature.NeedsPage, "search.columns": feature.NeedsPage}
	for _, c := range f.Commands {
		d := c.Definition()
		if expected[d.ID] != d.Needs {
			t.Error("wrong owner", d.ID, d.Needs)
		}
		delete(expected, d.ID)
	}
	if len(expected) != 0 {
		t.Fatal(expected)
	}
}
