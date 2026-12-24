package app

import "xggit/internal/gitread"

func withoutHistoryFilter(filters []gitread.HistoryFilter, target gitread.HistoryFilter) []gitread.HistoryFilter {
	var out []gitread.HistoryFilter
	for _, f := range filters {
		if f != target {
			out = append(out, f)
		}
	}
	return out
}
