package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

type searchReading struct {
	job      cmdexec.Slot
	row      int
	files    int
	text     string
	regexp   bool
	path     string
	lines    []string
	hits     map[int]gitread.Match
	index    map[string]map[int]gitread.Match
	previous searchContextDisplay
}

type searchContextDisplay struct {
	id    string
	hit   gitread.Match
	lines []string
	hits  map[int]gitread.Match
	x, y  float32
}

func (p *page) resetSearchResults(hits []gitread.Match, index map[string]map[int]gitread.Match, text string, regexp bool) {
	// A user can select an old result while the next query is running. Cancel
	// that context too; keep the monotonically increasing generation on reset.
	p.fileJob.Stop()
	p.searchReading.job.Stop()
	p.resetSearchResultState(hits, index, text, regexp)
}

func (p *page) resetSearchResultState(hits []gitread.Match, index map[string]map[int]gitread.Match, text string, regexp bool) {
	p.searchReading = searchReading{job: p.searchReading.job, row: -1, files: len(index), index: index, text: text, regexp: regexp}
	p.matches = hits
	p.matchRow = -1
	p.matchSelected.Clear()
	title := "搜索"
	if text != "" {
		title += " · " + text
		if len(p.searchSubset) > 0 {
			title = "结果选集 · " + text
		}
	}
	p.pageState = p.withTitle(title)
}
