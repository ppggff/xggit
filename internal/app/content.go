package app

import (
	"strings"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func fileSource(r *gitread.Repo, c gitread.Comparison, f gitread.File, scope string, side int) (string, string) {
	return detailread.FileSource(r, c, f, scope, side)
}

// A deleted file still has history at the deleting commit. Blame reads
// an existing blob and can fall back to the old side of the same change.
func historyFileSource(r *gitread.Repo, c gitread.Comparison, f gitread.File, scope string, side int) (string, string) {
	if side == 0 && scope == "" && historyread.FixedRevision(c.New) && strings.HasPrefix(f.Status, "D") {
		return c.New, f.Path
	}
	return fileSource(r, c, f, scope, side)
}

func fileNavigationSide(p *page) int {
	if p.preview == 0 && p.hasDiff() && p.Scope != "conflicts" {
		return 0
	}
	return p.Side
}

func fileNavigationTarget(r *gitread.Repo, revision, path string) bool {
	return historyread.FixedRevision(revision) && revision != r.EmptyTree && path != ""
}

func setLoadedFileStats(p *page, stats *gitread.LineStats) {
	if stats == nil {
		return
	}
	file := p.file
	file.Stats = stats
	p.pageState = p.withFile(file)
	if f, ok := p.fileMap[p.currentPath]; ok {
		if f.Stats == nil || *f.Stats != *stats {
			p.fileStatsProjection++
		}
		f.Stats = stats
		p.fileMap[p.currentPath] = f
	}
	for i := range p.files {
		if p.files[i].Path == p.currentPath {
			p.files[i].Stats = stats
			break
		}
	}
}
