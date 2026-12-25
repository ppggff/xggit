package app

import "xggit/internal/preferences"

func (a *App) historyBatchSize() int {
	n := preferences.HistoryBatch(a.prefs.HistoryBatch)
	if n == 0 {
		return 1000
	}
	return n
}

func autoLoadHistory(total, limit int) bool { return limit == -1 || (limit > 0 && total <= limit) }
