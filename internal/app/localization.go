package app

import (
	_ "embed"
	"encoding/json"
	"path"
	"strings"

	"xggit/internal/pagekind"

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
	return p.kind == pagekind.Tag && p.tag != nil && !p.tag.Annotated && p.tag.Name == p.tag.OID && p.tag.OID != ""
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
	if p.kind == pagekind.History && (p.title == "history" || p.title == "History" || p.title == "历史") {
		return a.tr("历史")
	}
	if p.kind == pagekind.Compare {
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
	if p.kind == pagekind.Search && p.title == "搜索" {
		return a.tr("代码搜索")
	}
	return localizedPageTitle(p.kind, p.title, a.prefs.Language)
}

// localizedPageTitle translates only a generated prefix for this page kind. The
// suffix can itself be a catalog key or contain another separator.
func localizedPageTitle(kind pagekind.Kind, title, locale string) string {
	prefix, suffix, ok := strings.Cut(title, " · ")
	if ok {
		if label := kind.Traits().Titles[prefix]; label != "" {
			return localize(locale, label) + " · " + suffix
		}
	}
	return title
}
