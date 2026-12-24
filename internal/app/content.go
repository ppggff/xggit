package app

import (
	"bytes"
	"strings"
	"unicode/utf8"
	"xggit/internal/detailread"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui/editor"
)

func fileSource(r *gitread.Repo, c gitread.Comparison, f gitread.File, scope string, side int) (string, string) {
	return detailread.FileSource(r, c, f, scope, side)
}

// A deleted file still has history at the deleting commit. Blame reads
// an existing blob and can fall back to the old side of the same change.
func historyFileSource(r *gitread.Repo, c gitread.Comparison, f gitread.File, scope string, side int) (string, string) {
	if side == 0 && scope == "" && fixedFileRevision(c.New) && strings.HasPrefix(f.Status, "D") {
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
	return fixedFileRevision(revision) && revision != r.EmptyTree && path != ""
}

func readableText(b []byte) bool { return utf8.Valid(b) && !bytes.ContainsRune(b, 0) }

// Counts belong to the loaded file/comparison, never to the whole repository.
type fileChangeStats = gitread.LineStats

func statsForPatch(p editor.FilePatch) *fileChangeStats {
	stats := &fileChangeStats{Binary: p.Binary}
	if p.Binary {
		return stats
	}
	for _, h := range p.Hunks {
		for _, line := range h.Lines {
			if len(line) > 0 {
				switch line[0] {
				case '+':
					stats.Added++
				case '-':
					stats.Deleted++
				}
			}
		}
	}
	return stats
}
func statsForUntracked(raw []byte) *fileChangeStats {
	if !readableText(raw) {
		return &fileChangeStats{Binary: true}
	}
	n := bytes.Count(raw, []byte{'\n'})
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		n++
	}
	return &fileChangeStats{Added: n}
}

func setLoadedFileStats(p *page, stats *fileChangeStats) {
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
