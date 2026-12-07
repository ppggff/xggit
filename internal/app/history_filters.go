package app

import (
	"strings"
	"xggit/internal/gitread"
)

func historyFilterLabel(f gitread.HistoryFilter, locale ...string) string {
	t := localeText(locale)
	var parts []string
	if f.Path != "" {
		parts = append(parts, t("路径：")+f.Path)
	}
	if f.Since != "" {
		parts = append(parts, t("起始：")+f.Since)
	}
	if f.Until != "" {
		parts = append(parts, t("结束：")+f.Until)
	}
	return strings.Join(parts, " · ")
}
func withoutHistoryFilter(filters []gitread.HistoryFilter, target gitread.HistoryFilter) []gitread.HistoryFilter {
	var out []gitread.HistoryFilter
	for _, f := range filters {
		if f != target {
			out = append(out, f)
		}
	}
	return out
}
