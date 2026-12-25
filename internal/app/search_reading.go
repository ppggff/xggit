package app

import (
	"fmt"
	"regexp"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
)

type searchReading struct {
	highlightsKey  string
	highlights     map[string]*regexp.Regexp
	historyKey     string
	historyMatcher *regexp.Regexp
	job            cmdexec.Slot
	row            int
	files          int
	text           string
	regexp         bool
	path           string
	lines          []string
	hits           map[int]gitread.Match
	index          map[string]map[int]gitread.Match
	previous       searchContextDisplay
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

func (p *page) historyFieldMatcher(field string) *regexp.Regexp {
	q := p.query
	if q.Kind != "提交" && !(q.Kind == "提交信息" && field == "subject") && !(q.Kind == "作者" && field == "author") {
		return nil
	}
	key := fmt.Sprintf("%t:%s", q.Regexp, q.Text)
	if key != p.searchReading.historyKey {
		p.searchReading.historyKey = key
		p.searchReading.historyMatcher = searchterm.Matcher(q.Text, q.Regexp)
	}
	return p.searchReading.historyMatcher
}

func (p *page) cachedHistoryHighlights(key string, terms []gitread.HistoryTerm) map[string]*regexp.Regexp {
	if p.searchReading.highlightsKey != key {
		p.searchReading.highlightsKey = key
		p.searchReading.highlights = searchterm.Highlights(terms)
	}
	return p.searchReading.highlights
}
