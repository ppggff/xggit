package history

import (
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/searchterm"
	"xggit/internal/workspacesnapshot"
)

func TestAvailabilityDistinguishesEditingLoadingAndStepping(t *testing.T) {
	ready := Conditions{History: true, Table: true, Dynamic: true, Editable: true, Visible: true, Searched: true, More: true}
	for _, id := range []string{"history.scope", "history.search", "history.filter.add", "history.filters.clear", "history.load", "history.fold", "history.background", "history.find", "search.navigate", "search.open"} {
		if r := ready.Disabled(id, "next"); r != "" {
			t.Fatal(id, r)
		}
		if (Conditions{}).Disabled(id, "") == "" {
			t.Fatal("accepted without page", id)
		}
	}
	for _, v := range []struct {
		id   string
		c    Conditions
		want string
	}{
		{"history.scope", Conditions{Dynamic: true, Restoring: true}, "请等待本页历史恢复完成"},
		{"history.search", Conditions{History: true}, ReadingReason},
		{"history.search", Conditions{Search: true}, ""},
		{"history.filter.add", Conditions{Search: true}, "当前页面不支持历史筛选"},
		{"history.filters.clear", Conditions{History: true, Reading: true, Editable: true}, ""},
		{"history.load", Conditions{History: true, Restoring: true}, "当前页面不支持加载历史"},
		{"history.load", Conditions{History: true, Busy: true}, "请等待历史读取完成"},
		{"history.fold", Conditions{History: true, Restoring: true}, "当前页面不支持折叠历史图"},
		{"history.background", Conditions{Table: true, Reading: true, Editable: true}, ReadingReason},
		{"history.background", Conditions{Table: true}, ""},
		{"history.find", Conditions{Table: true}, ReadingReason},
		{"history.find", Conditions{Table: true, Reading: true, Editable: true}, ""},
		{"file.history.configure", Conditions{}, "请先打开文件历史"},
		{"file.history.configure", Conditions{File: true}, ""},
		{"search.open", Conditions{Busy: true}, "请等待读取完成"},
		{"search.navigate", Conditions{Restoring: true}, "请等待读取完成"},
		{"search.navigate", Conditions{History: true, Visible: true}, "请先执行历史搜索"},
		{"search.navigate", Conditions{Visible: true, Searched: true}, "当前页面没有搜索结果"},
		{"search.navigate", Conditions{History: true, Searched: true}, "当前页面没有搜索结果"},
		{"search.open", Conditions{History: true, Visible: true}, ""},
	} {
		if got := v.c.Disabled(v.id, ""); got != v.want {
			t.Fatal(v, got)
		}
	}
}
func TestSearchExpressionReplacementGroupingAndConversion(t *testing.T) {
	expr := "(/message first OR /message second) AND /author someone"
	q := gitread.Query{Text: "prior", Kind: "提交", Path: "old", Since: "yesterday"}
	s := State{}.WithQuery(q).WithDraft(historyread.NewDraft().WithText(expr))
	c := Conditions{History: true, Editable: true}
	parse := func(p State, a Plan) gitread.Query {
		t.Helper()
		v, err := p.PrepareInputs("history.search", a, c, p.Query())
		if err != nil {
			t.Fatal(a, err)
		}
		return v.Request()
	}
	appended := parse(s, Plan{})
	if !s.DraftIsExpression() || len(appended.Terms()) != 4 || appended.Terms()[0].Text != "prior" || appended.Terms()[1].Text != "first" || appended.Path != "old" {
		t.Fatal(appended)
	}
	applied := parse(s, Plan{Mode: "set", Query: &expr})
	if len(applied.Terms()) != 3 || applied.Path != "" || applied.Since != "" || applied.Kind != gitread.ExpressionKind {
		t.Fatal(applied)
	}
	if v := parse(s, Plan{Mode: "expression"}); v.Path != "old" || v.Since != "yesterday" || len(v.Terms()) != 3 {
		t.Fatal(v)
	}
	for _, a := range []Plan{{Mode: "convert"}, {Mode: "set"}, {Mode: "replace", Target: "9"}, {Mode: "remove", Scope: "effective", Target: "9"}} {
		if _, err := s.PrepareInputs("history.search", a, c, q); err == nil {
			t.Fatal(a)
		}
	}
	s = s.WithQuery(applied).WithDraft(historyread.NewDraft().Show(applied))
	text := "plain"
	on := true
	if simple := parse(s, Plan{Query: &text, Regexp: &on}); simple.Text != text || simple.Kind != "提交" || !simple.Regexp {
		t.Fatal(simple)
	}
	find := workspacesnapshot.AppListFind{Enabled: true, Kind: "message", Query: "final"}
	if v := parse(s.WithFind(find), Plan{Mode: "convert"}); len(v.Terms()) != 4 || v.Terms()[3].Text != "final" {
		t.Fatal(v)
	}
	term := "/author New"
	replaced := parse(s, Plan{Scope: "effective", Mode: "replace", Target: "1", Query: &term})
	if ts := replaced.Terms(); len(ts) != 3 || !ts[1].Or || ts[1].Kind != "作者" || ts[1].Text != "New" || s.Terms()[1].Text != "second" {
		t.Fatal(ts)
	}
	if v := parse(s, Plan{Scope: "effective", Mode: "append", Query: &term, Join: "or"}); len(v.Terms()) != 4 || !v.Terms()[3].Or {
		t.Fatal(v.Terms())
	}
	for _, invalid := range []string{"NOT /author Old", "/author Old AND /message New", "(/message a OR /message b)", "("} {
		if _, err := EditEffectiveTerms(applied.Terms(), Plan{Mode: "replace", Target: "0", Query: &invalid}); err == nil {
			t.Fatal(invalid)
		}
	}
	for _, a := range []Plan{{Mode: "replace", Target: "0"}, {Mode: "append"}, {Mode: "remove", Target: "4"}} {
		if _, err := EditEffectiveTerms(applied.Terms(), a); err == nil {
			t.Fatal(a)
		}
	}
	selectTerm := func(state State, target string) Terms {
		t.Helper()
		v, err := state.SelectTerms(target)
		if err != nil {
			t.Fatal(target, err)
		}
		return v
	}
	first := selectTerm(s, "mark:filter:2")
	if first.Anchor != 2 || first.End != 2 || selectTerm(s.WithTermSelection(first), "mark:filter:2") != (Terms{}) {
		t.Fatal(first)
	}
	more := selectTerm(s.WithTermSelection(first), "mark:filter:0")
	if more.RangeTarget() != "0:2" || more.Token() == first.Token() || more.Pair != "" || more.Scope != "filter" {
		t.Fatal(more)
	}
	target := searchterm.Groups(applied.Terms())[0].Target()
	group := selectTerm(s, "pair:filter:"+target)
	if group.Pair != target || group.Anchor != 0 || group.End != 1 || selectTerm(s.WithTermSelection(group), "pair:filter:"+target) != (Terms{}) {
		t.Fatal(group)
	}
	if s.WithTermSelection(group).SelectionForTerms("filter", replaced.Terms()).Anchor != -1 {
		t.Fatal("stale group retained")
	}
	find.Pinned = applied.Text
	if v := selectTerm(s.WithFind(find), "mark:locate:1"); v.Scope != "locate" || v.End != 1 {
		t.Fatal(v)
	}
	for _, bad := range []string{"mark", "mark:invalid:2", "mark:filter:4", "pair:filter:old", "stale:filter:1"} {
		if _, err := s.SelectTerms(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestContinuationAndSelectionKeepCurrentIdentity(t *testing.T) {
	before := gitread.Query{Text: "removed", Kind: "提交"}
	d := historyread.NewDraft().Show(before)
	s := linear().WithQuery(before).WithDraft(d)
	if s.Installed(gitread.Query{}, Filter{}, d).Draft().Text() != "" || s.WithDraft(d.WithText("later")).Installed(gitread.Query{}, Filter{}, d).Draft().Text() != "later" {
		t.Fatal("read completion did not follow the correct draft")
	}
	if s.Scan(nil, []gitread.HistoryTerm{{}, {}}, nil).Progress() == nil {
		t.Fatal("compound progress")
	}
	opts := Options{Loaded: &historyread.LoadedFilter{}, Search: true}
	repo := &gitread.Repo{}
	read := s.PrepareRead(repo, historyread.WindowRequest{Query: before}, opts)
	if read.loaded != opts.Loaded || read.first || read.remember {
		t.Fatal(read)
	}
	for _, o := range []Options{{Dirty: true}, {External: true}, {Saved: true}, {More: true}, {Advance: true}} {
		o.Search, o.Loaded = true, opts.Loaded
		if s.PrepareRead(repo, historyread.WindowRequest{Query: before}, o).loaded != nil {
			t.Fatal(o)
		}
	}
	full := mergeWindow().Rebuilt(map[string]bool{tip: true}).Remapped(side)
	p := projection(full)
	if got := p.SelectedCommits(); len(got) != 1 || got[0].OID != side || p.Target().ObjectIDs[0] != side {
		t.Fatal(got)
	}
	v, err := p.Choose(SelectRequest{Mode: "ranges", ProjectionToken: p.Token, SelectionToken: full.SelectionToken(p.Instance)}, nil)
	if err != nil || v.Row() != -1 || full.WithChoice(v).HiddenCursor() != side || v.Commits()[0].OID != side {
		t.Fatal(v, err)
	}
	a := SelectRequest{Mode: "ranges", ProjectionToken: p.Token, SelectionToken: full.SelectionToken(p.Instance), Ranges: []cmdexec.SelectionRange{{First: base, Last: mid, Operation: "replace"}}}
	v, err = p.Choose(a, nil)
	if err != nil || !full.WithChoice(v).Selected().Is([]string{mid, base}) {
		t.Fatal(v, err)
	}
	p.Index = nil
	if _, err := p.Choose(SelectRequest{Mode: "replace", Commits: []string{mid}}, nil); err == nil {
		t.Fatal("unavailable row index")
	}
	if !slices.Equal(p.SelectedIDs(), []string{side}) {
		t.Fatal("hidden selection lost")
	}
}
func TestSuggestionsAndFieldVisibilityRespectMode(t *testing.T) {
	s := mergeWindow().WithCanFold(map[string]bool{tip: true, base: false})
	reset := false
	var ids []string
	s.SuggestFolds(tip, func() { reset = true }, func(v ...string) { ids = append(ids, v...) })
	if !reset || !slices.Equal(ids, []string{tip}) {
		t.Fatal(reset, ids)
	}
	ids = nil
	s.WithCanFold(map[string]bool{tip: true, mid: true, base: false, "gone": true}).SuggestFolds("", func() { t.Fatal("blank reset") }, func(v ...string) { ids = append(ids, v...) })
	if !slices.Equal(ids, []string{tip, mid}) {
		t.Fatal(ids)
	}
	if !FoldField("collapse", "target") || !FoldField("expand", "target") || FoldField("expand-all", "target") || ScopeField("all", "target") || ScopeField("only", "enabled") || !ScopeField("hide", "enabled") {
		t.Fatal("inactive target exposed")
	}
	for _, v := range []struct {
		mode, key string
		want      bool
	}{
		{"clear", "mode", true}, {"all", "page", true}, {"range", "cursor", true}, {"toggle", "repository", true}, {"all", "projectionToken", true}, {"replace", "projectionToken", false}, {"clear", "projectionToken", false},
		{"replace", "selectionToken", false}, {"toggle", "selectionToken", true}, {"range", "selectionToken", true}, {"ranges", "selectionToken", true}, {"replace", "commits", true}, {"toggle", "target", true}, {"range", "first", true}, {"range", "operation", true}, {"ranges", "ranges", true}, {"all", "other", false},
	} {
		if SelectionField(v.mode, v.key) != v.want {
			t.Fatal(v)
		}
	}
	if !AutoLoad(999, -1) || AutoLoad(0, 0) || !AutoLoad(5, 5) || AutoLoad(6, 5) {
		t.Fatal("auto load boundary")
	}
	filters := []gitread.HistoryFilter{{Path: "a"}, {Path: "b"}, {Path: "a"}}
	if v := WithoutFilter(filters, filters[0]); len(v) != 1 || v[0].Path != "b" || filters[0].Path != "a" {
		t.Fatal(v)
	}
}
