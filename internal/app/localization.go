package app

// Cross-feature coordination. Use the same locale for the window, page headings and commit
// information.

import (
	_ "embed"
	"encoding/json"

	"time"

	"xggit/internal/gitread"
	"xggit/internal/historyrow"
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
	h := pagekind.Heading{Title: p.Title(), Path: p.CurrentPath()}
	traits := p.Kind().Traits()
	if traits.TagObject && p.tagContent.Raw() {
		h.RawTag, h.TagLabel, h.TagID = true, p.tagContent.Label(), a.short(p.tagContent.Info().OID)
	}
	if traits.Comparison {
		if pair, _, paired := p.comparison().Compared(); paired {
			h.Pair, h.Old, h.New = true, a.short(pair.Old), a.short(pair.New)
		}
	}
	return p.Kind().Heading(h, a.tr)
}

func (a *App) short(id string) string {
	return id[:min(len(id), preferences.HashLength(a.prefs.HashLength))]
}

func historyTextFormat(locale ...string) historyrow.Format {
	t := localeText(locale)
	return historyrow.Format{English: len(locale) > 0 && preferences.Language(locale[0]) == "en", Missing: t("未记录"), Author: t("作者："), Committer: t("\n提交者："), AuthorTime: t("作者时间："), CommitTime: t("\n提交时间："), OrderHint: t("\n历史保留父子顺序，不保证作者日期递减")}
}
func personTooltip(co gitread.Commit, locale ...string) string {
	return historyTextFormat(locale...).Person(co)
}
func dateTooltip(co gitread.Commit, now time.Time, locale ...string) string {
	return historyTextFormat(locale...).Date(co, now)
}
