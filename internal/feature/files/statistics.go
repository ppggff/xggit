package files

import (
	"xggit/internal/gitread"
)

// LoadedStats binds counts read with the body to the selected file.
// A missing count must not erase a previously installed statistic.
func LoadedStats(file gitread.File, stats *gitread.LineStats) (gitread.File, bool) {
	if stats == nil {
		return file, false
	}
	file.Stats = copyStats(stats)
	return file, true
}
