package app

// Cross-feature coordination. Publish line counts to the page and file list together.

import (
	"xggit/internal/gitread"
)

func setLoadedFileStats(p *page, stats *gitread.LineStats) {
	if stats == nil {
		return
	}
	file := p.File()
	file.Stats = stats
	p.installPageState(p.WithFile(file))
	p.installFilesState(p.files.WithCount(p.CurrentPath(), stats))
}
