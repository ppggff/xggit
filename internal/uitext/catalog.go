package uitext

import (
	"xggit/internal/historyrow"
	"xggit/internal/preferences"
)

// Catalog translates UI labels only. The application supplies the embedded
// English catalog; the untranslated labels are the default Chinese text.
type Catalog map[string]string

func (c Catalog) Lookup(tag, key string) string {
	if preferences.Language(tag) == "en" {
		if value, ok := c[key]; ok {
			return value
		}
	}
	return key
}
func (c Catalog) Text(tags []string) func(string) string {
	tag := "zh-Hans"
	if len(tags) > 0 {
		tag = tags[0]
	}
	return func(key string) string { return c.Lookup(tag, key) }
}

func (c Catalog) History(locale ...string) historyrow.Format {
	t := c.Text(locale)
	return historyrow.Format{English: len(locale) > 0 && preferences.Language(locale[0]) == "en", Missing: t("未记录"), Author: t("作者："), Committer: t("\n提交者："), AuthorTime: t("作者时间："), CommitTime: t("\n提交时间："), OrderHint: t("\n历史保留父子顺序，不保证作者日期递减")}
}
