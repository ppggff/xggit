package app

// Cross-feature coordination. Obtain the batch size from application
// preferences.

import "xggit/internal/preferences"

func (a *App) historyBatchSize() int {
	n := preferences.HistoryBatch(a.prefs.HistoryBatch)
	if n == 0 {
		return 1000
	}
	return n
}
