package search

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/searchui"
	"xggit/internal/searchview"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"
)

func frame() Frame {
	return Frame{
		Revision: "rev", Document: "list", Typed: query, Split: 0.6,
		Values:  searchview.Values{Scene: "scene", SelectionToken: "selection"},
		Columns: tablecolumns.Columns{Order: []string{"text", "path"}}, ColumnsVersion: 6,
		Text: func(s string) string { return "tr " + s },
	}
}

func TestViewShowsTheStateUnderTheNamesOfThePage(t *testing.T) {
	s := newPageHost().page.State.WithSelection(0, []int{0, 2}).WithPosition(stdwidgets.ListPosition{Row: 1, Offset: 2}).RevealedTo(1)
	s = s.WithScroll(s.file.name(), 3, 4)
	v, orders := View(s, frame())
	values := v.Values()
	if values.Scene != "scene" || values.SelectedRow != 0 || values.Files != 3 || !values.Ready || values.Stale || values.Delivery != s.Delivery() || !values.ContextReady || values.ContextID == "" {
		t.Errorf("%+v", values)
	}
	if got := v.Reading(); got.Version != s.Version() || got.LayoutVersion != 6 || got.Position != s.Position() || got.ContextX != 3 || got.ContextY != 4 || got.Split != 0.6 || !slices.Equal(got.Order, []string{"text", "path"}) {
		t.Errorf("%+v", got)
	}
	if v.Document().Values() != (searchview.DocumentValues{ID: "list", Revision: "rev", Query: "hit"}) || v.Document().Len() != 4 || !slices.Equal(v.Selected(), []int{0, 2}) {
		t.Error(v.Document().Values(), v.Selected())
	}
	if row, _ := v.Document().Row(0); row.Path != "a.go" || row.Text != "hit one" || !reflect.DeepEqual(row.Ranges, []searchview.TextRange{{Start: 0, End: 3}}) {
		t.Error(row)
	}
	if v.Text("results") != "tr 代码搜索结果" {
		t.Error(v.Text("results"))
	}
	for key, want := range map[string]Action{
		values.Search.Key:        {"history.search", cmdexec.Args{Kind: "code", Query: cmdexec.Text("hit"), Regexp: cmdexec.Bool(false)}},
		values.ClearQuery.Key:    {"history.search", cmdexec.Args{Kind: "code", Query: cmdexec.Text(""), Regexp: cmdexec.Bool(false)}},
		values.RegexpControl.Key: {"search.input", cmdexec.Args{Regexp: cmdexec.Bool(true)}},
		values.Records.Key:       {"layout.panel", cmdexec.Args{Panel: "search-records", Visible: cmdexec.Bool(true)}},
		values.Previous.Key:      {"search.navigate", cmdexec.Args{Direction: "previous"}},
		values.Next.Key:          {"search.navigate", cmdexec.Args{Direction: "next"}},
		values.OpenResults.Key:   {"results.open", cmdexec.Args{}},
	} {
		if got := orders[key]; !reflect.DeepEqual(got, want) {
			t.Error(key, got)
		}
	}
	for _, control := range []searchview.Control{values.Search, values.ClearQuery, values.RegexpControl, values.Records, values.Next, values.OpenResults} {
		if control.Disabled || control.Selected || control.Label == "" {
			t.Errorf("%+v", control)
		}
	}
	if values.RegexpControl.Caption != ".*" || !strings.Contains(values.RegexpControl.Tooltip, "POSIX ERE") || !strings.HasSuffix(values.Previous.Tooltip, "⇧F3") || !strings.HasSuffix(values.Next.Tooltip, " F3") {
		t.Error(values.RegexpControl, values.Previous.Tooltip, values.Next.Tooltip)
	}
	for _, control := range []searchview.Control{values.Previous, values.Next, values.OpenResults} {
		if control.Scope != "selection" {
			t.Error("a control that is pressed twice acts on the later selection", control)
		}
	}
}

func TestViewDisablesWhatTheSelectionCannotDo(t *testing.T) {
	loading := frame()
	loading.Values.Loading = true
	for name, c := range map[string]struct {
		state                State
		frame                Frame
		previous, next, open bool
	}{
		"nothing searched": {New(), frame(), true, true, true},
		"first":            {shown(), frame(), true, false, false},
		"middle":           {shown().WithSelection(1, nil), frame(), false, false, true},
		"last":             {shown().WithSelection(3, []int{3}), frame(), false, true, false},
		"reading":          {shown().WithSelection(1, []int{1}), loading, true, true, true},
	} {
		v, _ := View(c.state, c.frame)
		if got := v.Values(); got.Previous.Disabled != c.previous || got.Next.Disabled != c.next || got.OpenResults.Disabled != c.open {
			t.Error(name, got.Previous.Disabled, got.Next.Disabled, got.OpenResults.Disabled)
		}
	}
}

func TestViewCountsTheSelection(t *testing.T) {
	for want, rows := range map[string][]int{"": {1}, "tr 已选 2 行 · 1 个文件": {0, 1}, "tr 已选 3 行 · 2 个文件": {0, 1, 3}, "tr 已选 4 行 · 3 个文件": {0, 1, 2, 3}} {
		v, _ := View(shown().WithSelection(0, rows), frame())
		if got := v.Values(); got.Selection != want || strings.Contains(got.OpenResults.Tooltip, " · ") != (want != "") {
			t.Error(rows, got.Selection, got.OpenResults.Tooltip)
		}
	}
}

func TestViewSaysWhatWasSearched(t *testing.T) {
	f := frame()
	f.Typed.Text = "typed"
	v, _ := View(shown(), f)
	if got := v.Values(); !got.Stale || got.Applied != "tr 当前结果来自「hit」" || got.Query.Value != "typed" || got.EmptyTitle != "" || got.ClearQuery.Scope != "typed" {
		t.Error(got.Stale, got.Applied, got.Query, got.EmptyTitle)
	}
	f.Typed = Query{"hit", true}
	if v, _ = View(shown(), f); !v.Values().Stale || !v.Values().RegexpControl.Selected {
		t.Error("the way to search counts")
	}
	if v, _ = View(New(), f); v.Values().Applied != "" {
		t.Error("nothing was searched", v.Values().Applied)
	}
	none := New().WithResults(Target{}, found())
	v, orders := View(none, frame())
	if got := v.Values(); got.EmptyTitle != "tr 此版本中没有找到「hit」" || !reflect.DeepEqual(orders[got.EmptyFocusKey], Action{"ui.focus", cmdexec.Args{Target: "search-input"}}) {
		t.Error(got.EmptyTitle, orders[got.EmptyFocusKey])
	}
	reading, failed := frame(), frame()
	reading.Values.Loading, failed.Values.Error = true, "failed"
	for name, c := range map[string]struct {
		state State
		frame Frame
	}{
		"while it reads": {none, reading}, "after a failure": {none, failed}, "without a text": {New().WithResults(Target{}, Results{}), frame()},
		"on a page of chosen results": {none.Within(shown().Save().MatchSelectedTargets), frame()}, "before the first search": {New(), frame()},
	} {
		if v, _ := View(c.state, c.frame); v.Values().EmptyTitle != "" {
			t.Error(name, v.Values().EmptyTitle)
		}
	}
}

func TestViewExplainsAFailedSearch(t *testing.T) {
	f := frame()
	f.Failed = &Query{Text: "[", Regexp: true}
	v, orders := View(shown(), f)
	if got := v.Values(); got.Retry.Label != "tr 重试原查询" || got.Retry.Tooltip != "tr 重新执行「[」" || got.Retry.Disabled || got.Error != "" || got.ErrorDetail != "" || orders[got.Retry.Key].Command != "page.query.retry" {
		t.Error(got.Retry, got.Error)
	}
	f.Typed, f.NoRetry, f.Values.Error = *f.Failed, true, "grep: brackets ([ ]) not balanced"
	v, _ = View(shown(), f)
	if got := v.Values(); got.Retry.Label != "tr 重试" || !got.Retry.Disabled || got.Error != "tr 正则表达式「[」的方括号不匹配" || got.ErrorDetail != "grep: brackets ([ ]) not balanced" {
		t.Error(got.Retry, got.Error, got.ErrorDetail)
	}
	f.Failed.Regexp = false
	if v, _ = View(shown(), f); v.Values().Error != "tr 查询「[」失败 · grep: brackets ([ ]) not balanced" {
		t.Error(v.Values().Error)
	}
	f.Failed = nil
	if v, _ = View(shown(), f); v.Values().Error != f.Values.Error || v.Values().Retry.Key != "" {
		t.Error("an error without a search", v.Values().Error)
	}
}

func TestViewShowsTheFileAroundAMatch(t *testing.T) {
	s := newPageHost().page.State
	v, _ := View(s, frame())
	rows, values := v.Context(), v.Values()
	if len(rows) != 4 || rows[0].Line != 1 || rows[3].Text != "four" || values.ContextTitle != "a.go:1" || values.ContextPath != "a.go" || values.ContextLine != 1 {
		t.Error(rows, values.ContextTitle, values.ContextLine)
	}
	if len(rows[0].Ranges) != 1 {
		t.Error("the match is not marked", rows[0])
	}
	if hint, _ := v.Document().Row(0); values.ContextHint != hint.Hint || hint.Hint == "" {
		t.Error("two files with one name need a hint", values.ContextHint)
	}
	// Another match is selected, and its file is not there yet.
	s = s.WithSelection(3, []int{3})
	v, _ = View(s, frame())
	if got := v.Values(); got.ContextReady || got.ContextTitle != "a.go:1" || got.ContextHint != "" || len(v.Context()) != 4 {
		t.Error(got.ContextReady, got.ContextTitle, got.ContextHint)
	}
	near, _ := s.WithSelection(2, nil).Unread("rev")
	s = s.WithScroll(s.file.name(), 3, 4).WithSelection(2, nil).Asking(near)
	v, _ = View(s, frame())
	if got := v.Values(); got.ContextHint != "" || got.ContextTitle != "a.go:1" || v.Reading().ContextX != 3 || v.Reading().ContextY != 4 {
		t.Error("the file that is still shown", got.ContextHint, got.ContextTitle, v.Reading())
	}
	v, _ = View(shown().ScrolledTo(Saved{SearchX: 5, SearchY: 6}), frame())
	if got := v.Reading(); got.ContextX != 5 || got.ContextY != 6 || v.Context() == nil {
		t.Error("where the file will be", got)
	}
	v, _ = View(shown(), frame())
	if got := v.Values(); got.ContextReady || got.ContextID != "" || got.ContextTitle != "a.go:1" || got.ContextLine != 0 || len(v.Context()) != 0 {
		t.Error("a match without its file", got.ContextTitle, v.Context())
	}
	long := s.WithSelection(3, nil)
	wanted, _ := long.Unread("rev")
	long = long.Asking(wanted).WithNearby(wanted, slices.Repeat([]string{"hit nine"}, 20))
	v, _ = View(long, frame())
	if rows := v.Context(); len(rows) != 7 || rows[0].Line != 6 || rows[6].Line != 12 {
		t.Error(rows)
	}
	changed := newPageHost().page.State
	changed.file.lines = []string{"other"}
	if v, _ = View(changed, frame()); len(v.Context()[0].Ranges) != 0 {
		t.Error("marks a line that says something else")
	}
}

func TestViewListsEarlierSearches(t *testing.T) {
	f := frame()
	star, recent := record("starred"), record("recent")
	star.ID, star.Starred, recent.ID = "s", true, "r"
	f.Records, f.Panel = []Record{recent, star}, Panel{}.Showing(true)
	v, orders := View(shown(), f)
	got := v.Records()
	if len(got) != 2 || got[0].Key != "s" || got[1].Key != "r" || !strings.HasSuffix(got[0].Title, " · starred") || !v.Values().RecordsOpen {
		t.Fatal(got)
	}
	for key, want := range map[string]Action{
		got[0].Replay.Key: {"search.replay", cmdexec.Args{Target: "s"}}, got[0].Delete.Key: {"search.record.manage", cmdexec.Args{Target: "s", Mode: "delete"}},
		got[0].Star.Key: {"search.record.manage", cmdexec.Args{Target: "s", Mode: "unstar"}}, got[1].Star.Key: {"search.record.manage", cmdexec.Args{Target: "r", Mode: "star"}},
		v.Values().ClearRecords.Key: {"search.record.manage", cmdexec.Args{Mode: "clear-recent"}},
	} {
		if !reflect.DeepEqual(orders[key], want) {
			t.Error(orders[key], want)
		}
	}
	for _, control := range []searchview.Control{got[0].Replay, got[0].Star, got[0].Delete, got[1].Star, got[1].Delete, v.Values().ClearRecords} {
		if control.Disabled || control.Label == "" || control.Selected != (control.Key == got[0].Star.Key) {
			t.Errorf("%+v", control)
		}
	}
	if values := v.Values(); !got[0].Star.Selected || got[1].Star.Selected || !values.CanClearRecords || values.ClearRecords.Disabled || !strings.HasSuffix(values.ClearRecords.Label, "(1)") {
		t.Error(got, values.ClearRecords)
	}
	scope := v.Values().ClearRecords.Scope
	f.Records, f.Panel = f.Records[1:], f.Panel.Filtered("STAR")
	v, _ = View(shown(), f)
	if values := v.Values(); len(v.Records()) != 1 || values.CanClearRecords || !values.ClearRecords.Disabled || values.ClearRecords.Scope == scope || values.RecordFilter.Value != "STAR" {
		t.Error(v.Records(), values.ClearRecords)
	}
	f.Panel = f.Panel.Filtered("nothing")
	if v, _ = View(shown(), f); len(v.Records()) != 0 {
		t.Error(v.Records())
	}
}

func TestMenuOfTheResults(t *testing.T) {
	menu, orders := RowMenu(shown().WithSelection(0, []int{0, 1}), frame())
	want := []struct {
		label  string
		action Action
	}{
		{"tr 所选结果在新标签页打开 (2)", Action{"results.open", cmdexec.Args{}}},
		{},
		{"tr 导出全部结果 · CSV…", Action{"results.export", cmdexec.Args{Mode: "all", Format: "csv"}}},
		{"tr 导出所选结果 · CSV… (2)", Action{"results.export", cmdexec.Args{Mode: "selected", Format: "csv"}}},
		{"tr 导出全部结果 · JSON…", Action{"results.export", cmdexec.Args{Mode: "all", Format: "json"}}},
		{"tr 导出所选结果 · JSON… (2)", Action{"results.export", cmdexec.Args{Mode: "selected", Format: "json"}}},
	}
	if len(menu) != len(want) || !menu[1].Separator {
		t.Fatal(menu)
	}
	for i, item := range menu {
		if item.Label != want[i].label || item.Disabled || !reflect.DeepEqual(orders[item.Key], want[i].action) {
			t.Error(i, item, orders[item.Key])
		}
	}
	if one, _ := RowMenu(shown(), frame()); one[0].Label != "tr 所选结果在新标签页打开" {
		t.Error("counts a single match", one[0].Label)
	}
	disabled := func(s State, change func(*Frame)) (out []bool) {
		f := frame()
		change(&f)
		menu, orders := RowMenu(s, f)
		for i, item := range menu {
			if i == 1 {
				continue
			}
			if _, ok := orders[item.Key]; ok == item.Disabled {
				t.Error("a disabled item has a command", item)
			}
			out = append(out, item.Disabled)
		}
		return out
	}
	nothing := func(*Frame) {}
	for name, c := range map[string]struct {
		got, want []bool
	}{
		"nothing selected": {disabled(shown().WithSelection(0, nil), nothing), []bool{true, false, true, false, true}},
		"nothing found":    {disabled(New(), nothing), []bool{true, true, true, true, true}},
		"reading":          {disabled(shown(), func(f *Frame) { f.Values.Loading = true }), []bool{true, true, true, true, true}},
		"exporting":        {disabled(shown(), func(f *Frame) { f.Saving = true }), []bool{false, true, true, true, true}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Error(name, c.got)
		}
	}
}

func TestWhatTheComponentReportsBecomesOneCommand(t *testing.T) {
	f := frame()
	f.Typed.Regexp = true
	v, orders := View(shown(), f)
	for _, c := range []struct {
		in   searchui.Action
		want Action
	}{
		{searchui.Action{Kind: "control", Source: "button", Key: v.Values().Next.Key}, Action{"search.navigate", cmdexec.Args{Direction: "next"}}},
		{searchui.Action{Kind: "control", Source: "menu", Key: v.Menu()[2].Key}, Action{"results.export", cmdexec.Args{Mode: "all", Format: "csv"}}},
		{searchui.Action{Kind: "edit", Source: "button", Name: "query", Value: "x"}, Action{"search.input", cmdexec.Args{Query: cmdexec.Text("x")}}},
		{searchui.Action{Kind: "edit", Source: "button", Name: "search-records", Value: "x"}, Action{"search.input", cmdexec.Args{Query: cmdexec.Text("x"), Target: "search-records"}}},
		{searchui.Action{Kind: "submit", Source: "shortcut", Value: "x"}, Action{"history.search", cmdexec.Args{Kind: "code", Query: cmdexec.Text("x"), Regexp: cmdexec.Bool(true)}}},
		{searchui.Action{Kind: "records", Source: "button", Enabled: true}, Action{"layout.panel", cmdexec.Args{Panel: "search-records", Visible: cmdexec.Bool(true)}}},
		{searchui.Action{Kind: "open", Source: "button", Name: "a.go", Value: "3"}, Action{"search.open", cmdexec.Args{Path: "a.go", Line: "3"}}},
	} {
		if got, err := Order(v, orders, c.in); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Error(c.in, got, err)
		}
	}
	for reason, in := range map[string]searchui.Action{
		"未知搜索事件来源":   {Kind: "submit", Source: "other"},
		"搜索控件缺少正式命令": {Kind: "control", Source: "button", Key: "other"},
		"未知搜索输入":     {Kind: "edit", Source: "button", Name: "other"},
		"未知搜索语义意图":   {Kind: "other", Source: "button"},
	} {
		if got, err := Order(v, orders, in); err == nil || !strings.Contains(err.Error(), reason) || got.Command != "" {
			t.Error(reason, got, err)
		}
	}
}

func TestSelectionInTheTable(t *testing.T) {
	p := newPageHost().page
	in := searchview.Selection{Projection: "list", Base: "selection", Source: "button", Mode: "ranges", Cursor: 2, Ranges: []searchview.Range{{First: 2, Last: 3, Operation: "add"}}}
	got, after, err := Selected(p, in)
	want := cmdexec.Args{Mode: "ranges", ProjectionToken: "list", SelectionToken: "selection", Cursor: "2", Reveal: cmdexec.Bool(false), Ranges: []cmdexec.SelectionRange{{First: "2", Last: "3", Operation: "add"}}}
	if err != nil || got.Command != "search.select" || !reflect.DeepEqual(got.Arguments, want) {
		t.Error(got, err)
	}
	if after != p.State.WithSelection(1, []int{0, 1, 2}).Summary("rev") {
		t.Error(after)
	}
	in = searchview.Selection{Projection: "list", Base: "selection", Source: "menu", Mode: "replace", Path: "a.go", Line: 3}
	if got, after, err = Selected(p, in); err != nil || got.Arguments.Path != "a.go" || got.Arguments.Line != "3" || got.Arguments.Cursor != "" || after.Line != 3 {
		t.Error(got, after, err)
	}
	for reason, change := range map[string]func(*searchview.Selection, *Page){
		"搜索选择来源已变化":   func(v *searchview.Selection, _ *Page) { v.Projection = "older" },
		"搜索选择来源已变化 ":  func(v *searchview.Selection, _ *Page) { v.Base = "older" },
		"搜索选择来源已变化  ": func(v *searchview.Selection, _ *Page) { v.Source = "shortcut" },
		"请等待读取完成":     func(_ *searchview.Selection, p *Page) { p.Reading = true },
		"此路径和行号不在":    func(v *searchview.Selection, _ *Page) { v.Line = 2 },
	} {
		v, page := in, p
		change(&v, &page)
		if _, _, err := Selected(page, v); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(reason)) {
			t.Error(reason, err)
		}
	}
}

func TestDraggedLayoutNamesWhatItWasDraggedFrom(t *testing.T) {
	current := tablecolumns.Columns{Order: []string{"line"}}
	got := Arranged(current, searchui.Report{Order: []string{"text"}, Widths: []searchview.ColumnWidth{{ID: "text", Width: 80}}})
	want := cmdexec.Args{ColumnOrder: []string{"text"}, ColumnWidths: []cmdexec.ColumnWidth{{ID: "text", Width: "80"}}, ProjectionToken: feature.NewColumnsState(current).Token}
	if got.Command != "search.columns" || !reflect.DeepEqual(got.Arguments, want) {
		t.Error(got)
	}
	if got = Divided(0.55); !reflect.DeepEqual(got, Action{"layout.resize", cmdexec.Args{Panel: "search-results", Value: "0.55"}}) {
		t.Error(got)
	}
}

func TestNavigationTellsWhereTheCursorIs(t *testing.T) {
	s := newPageHost().page.State.WithSelection(1, []int{1, 2})
	v := s.Navigation(s.Summary("rev"))
	want := Navigation{SelectionKey: s.Summary("rev").SelectionKey, SelectedCount: 2, Kind: "code", Count: 4, Index: 2, Path: "a.go", Line: 3, Revision: "rev", CanPrevious: true, CanNext: true, DisplayedContextPath: "a.go", DisplayedContextLine: 1}
	if *v != want {
		t.Errorf("%+v", v)
	}
	if v := shown().WithSelection(3, nil).Navigation(feature.SelectionSummary{}); v.CanNext || !v.CanPrevious || v.DisplayedContextPath != "" {
		t.Errorf("%+v", v)
	}
	if v := shown().Navigation(feature.SelectionSummary{}); v.CanPrevious || !v.CanNext {
		t.Errorf("%+v", v)
	}
	if v := New().Navigation(feature.SelectionSummary{}); v.CanNext || v.CanPrevious || v.Index != 0 || v.Kind != "code" {
		t.Errorf("%+v", v)
	}
	// Two selections of the same size are told apart by what they hold.
	a, b := shown().WithSelection(0, []int{0, 1}).Summary("rev"), shown().WithSelection(0, []int{0, 2}).Summary("rev")
	if a.SelectionKey == b.SelectionKey || a.SelectedCount != 2 || a.Count != 4 || a.Index != 1 {
		t.Error(a, b)
	}
	one := New().WithResults(Target{}, found(gitread.Match{Path: "ab", Line: 1})).Summary("rev")
	other := New().WithResults(Target{}, found(gitread.Match{Path: "ab", Line: 2})).Summary("rev")
	third := New().WithResults(Target{}, found(gitread.Match{Path: "cd", Line: 1})).Summary("rev")
	if one.SelectionKey == other.SelectionKey || one.SelectionKey == third.SelectionKey {
		t.Error("the line or the path does not count")
	}
}
