package pagekind

import "strings"

// List is the main list a kind of page shows.
type List string

const (
	NoList  List = ""
	Commits List = "commits"
	Matches List = "matches"
	Lines   List = "lines"
)

// Traits is what a kind of page consists of and how it is named. Labels are
// message keys, translated where they are shown.
type Traits struct {
	List    List
	Reading bool // shows changed files and the content of one
	ByPath  bool // is found again by revision and path, not by a described target

	Name    string            // in the navigator
	Icon    string            // among recent activity
	Titles  map[string]string // prefixes of generated titles, also those older versions saved
	Fixed   string            // stands for a history scope the page does not have
	Loading string            // while its main content is read

	// The divider of a page with two panes: a share or size within these bounds.
	SplitMin, SplitMax float32
}

// A title may start with what a combined search was recorded under.
const combined, combinedLabel = "组合", "组合条件"

var table = map[Kind]Traits{
	History: {List: Commits, Reading: true, Name: "历史", Icon: "branch",
		Titles: map[string]string{"评论位置": "评论位置", "相关分支": "相关分支", "Containing references": "相关分支"}},
	File: {List: Commits, Reading: true, ByPath: true, Name: "文件历史", Icon: "branch",
		Titles: map[string]string{"file": "文件历史", "文件历史": "文件历史", "文件": "文件历史", "历史": "文件历史", "File history": "文件历史", "作者": "作者", "提交者": "提交者", combined: combinedLabel}},
	Revision: {List: Commits, Reading: true, Name: "引用历史", Icon: "branch",
		Titles: map[string]string{"筛选外": "筛选外", "作者": "作者", "提交者": "提交者", "提交": "提交", "提交信息": "提交信息", "代码变更": "代码变更", combined: combinedLabel, "结果选集": "结果选集"}},
	Working: {Reading: true, Name: "未提交", Icon: "working",
		Titles: map[string]string{"未提交": "未提交", "Uncommitted": "未提交"}},
	Compare: {Reading: true, Name: "比较", Icon: "compare", Fixed: "固定比较",
		Titles: map[string]string{"文件": "文件", "比较": "比较", "Submodule": "子模块", "File": "文件", "Compare": "比较", "子模块": "子模块"}},
	Stash: {Reading: true, Icon: "stash"},
	Artifact: {Icon: "compare", Fixed: "固定产物",
		Titles: map[string]string{"提交 Patch": "提交 Patch", "Commit Patch": "提交 Patch"}},
	Search: {List: Matches, Name: "代码搜索", Icon: "search", Fixed: "代码搜索结果", Loading: "代码搜索", SplitMin: 10, SplitMax: 90,
		Titles: map[string]string{"搜索": "代码搜索", "Search": "代码搜索", "代码搜索": "代码搜索", "Code search": "代码搜索", "结果选集": "结果选集"}},
	Blame: {List: Lines, ByPath: true, Name: "Blame", Icon: "blame", Fixed: "Blame", Loading: "读取 Blame",
		Titles: map[string]string{"blame": "Blame", "Blame": "Blame"}},
	Tag: {Icon: "tag", Fixed: "标签对象", Loading: "读取标签",
		Titles: map[string]string{"Tag": "标签", "标签": "标签", "Tags": "标签"}},
	Todo: {Fixed: "Todo · 不按历史范围筛选", SplitMin: 80, SplitMax: 4000},
}

// Traits returns the row of a kind. A kind this version does not know, from a
// newer or damaged file, has the common names and nothing else.
func (k Kind) Traits() Traits {
	t := table[k]
	if t.Name == "" {
		t.Name = "页面"
	}
	if t.Icon == "" {
		t.Icon = "file"
	}
	if t.Fixed == "" {
		t.Fixed = "固定起点"
	}
	if t.Loading == "" {
		t.Loading = "读取历史"
	}
	return t
}

// HasPaneSplit reports whether the page has a divider of its own to remember.
func (t Traits) HasPaneSplit() bool { return t.SplitMax > 0 }

// Title translates the prefix of a title that was made for this kind of page.
// What follows may itself be a message key or hold another separator.
func (k Kind) Title(title string, text func(string) string) string {
	if prefix, rest, ok := strings.Cut(title, " · "); ok {
		if label := k.Traits().Titles[prefix]; label != "" {
			return text(label) + " · " + rest
		}
	}
	return title
}
