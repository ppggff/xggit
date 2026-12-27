package pagekind

import (
	"encoding/json"
	"slices"
	"testing"
)

var all = []Kind{History, File, Revision, Working, Compare, Stash, Artifact, Search, Blame, Tag, Todo}

// The values are in saved workspaces and in command receipts.
func TestStoredValues(t *testing.T) {
	raw, err := json.Marshal(append(slices.Clone(all), Commit))
	if err != nil || string(raw) != `["history","file","revision","working","compare","stash","artifact","search","blame","tag","todo","commit"]` {
		t.Fatal(string(raw), err)
	}
	raw, err = json.Marshal(map[Kind]int{Tag: 1})
	if err != nil || string(raw) != `{"tag":1}` {
		t.Fatal(string(raw), err)
	}
}

func TestTraits(t *testing.T) {
	type row struct {
		list               List
		reading, byPath    bool
		name, icon         string
		fixed, loading     string
		splitMin, splitMax float32
	}
	for kind, want := range map[Kind]row{
		History:  {Commits, true, false, "历史", "branch", "固定起点", "读取历史", 0, 0},
		File:     {Commits, true, true, "文件历史", "branch", "固定起点", "读取历史", 0, 0},
		Revision: {Commits, true, false, "引用历史", "branch", "固定起点", "读取历史", 0, 0},
		Working:  {NoList, true, false, "未提交", "working", "固定起点", "读取历史", 0, 0},
		Compare:  {NoList, true, false, "比较", "compare", "固定比较", "读取历史", 0, 0},
		Stash:    {NoList, true, false, "页面", "stash", "固定起点", "读取历史", 0, 0},
		Artifact: {NoList, false, false, "页面", "compare", "固定产物", "读取历史", 0, 0},
		Search:   {Matches, false, false, "代码搜索", "search", "代码搜索结果", "代码搜索", 10, 90},
		Blame:    {Lines, false, true, "Blame", "blame", "Blame", "读取 Blame", 0, 0},
		Tag:      {NoList, false, false, "页面", "tag", "标签对象", "读取标签", 0, 0},
		Todo:     {NoList, false, false, "页面", "file", "Todo · 不按历史范围筛选", "读取历史", 80, 4000},
		Commit:   {NoList, false, false, "页面", "file", "固定起点", "读取历史", 0, 0},
		"":       {NoList, false, false, "页面", "file", "固定起点", "读取历史", 0, 0},
		"later":  {NoList, false, false, "页面", "file", "固定起点", "读取历史", 0, 0},
	} {
		v := kind.Traits()
		if got := (row{v.List, v.Reading, v.ByPath, v.Name, v.Icon, v.Fixed, v.Loading, v.SplitMin, v.SplitMax}); got != want {
			t.Errorf("%q\n got %v\nwant %v", kind, got, want)
		}
		// These combinations used to be repeated in navigation, cancellation,
		// export, keyboard focus and the workspace checkpoint.
		if v.ScopedHistory != (kind == File || kind == Revision) ||
			v.MultipleRevisions != (kind == Compare || kind == Stash) ||
			v.StandaloneDetail() != (kind == Working || kind == Compare || kind == Stash) ||
			v.ResultList() != (kind == Search || kind == Blame) ||
			v.AcceptsFileFocus() != (kind != Search && kind != Blame && kind != Tag && kind != Artifact) {
			t.Errorf("page traits disagree for %q", kind)
		}
		for _, first := range []bool{false, true} {
			if v.ReopensFile(first) != (kind != Blame && (first || kind == Artifact)) {
				t.Errorf("reopen %q with path %v", kind, first)
			}
			for _, second := range []bool{false, true} {
				if v.RecordHistoryVisit(first, second) != (kind == File && second || kind == Revision && first) {
					t.Errorf("visit %q, query %v file %v", kind, first, second)
				}
			}
		}
		if v.HasPaneSplit() != (want.splitMax > 0) {
			t.Errorf("%q pane split %v", kind, v.HasPaneSplit())
		}
	}
	for kind := range table {
		if !slices.Contains(all, kind) {
			t.Errorf("%q is not covered", kind)
		}
	}
}

// Pages without a prefix table show their title as it is.
func TestTitlePrefixes(t *testing.T) {
	for _, tc := range []struct {
		kind         Kind
		prefix, want string
	}{
		{File, "File history", "文件历史"}, {File, "组合", "组合条件"}, {Revision, "组合", "组合条件"}, {History, "Containing references", "相关分支"},
		{Compare, "Submodule", "子模块"}, {Search, "搜索", "代码搜索"}, {Tag, "Tags", "标签"}, {Blame, "blame", "Blame"}, {Working, "Uncommitted", "未提交"}, {Artifact, "Commit Patch", "提交 Patch"},
		{History, "组合", ""}, {Tag, "组合", ""}, {Stash, "文件", ""}, {Todo, "Todo", ""}, {"later", "文件", ""},
	} {
		if got := tc.kind.Traits().titles[tc.prefix]; got != tc.want {
			t.Errorf("%q %q: %q, want %q", tc.kind, tc.prefix, got, tc.want)
		}
	}
}
