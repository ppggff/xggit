package history

import "xggit/internal/gitread"

func WithoutFilter(filters []gitread.HistoryFilter, target gitread.HistoryFilter) []gitread.HistoryFilter {
	var out []gitread.HistoryFilter
	for _, f := range filters {
		if f != target {
			out = append(out, f)
		}
	}
	return out
}

func AutoLoad(total, limit int) bool { return limit == -1 || limit > 0 && total <= limit }
