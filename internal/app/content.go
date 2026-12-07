package app

import (
	"bytes"
	"github.com/egoist/mygo/ui/editor"
	"unicode/utf8"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
)

func fileSource(r *gitread.Repo, c gitread.Comparison, f gitread.File, scope string, side int) (string, string) {
	return detailread.FileSource(r, c, f, scope, side)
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
	p.file.Stats = stats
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
