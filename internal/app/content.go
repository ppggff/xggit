package app

// Cross-feature coordination. Publish line counts to the page and file list together.

import (
	"xggit/internal/feature/files"
	"xggit/internal/gitread"
)

func setLoadedFileStats(p *page, stats *gitread.LineStats) {
	if file, ok := files.LoadedStats(p.File(), stats); ok {
		p.installPageState(p.WithFile(file))
		p.installFilesState(p.files.WithCount(p.CurrentPath(), file.Stats))
	}
}
