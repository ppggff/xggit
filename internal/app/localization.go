package app

import (
	_ "embed"
	"encoding/json"
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
)

// Catalog keys are UI text only. Repository content and persisted navigation
// identifiers must never pass through translation or be rewritten on language change.
//
//go:embed locale_en.json
var englishCatalog []byte
var english = func() map[string]string {
	var catalog map[string]string
	if err := json.Unmarshal(englishCatalog, &catalog); err != nil {
		panic(err)
	}
	return catalog
}()

func language(tag string) string {
	if strings.HasPrefix(strings.ToLower(tag), "en") {
		return "en"
	}
	return "zh-Hans"
}
func localize(tag, key string) string {
	if language(tag) == "en" {
		if value, ok := english[key]; ok {
			return value
		}
	}
	return key
}
func tr(c *ui.Context, key string) string { return localize(c.Locale(), key) }
func (a *App) tr(key string) string       { return localize(a.prefs.Language, key) }

func localeText(tags []string) func(string) string {
	tag := "zh-Hans"
	if len(tags) > 0 {
		tag = tags[0]
	}
	return func(key string) string { return localize(tag, key) }
}

func (p *page) rawGitObject() bool {
	return p.kind == "tag" && p.tag != nil && !p.tag.Annotated && p.tag.Name == p.tag.OID && p.tag.OID != ""
}
func (p *page) objectLabel() string {
	switch p.tag.TargetType {
	case "blob":
		return "文件内容对象"
	case "tree":
		return "目录树对象"
	case "commit":
		return "提交对象"
	}
	return "Git 对象"
}
func (a *App) pageTitle(p *page) string {
	if p.rawGitObject() {
		return a.tr(p.objectLabel()) + " · " + a.short(p.tag.OID)
	}
	if p.kind == "history" && (p.title == "history" || p.title == "History" || p.title == "历史") {
		return a.tr("历史")
	}
	if p.kind == "compare" {
		if pair, _, paired := p.comparisonListPair(); paired && (p.title == "比较" || strings.HasPrefix(p.title, "比较 · ")) {
			return a.tr("比较") + " · " + a.short(pair.Old) + " → " + a.short(pair.New)
		}
		if p.title == "比较" {
			return a.tr("比较")
		}
		if p.currentPath != "" && p.title == path.Base(p.currentPath) {
			return a.tr("文件") + " · " + p.title
		}
	}
	if p.kind == "search" && p.title == "搜索" {
		return a.tr("代码搜索")
	}
	return localizedPageTitle(p.kind, p.title, a.prefs.Language)
}

// localizedPageTitle translates only a generated prefix for this page kind. The
// suffix can itself be a catalog key or contain another separator.
func localizedPageTitle(kind, title, locale string) string {
	prefix, suffix, ok := strings.Cut(title, " · ")
	if ok {
		if label := pageTitlePrefixes[kind][prefix]; label != "" {
			return localize(locale, label) + " · " + suffix
		}
	}
	return title
}

// Includes labels stored in older workspaces and recent visits.
var pageTitlePrefixes = map[string]map[string]string{
	"history":  {"评论位置": "评论位置", "相关分支": "相关分支", "Containing references": "相关分支"},
	"file":     {"file": "文件历史", "文件历史": "文件历史", "文件": "文件历史", "历史": "文件历史", "File history": "文件历史", "作者": "作者", "提交者": "提交者", "组合": searchKindLabel(gitread.ExpressionKind)},
	"blame":    {"blame": "Blame", "Blame": "Blame"},
	"tag":      {"Tag": "标签", "标签": "标签", "Tags": "标签"},
	"working":  {"未提交": "未提交", "Uncommitted": "未提交"},
	"compare":  {"文件": "文件", "比较": "比较", "Submodule": "子模块", "File": "文件", "Compare": "比较", "子模块": "子模块"},
	"search":   {"搜索": "代码搜索", "Search": "代码搜索", "代码搜索": "代码搜索", "Code search": "代码搜索", "结果选集": "结果选集"},
	"revision": {"筛选外": "筛选外", "作者": "作者", "提交者": "提交者", "提交": "提交", "提交信息": "提交信息", "代码变更": "代码变更", "组合": searchKindLabel(gitread.ExpressionKind), "结果选集": "结果选集"},
	"artifact": {"提交 Patch": "提交 Patch", "Commit Patch": "提交 Patch"},
}
