package keyboard

import (
	"errors"
	"fmt"
	"strings"

	"xggit/internal/pagekind"
)

// Place is what decides which regions can have the focus: the repository and
// the page in front, and what lies over them.
type Place struct {
	Covered     bool // a panel or the search for commands lies over the page
	Palette     bool // the form of a command does
	Repository  string
	Open        bool // there is a repository
	Unavailable bool // it cannot be reached
	Page        string
	Kind        pagekind.Kind
	Restoring   bool // what the page showed is still being read
	Commits     bool // it lists commits
	Unchosen    bool // it needs a commit to be chosen first
	Loading     bool // what it shows is still being read
	Subset      bool // it shows chosen results only, so there is nothing to search
	Context     bool // the lines around a result are there
	Readable    bool // the file is there and is a text
	Text        string
}

// Texts that the page of a file can show.
const (
	Diff   = "diff"
	Source = "code"
)

type target struct{ id, label, shortcut string }

var targets = []target{
	{"sidebar", "侧栏列表", "⌘1"}, {"history", "历史列表", "⌘2"}, {"files", "文件列表", "⌘3"}, {"content", "文本内容", "⌘4"}, {"history-search", "历史搜索", "⌘F"}, {"file-filter", "文件过滤", "⌘⇧F"}, {"sidebar-filter", "侧边栏过滤", ""},
	{"blame", "Blame 列表", "⌘2"}, {"search-results", "代码搜索结果", "⌘2"}, {"search-input", "代码搜索输入", "⌘F"}, {"search-context", "搜索上下文", "⌘4"},
}

// PageKey names a component of a page.
func PageKey(page, name string) string { return "page/" + page + "/" + name }

func (p Place) list() string { return "repo/" + p.Repository + "/list" }

// ListKey names the list in the sidebar of a repository.
func ListKey(repository string) string { return Place{Repository: repository}.list() }

func (p Place) holds(key string) bool {
	return p.Open && (strings.HasPrefix(key, "repo/"+p.Repository+"/") || p.Page != "" && strings.HasPrefix(key, "page/"+p.Page+"/"))
}

// Region is the target that the component belongs to, or "".
func Region(key string) string {
	if !strings.HasPrefix(key, "page/") && !strings.HasPrefix(key, "repo/") {
		return ""
	}
	switch key[strings.LastIndex(key, "/")+1:] {
	case "list":
		return "sidebar"
	case "sidebar":
		return "sidebar-filter"
	case "history-list":
		return "history"
	case "file-list":
		return "files"
	case Diff, Source:
		return "content"
	case "query":
		return "history-search"
	case "file-filter":
		return "file-filter"
	case "blame-list":
		return "blame"
	case "match-list":
		return "search-results"
	case "search-context":
		return "search-context"
	}
	return ""
}

// Target is the target that the component is now, or "".
func (p Place) Target(key string) string {
	for _, t := range targets {
		if found, err := p.Key(t.id); err == nil && found == key {
			return t.id
		}
	}
	return ""
}

// Key names the component that a target stands for, or gives the reason why it
// cannot have the focus.
func (p Place) Key(target string) (string, error) {
	switch {
	case p.Covered:
		return "", errors.New("请先关闭当前面板")
	case !p.Open:
		return "", errors.New("请先打开仓库")
	case p.Unavailable:
		return "", errors.New("仓库暂不可用，请重试")
	case p.Page == "":
		return "", errors.New("没有可操作的页面")
	case target == "sidebar":
		return p.list(), nil
	case target == "sidebar-filter":
		return PageKey(p.Page, "sidebar"), nil
	case p.Restoring:
		return "", errors.New("没有可操作的页面")
	}
	name, reason := p.component(target)
	if reason != "" {
		return "", errors.New(reason)
	}
	return PageKey(p.Page, name), nil
}

func (p Place) component(target string) (name, reason string) {
	switch target {
	case "blame":
		if p.Kind != pagekind.Blame {
			return "", "请先打开 Blame 页面"
		}
		return "blame-list", ""
	case "search-results", "search-input", "search-context":
		switch {
		case p.Kind != pagekind.Search:
			return "", "请先打开代码搜索结果"
		case target == "search-results":
			return "match-list", ""
		case target == "search-input" && p.Subset:
			return "", "结果选集没有搜索输入"
		case target == "search-input":
			return "query", ""
		case !p.Context:
			return "", "请先加载搜索上下文"
		}
		return "search-context", ""
	case "history", "history-search":
		switch {
		case !p.Commits:
			return "", "当前页面没有历史列表"
		case target == "history-search":
			return "query", ""
		}
		return "history-list", ""
	case "files", "file-filter":
		switch {
		case p.Unchosen:
			return "", "请先选择提交"
		case p.Kind == pagekind.Blame || p.Kind == pagekind.Search || p.Kind == pagekind.Tag || p.Kind == pagekind.Artifact || p.Loading:
			return "", "当前页面没有可操作的文件列表"
		case target == "file-filter":
			return "file-filter", ""
		}
		return "file-list", ""
	case "content":
		switch {
		case p.Unchosen:
			return "", "请先选择提交"
		case !p.Readable || p.Loading:
			return "", "请先打开文本内容"
		case p.Text == "":
			return "", "此视图没有可聚焦的文本内容"
		}
		return p.Text, ""
	}
	return "", fmt.Sprintf("未知焦点区域：%s", target)
}
