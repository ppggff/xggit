package app

import (
	"fmt"
	"regexp"
	"regexp/syntax"

	"xggit/internal/gitread"
)

type searchReading struct {
	historyKey     string
	historyMatcher *regexp.Regexp
	job            job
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
	p.fileJob.stop()
	p.searchReading.job.stop()
	p.resetSearchResultState(hits, index, text, regexp)
}

func (p *page) resetSearchResultState(hits []gitread.Match, index map[string]map[int]gitread.Match, text string, regexp bool) {
	p.searchReading = searchReading{job: p.searchReading.job, row: -1, files: len(index), index: index, text: text, regexp: regexp}
	p.matches = hits
	p.matchRow = -1
	p.matchSelected.Clear()
	p.title = "搜索"
	if text != "" {
		p.title += " · " + text
		if len(p.searchSubset) > 0 {
			p.title = "结果选集 · " + text
		}
	}
}

// This display-only matcher never selects commits. Git remains authoritative;
// ERE constructs unsupported by Go (e.g. backreferences) keep plain text.
func displaySearchMatcher(text string, ere bool) *regexp.Regexp {
	if text == "" {
		return nil
	}
	expression := regexp.QuoteMeta(text)
	if ere {
		tree, err := syntax.Parse(text, syntax.POSIX|syntax.FoldCase)
		if err != nil {
			return nil
		}
		expression = tree.String()
	} else {
		expression = "(?i)" + expression
	}
	r, err := regexp.Compile(expression)
	if err != nil {
		return nil
	}
	r.Longest()
	return r
}
func (p *page) historyFieldMatcher(field string) *regexp.Regexp {
	q := p.query
	if q.Kind != "提交" && !(q.Kind == "提交信息" && field == "subject") && !(q.Kind == "作者" && field == "author") {
		return nil
	}
	key := fmt.Sprintf("%t:%s", q.Regexp, q.Text)
	if key != p.searchReading.historyKey {
		p.searchReading.historyKey = key
		p.searchReading.historyMatcher = displaySearchMatcher(q.Text, q.Regexp)
	}
	return p.searchReading.historyMatcher
}
