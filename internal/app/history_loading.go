package app

func historyBatch(n int) int {
	if n == 0 {
		return 0
	}
	if n < 1 {
		return 200
	}
	return min(1000, max(1, n))
}
func (a *App) historyBatchSize() int {
	n := historyBatch(a.prefs.HistoryBatch)
	if n == 0 {
		return 1000
	}
	return n
}

// -1 is unlimited; 0 disables automatic full loading. Positive values count
// the current filtered traversal, so users can bound ordinary initial reads.
func autoHistoryLimit(n int) int {
	if n < -1 {
		return 100000
	}
	return n
}
func autoLoadHistory(total, limit int) bool { return limit == -1 || (limit > 0 && total <= limit) }
