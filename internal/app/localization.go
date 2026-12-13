package app

import (
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/egoist/mygo/ui"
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
	// Generated prefixes have a known kind; suffixes (paths, refs, queries) are data.
	if p.kind == "history" || p.title == "比较" && p.kind == "compare" {
		return a.tr(p.title)
	}
	aliases := map[string]map[string]string{
		"file":    {"file · ": "文件历史", "文件历史 · ": "文件历史"},
		"blame":   {"blame · ": "Blame"},
		"tag":     {"Tag · ": "标签"},
		"compare": {"Submodule · ": "子模块"},
	}
	for prefix, key := range aliases[p.kind] {
		if rest, ok := strings.CutPrefix(p.title, prefix); ok {
			return a.tr(key) + " · " + rest
		}
	}
	prefixes := map[string][]string{"revision": {"筛选外 · ", "作者 · ", "提交者 · ", "提交 · ", "提交信息 · ", "代码变更 · ", "结果选集 · "}, "working": {"未提交 · "}, "file": {"文件 · ", "历史 · ", "作者 · ", "提交者 · "}, "search": {"搜索 · ", "结果选集 · "}, "compare": {"文件 · ", "比较 · "}, "artifact": {"提交 Patch · "}}
	for _, prefix := range prefixes[p.kind] {
		if rest, ok := strings.CutPrefix(p.title, prefix); ok {
			return a.tr(strings.TrimSuffix(prefix, " · ")) + " · " + rest
		}
	}
	return p.title
}
