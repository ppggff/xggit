package keyboard

import (
	"testing"

	"xggit/internal/pagekind"
)

func history() Place {
	return Place{Open: true, Repository: "repo", Page: "p", Kind: pagekind.History, Commits: true, Readable: true, Text: Diff}
}

func with(change func(*Place)) Place {
	p := history()
	change(&p)
	return p
}

func search(change func(*Place)) Place {
	p := Place{Open: true, Repository: "repo", Page: "p", Kind: pagekind.Search, Context: true}
	change(&p)
	return p
}

func none(*Place) {}

func TestKeyOrReason(t *testing.T) {
	for name, tc := range map[string]struct {
		place       Place
		target      string
		key, reason string
	}{
		"sidebar":        {history(), "sidebar", "repo/repo/list", ""},
		"sidebar filter": {history(), "sidebar-filter", "page/p/sidebar", ""},
		"history":        {history(), "history", "page/p/history-list", ""},
		"query":          {history(), "history-search", "page/p/query", ""},
		"files":          {history(), "files", "page/p/file-list", ""},
		"file filter":    {history(), "file-filter", "page/p/file-filter", ""},
		"diff":           {history(), "content", "page/p/diff", ""},
		"source":         {with(func(p *Place) { p.Text = Source }), "content", "page/p/code", ""},
		"comparison":     {with(func(p *Place) { p.Kind = pagekind.Compare }), "history", "page/p/history-list", ""},
		"blame":          {with(func(p *Place) { p.Kind = pagekind.Blame }), "blame", "page/p/blame-list", ""},
		"results":        {search(none), "search-results", "page/p/match-list", ""},
		"search input":   {search(none), "search-input", "page/p/query", ""},
		"context":        {search(none), "search-context", "page/p/search-context", ""},

		"covered":              {Place{Covered: true}, "sidebar", "", "请先关闭当前面板"},
		"no repository":        {Place{}, "sidebar", "", "请先打开仓库"},
		"unavailable":          {with(func(p *Place) { p.Unavailable = true }), "sidebar", "", "仓库暂不可用，请重试"},
		"no page":              {with(func(p *Place) { p.Page = "" }), "sidebar", "", "没有可操作的页面"},
		"restoring sidebar":    {with(func(p *Place) { p.Restoring = true }), "sidebar", "repo/repo/list", ""},
		"restoring filter":     {with(func(p *Place) { p.Restoring = true }), "sidebar-filter", "page/p/sidebar", ""},
		"restoring list":       {with(func(p *Place) { p.Restoring = true }), "history", "", "没有可操作的页面"},
		"no blame":             {history(), "blame", "", "请先打开 Blame 页面"},
		"no results":           {history(), "search-results", "", "请先打开代码搜索结果"},
		"chosen results":       {search(func(p *Place) { p.Subset = true }), "search-input", "", "结果选集没有搜索输入"},
		"chosen results' list": {search(func(p *Place) { p.Subset = true }), "search-results", "page/p/match-list", ""},
		"no context":           {search(func(p *Place) { p.Context = false }), "search-context", "", "请先加载搜索上下文"},
		"no commits":           {with(func(p *Place) { p.Commits = false }), "history", "", "当前页面没有历史列表"},
		"no commits' query":    {with(func(p *Place) { p.Commits = false }), "history-search", "", "当前页面没有历史列表"},
		"unchosen files":       {with(func(p *Place) { p.Unchosen = true }), "files", "", "请先选择提交"},
		"unchosen text":        {with(func(p *Place) { p.Unchosen = true }), "content", "", "请先选择提交"},
		"loading files":        {with(func(p *Place) { p.Loading = true }), "files", "", "当前页面没有可操作的文件列表"},
		"loading text":         {with(func(p *Place) { p.Loading = true }), "content", "", "请先打开文本内容"},
		"files of a blame":     {with(func(p *Place) { p.Kind = pagekind.Blame }), "files", "", "当前页面没有可操作的文件列表"},
		"files of a search":    {search(none), "file-filter", "", "当前页面没有可操作的文件列表"},
		"files of a tag":       {with(func(p *Place) { p.Kind = pagekind.Tag }), "files", "", "当前页面没有可操作的文件列表"},
		"files of an artifact": {with(func(p *Place) { p.Kind = pagekind.Artifact }), "files", "", "当前页面没有可操作的文件列表"},
		"unreadable":           {with(func(p *Place) { p.Readable = false }), "content", "", "请先打开文本内容"},
		"no text":              {with(func(p *Place) { p.Text = "" }), "content", "", "此视图没有可聚焦的文本内容"},
		"unknown":              {history(), "elsewhere", "", "未知焦点区域：elsewhere"},
	} {
		key, err := tc.place.Key(tc.target)
		reason := ""
		if err != nil {
			reason = err.Error()
		}
		if key != tc.key || reason != tc.reason {
			t.Errorf("%s: %q %q", name, key, reason)
		}
	}
}

// What a key names has to be found again from the key, by those who only know
// the component.
func TestRegionAndTargetOfAKey(t *testing.T) {
	for _, place := range []Place{history(), search(none), with(func(p *Place) { p.Kind = pagekind.Blame }), with(func(p *Place) { p.Text = Source })} {
		for _, target := range targets {
			key, err := place.Key(target.id)
			if err != nil {
				continue
			}
			region := target.id
			if region == "search-input" {
				region = "history-search" // the name of the component is the same
			}
			if place.Target(key) != target.id || Region(key) != region {
				t.Errorf("%s %s: %q %q", place.Kind, key, place.Target(key), Region(key))
			}
		}
	}
	for _, key := range []string{"", "catalog/one/query", "diagnostic/detail/log", "page/p/other", "query"} {
		if Region(key) != "" || history().Target(key) != "" {
			t.Errorf("%q is a region", key)
		}
	}
	if history().Target("page/q/query") != "" || ListKey("repo") != "repo/repo/list" || PageKey("p", "x") != "page/p/x" {
		t.Error("the key of another page belongs to this one")
	}
}

func TestSummary(t *testing.T) {
	text := func(s string) string { return "<" + s + ">" }
	s := State{}.asked(Request{Target: "files", Key: "page/p/file-list", Identity: "i"})
	v := s.Summary(with(func(p *Place) { p.Unchosen = true }), Focus{Key: "input", Context: "page/p/query", Restoring: "back"}, text)
	if v.RequestSerial != 1 || v.RequestedTarget != "files" || v.PendingKey != "page/p/file-list" || v.RestoringKey != "back" || v.Error != "" || v.Key != "input" || v.Region != "history-search" || len(v.Targets) != 11 {
		t.Fatalf("%+v", v)
	}
	if v.Targets[2] != (TargetSummary{ID: "files", Label: "<文件列表>", Shortcut: "⌘3", Disabled: "<请先选择提交>"}) || v.Targets[0].Disabled != "" {
		t.Fatalf("%+v", v.Targets)
	}
	if v := (State{failure: "x"}).Summary(search(none), Focus{Context: "page/p/query"}, text); v.Region != "search-input" || v.Error != "x" {
		t.Fatalf("%+v", v)
	}
}
