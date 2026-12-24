package app

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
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

func (p *page) cachedHistoryHighlights(key string, terms []gitread.HistoryTerm) map[string]*regexp.Regexp {
	if p.searchReading.highlightsKey != key {
		p.searchReading.highlightsKey = key
		p.searchReading.highlights = historyHighlights(terms)
	}
	return p.searchReading.highlights
}

func historyHighlights(terms []gitread.HistoryTerm) map[string]*regexp.Regexp {
	parts := map[string][]string{}
	negated := false
	var parents []bool
	for _, t := range terms {
		for _, mark := range t.Open {
			parents = append(parents, negated)
			if mark == '!' {
				negated = !negated
			}
		}
		skip := negated != t.Exclude
		for i := 0; i < t.Close && len(parents) > 0; i++ {
			negated = parents[len(parents)-1]
			parents = parents[:len(parents)-1]
		}
		if skip {
			continue
		}
		var fields []string
		switch t.Kind {
		case "提交":
			fields = []string{"subject", "author", "committer", "hash", "date", "ref"}
		case "提交信息":
			fields = []string{"subject"}
		case "作者":
			fields = []string{"author"}
		case "提交者":
			fields = []string{"committer"}
		case "提交 ID":
			fields = []string{"hash"}
		case "分支或标签":
			fields = []string{"ref"}
		case "日期范围":
			parts["date"] = append(parts["date"], ".+")
			continue
		}
		if re := displaySearchMatcher(t.Text, t.Regexp); re != nil {
			for _, field := range fields {
				parts[field] = append(parts[field], "(?:"+re.String()+")")
			}
		}
	}
	out := map[string]*regexp.Regexp{}
	for field, v := range parts {
		out[field], _ = regexp.Compile(strings.Join(v, "|"))
	}
	return out
}
