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
	ScopedHistory     bool // a traversal rooted at a file or a chosen revision
	MultipleRevisions bool // the page can describe several commits without a row selection
	Artifact          bool // displays generated output, which can have no path
	Comparison        bool // fixed comparison with its own page title
	TagObject         bool // shows a tag or an object named by its ID

	List    List
	Reading bool // shows changed files and the content of one
	ByPath  bool // is found again by revision and path, not by a described target

	Name    string            // in the navigator
	Icon    string            // among recent activity
	titles  map[string]string // prefixes of generated titles, also those older versions saved
	Fixed   string            // stands for a history scope the page does not have
	Loading string            // while its main content is read

	// The divider of a page with two panes: a share or size within these bounds.
	SplitMin, SplitMax float32
}

// A title may start with what a combined search was recorded under.
const combined, combinedLabel = "组合", "组合条件"

var table = map[Kind]Traits{
	History: {List: Commits, Reading: true, Name: "历史", Icon: "branch",
		titles: map[string]string{"评论位置": "评论位置", "相关分支": "相关分支", "Containing references": "相关分支"}},
	File: {ScopedHistory: true, List: Commits, Reading: true, ByPath: true, Name: "文件历史", Icon: "branch",
		titles: map[string]string{"file": "文件历史", "文件历史": "文件历史", "文件": "文件历史", "历史": "文件历史", "File history": "文件历史", "作者": "作者", "提交者": "提交者", combined: combinedLabel}},
	Revision: {ScopedHistory: true, List: Commits, Reading: true, Name: "引用历史", Icon: "branch",
		titles: map[string]string{"筛选外": "筛选外", "作者": "作者", "提交者": "提交者", "提交": "提交", "提交信息": "提交信息", "代码变更": "代码变更", combined: combinedLabel, "结果选集": "结果选集"}},
	Working: {Reading: true, Name: "未提交", Icon: "working",
		titles: map[string]string{"未提交": "未提交", "Uncommitted": "未提交"}},
	Compare: {MultipleRevisions: true, Comparison: true, Reading: true, Name: "比较", Icon: "compare", Fixed: "固定比较",
		titles: map[string]string{"文件": "文件", "比较": "比较", "Submodule": "子模块", "File": "文件", "Compare": "比较", "子模块": "子模块"}},
	Stash: {MultipleRevisions: true, Reading: true, Icon: "stash"},
	Artifact: {Artifact: true, Icon: "compare", Fixed: "固定产物",
		titles: map[string]string{"提交 Patch": "提交 Patch", "Commit Patch": "提交 Patch"}},
	Search: {List: Matches, Name: "代码搜索", Icon: "search", Fixed: "代码搜索结果", Loading: "代码搜索", SplitMin: 10, SplitMax: 90,
		titles: map[string]string{"搜索": "代码搜索", "Search": "代码搜索", "代码搜索": "代码搜索", "Code search": "代码搜索", "结果选集": "结果选集"}},
	Blame: {List: Lines, ByPath: true, Name: "Blame", Icon: "blame", Fixed: "Blame", Loading: "读取 Blame",
		titles: map[string]string{"blame": "Blame", "Blame": "Blame"}},
	Tag: {TagObject: true, Icon: "tag", Fixed: "标签对象", Loading: "读取标签",
		titles: map[string]string{"Tag": "标签", "标签": "标签", "Tags": "标签"}},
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

// StandaloneDetail keeps its own comparison when a detail read is canceled.
func (t Traits) StandaloneDetail() bool { return t.Reading && t.List == NoList }

// ResultList has an independent selection in addition to the commit selection.
func (t Traits) ResultList() bool { return t.List == Matches || t.List == Lines }

// AcceptsFileFocus preserves the keyboard fallback for legacy pages.
func (t Traits) AcceptsFileFocus() bool { return !t.ResultList() && !t.TagObject && !t.Artifact }

// ReopensFile distinguishes the body from a path used to identify annotated lines.
func (t Traits) ReopensFile(hasPath bool) bool { return t.List != Lines && (hasPath || t.Artifact) }

// RecordHistoryVisit selects the event that completes a scoped history visit.
// A file records its own entry, while a fixed traversal records a query.
func (t Traits) RecordHistoryVisit(query, enteredFile bool) bool {
	if t.ByPath {
		return t.ScopedHistory && enteredFile
	}
	return t.ScopedHistory && query
}

// Title translates the prefix of a title that was made for this kind of page.
// What follows may itself be a message key or hold another separator.
func (k Kind) Title(title string, text func(string) string) string {
	if prefix, rest, ok := strings.Cut(title, " · "); ok {
		if label := k.Traits().titles[prefix]; label != "" {
			return text(label) + " · " + rest
		}
	}
	return title
}
