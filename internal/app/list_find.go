package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"xggit/internal/historyview"
)

type listFindHit struct {
	id  string
	row int
}

func listFindStep(hits []listFindHit, current, direction string) listFindHit {
	if len(hits) == 0 {
		return listFindHit{row: -1}
	}
	index := slices.IndexFunc(hits, func(hit listFindHit) bool { return hit.id == current })
	if direction == "previous" {
		if index <= 0 {
			return hits[len(hits)-1]
		}
		return hits[index-1]
	}
	return hits[(index+1)%len(hits)]
}

func listFindCount(hits []listFindHit, current string) (index, count int) {
	if current == "" {
		return 0, len(hits)
	}
	return slices.IndexFunc(hits, func(hit listFindHit) bool { return hit.id == current }) + 1, len(hits)
}

type historyFindCache struct {
	key     string
	query   string
	hits    []listFindHit
	matcher historyview.FindMatcher
}

func (p *page) historyFindResults() historyFindCache {
	if !p.historyFind.Enabled || strings.TrimSpace(p.historyFind.Query) == "" {
		p.historyFindCache = historyFindCache{}
		return p.historyFindCache
	}
	key, query := historyProjectionToken(p), strings.TrimSpace(p.historyFind.Query)
	if p.historyFindCache.key == key && p.historyFindCache.query == query {
		return p.historyFindCache
	}
	cache := historyFindCache{key: key, query: query, matcher: historyview.NewFindMatcher(query)}
	check := func(i int) {
		commit := &p.graph.Rows[i].Commit
		if cache.matcher.Matches(commit.Message, commit.Author, commit.Committer, commit.OID) {
			cache.hits = append(cache.hits, listFindHit{id: commit.OID, row: i})
		}
	}
	// Appending to a literal query cannot introduce a new hit in the same
	// document. A replacement, deletion or new document needs a fresh scan.
	last := &p.historyFindCache
	if last.key == key && last.query != "" && utf8.ValidString(last.query) && strings.HasPrefix(query, last.query) {
		for _, hit := range last.hits {
			check(hit.row)
		}
	} else {
		for i := range p.graph.Rows {
			check(i)
		}
	}
	p.historyFindCache = cache
	return cache
}

func (p *page) historyFindPlan(args uiCommandArgs) (before, after commandKernelPresentation, swap func(), stored *prefs, err error) {
	swap = func() {}
	if !hasHistory(p) {
		err = fmt.Errorf("当前页面没有历史列表")
		return
	}
	old, next := p.historyFind, p.historyFind
	before = textPresentation("history-find", "query", old.Query)
	before.Visible, before.Revision, before.Serial = old.Enabled, old.Current, p.historyRevealSerial
	after = before
	row := -1
	switch {
	case args.Query != nil && args.Direction == "" && (args.Mode == "locate" || args.Mode == "" && old.Enabled):
		next.Enabled = true
		if next.Query != *args.Query {
			next.Query, next.Current = *args.Query, ""
		}
	case args.Mode != "" && args.Query == nil && args.Direction == "":
		next.Enabled = args.Mode == "locate"
	case args.Direction != "" && args.Mode == "" && args.Query == nil && old.Enabled:
		hit := listFindStep(p.historyFindResults().hits, old.Current, args.Direction)
		next.Current, row = hit.id, hit.row
	default:
		err = fmt.Errorf("请指定搜索模式、定位词或移动方向")
		return
	}
	after = textPresentation("history-find", "query", next.Query)
	after.Visible, after.Revision, after.Serial = next.Enabled, next.Current, before.Serial
	if row >= 0 {
		after.Serial++
	}
	swap = func() {
		if old != next {
			p.historyFindRevision++
		}
		p.historyFind = next
		if row >= 0 {
			p.revealHistoryRow(row, ui.Center)
			p.historyFindReveal = p.historyRevealSerial
		} else if p.historyFindReveal != 0 && p.historyFindReveal == p.historyRevealSerial {
			p.historyRevealIndex = -1
			p.historyFindReveal = 0
		}
	}
	return
}
