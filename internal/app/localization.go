package app

import (
	_ "embed"
	"encoding/json"
	"path"
	"strings"

	"xggit/internal/pagekind"
	"xggit/internal/preferences"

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

func localize(tag, key string) string {
	if preferences.Language(tag) == "en" {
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

func (a *App) pageTitle(p *page) string {
	if p.kind == pagekind.Tag && p.tagContent.Raw() {
		return a.tr(p.tagContent.Label()) + " · " + a.short(p.tagContent.Info().OID)
	}
	if p.kind == pagekind.History && (p.title == "history" || p.title == "History" || p.title == "历史") {
		return a.tr("历史")
	}
	if p.kind == pagekind.Compare {
		if pair, _, paired := p.comparison().Compared(); paired && (p.title == "比较" || strings.HasPrefix(p.title, "比较 · ")) {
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
	return p.kind.Title(p.title, a.tr)
}
